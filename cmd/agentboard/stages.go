package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (a *app) generateStage(stage, systemPrompt, userPrompt string, maxOutput int) (string, bool, error) {
	cfg, err := a.loadConfig()
	if err != nil {
		return "", false, err
	}
	switch cfg.StageProvider {
	case "template":
		return "", false, nil
	case "api":
		return a.generateAI(systemPrompt, userPrompt, maxOutput)
	case "cli", "":
		text, used, err := a.generateStageCLI(stage, systemPrompt, userPrompt, cfg)
		if err != nil || used {
			return text, used, err
		}
		if cfg.AIProvider == "openai" || (cfg.AIProvider == "auto" && os.Getenv("OPENAI_API_KEY") != "") {
			return a.generateAI(systemPrompt, userPrompt, maxOutput)
		}
		return "", false, nil
	default:
		return "", false, fmt.Errorf("unknown stage_provider %q", cfg.StageProvider)
	}
}

func (a *app) generateStageCLI(stage, systemPrompt, userPrompt string, cfg appConfig) (string, bool, error) {
	command := strings.TrimSpace(cfg.StageAgents[stage])
	if command == "" {
		return "", false, nil
	}
	stageDir := filepath.Join(a.root, appDir, "stage-runs", stage, time.Now().UTC().Format("20060102-150405")+"-"+newID("stage"))
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return "", true, err
	}
	promptPath := filepath.Join(stageDir, "prompt.md")
	stdoutPath := filepath.Join(stageDir, "stdout.log")
	stderrPath := filepath.Join(stageDir, "stderr.log")
	runEnv := makeStageEnvironment(stage)
	prompt := fmt.Sprintf("# AgentBoard Stage Prompt\n\nStage: %s\nPreview URL: %s\n\n## System\n\n%s\n\n## User\n\n%s\n\n## Prototype Preview\n\nIf you generate HTML options or run a temporary prototype server, bind it to %s:%d and mention %s in your output.\n", stage, runEnv.PreviewURL, systemPrompt, userPrompt, runEnv.PreviewHost, runEnv.PreviewPort, runEnv.PreviewURL)
	if err := os.WriteFile(promptPath, []byte(prompt), 0o644); err != nil {
		return "", true, err
	}
	ctx := context.Background()
	cancel := func() {}
	if cfg.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, cfg.Timeout)
	}
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = a.root
	cmd.Env = append(os.Environ(),
		"AGENTBOARD_STAGE="+stage,
		"AGENTBOARD_STAGE_PROMPT="+promptPath,
		"AGENTBOARD_PREVIEW_HOST="+runEnv.PreviewHost,
		"AGENTBOARD_PREVIEW_PORT="+fmt.Sprint(runEnv.PreviewPort),
		"AGENTBOARD_PREVIEW_URL="+runEnv.PreviewURL,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdoutFile, err := os.Create(stdoutPath)
	if err != nil {
		return "", true, err
	}
	defer stdoutFile.Close()
	stderrFile, err := os.Create(stderrPath)
	if err != nil {
		return "", true, err
	}
	defer stderrFile.Close()
	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrFile
	if err := cmd.Start(); err != nil {
		return "", true, err
	}
	pid := cmd.Process.Pid
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = syscall.Kill(-pid, syscall.SIGTERM)
		case <-done:
		}
	}()
	err = cmd.Wait()
	close(done)
	stdout, _ := os.ReadFile(stdoutPath)
	stderr, _ := os.ReadFile(stderrPath)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", true, fmt.Errorf("stage %s timed out: %s", stage, string(stderr))
	}
	if err != nil {
		return "", true, fmt.Errorf("stage %s failed: %s\n%s", stage, err, string(stderr))
	}
	output := strings.TrimSpace(string(stdout))
	if output == "" {
		return "", true, fmt.Errorf("stage %s produced no stdout", stage)
	}
	return output, true, nil
}

func (a *app) generateAI(systemPrompt, userPrompt string, maxOutput int) (string, bool, error) {
	cfg, err := a.loadConfig()
	if err != nil {
		return "", false, err
	}
	if !cfg.shouldUseOpenAI() {
		return "", false, nil
	}
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		if cfg.AIProvider == "openai" {
			return "", false, errors.New("OPENAI_API_KEY is required when ai_provider is openai")
		}
		return "", false, nil
	}
	model := cfg.OpenAIModel
	if model == "" {
		model = defaultConfig().OpenAIModel
	}
	if maxOutput <= 0 {
		maxOutput = 4000
	}
	body := map[string]any{
		"model": model,
		"input": []map[string]any{
			{
				"role": "system",
				"content": []map[string]string{
					{"type": "input_text", "text": systemPrompt},
				},
			},
			{
				"role": "user",
				"content": []map[string]string{
					{"type": "input_text", "text": userPrompt},
				},
			},
		},
		"max_output_tokens": maxOutput,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", true, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", true, fmt.Errorf("OpenAI API returned %s: %s", resp.Status, truncate(string(data), 500))
	}
	text := extractResponseText(data)
	if strings.TrimSpace(text) == "" {
		return "", true, errors.New("OpenAI response did not include output text")
	}
	return strings.TrimSpace(text), true, nil
}

func extractResponseText(data []byte) string {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return ""
	}
	if text, ok := raw["output_text"].(string); ok && strings.TrimSpace(text) != "" {
		return text
	}
	var parts []string
	output, ok := raw["output"].([]any)
	if !ok {
		return ""
	}
	for _, item := range output {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		content, ok := itemMap["content"].([]any)
		if !ok {
			continue
		}
		for _, c := range content {
			cMap, ok := c.(map[string]any)
			if !ok {
				continue
			}
			if text, ok := cMap["text"].(string); ok {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func (a *app) generateProductArtifact(kind string, p project, source, fallback string) (string, bool, error) {
	system := "You are AgentBoard's Product Analyst Agent. Generate precise, implementation-ready Markdown. Make sensible assumptions, ask only useful questions, and keep the output traceable to the source material."
	user := fmt.Sprintf("Project: %s\nArtifact needed: %s\n\nSource material:\n%s\n\nReturn only Markdown for this artifact.", p.Name, kind, source)
	text, used, err := a.generateStage("product", system, user, 6000)
	if err != nil {
		return fallback, used, err
	}
	if used && strings.TrimSpace(text) != "" {
		return text, true, nil
	}
	return fallback, used, nil
}

func (a *app) generateAcceptedScope(p project, brief, assumptions, questions, fallback string) (string, bool, error) {
	system := "You are AgentBoard's Clarification Agent. Convert analysis, assumptions, and questions into an accepted MVP scope. Default safe assumptions, keep blocking uncertainties explicit, and output only Markdown."
	user := fmt.Sprintf("Project: %s\n\nBrief:\n%s\n\nAssumptions:\n%s\n\nQuestions:\n%s\n\nGenerate an accepted scope artifact with included scope, deferred scope, gates, and remaining risks.", p.Name, brief, assumptions, questions)
	text, used, err := a.generateStage("clarify", system, user, 5000)
	if err != nil {
		return fallback, used, err
	}
	if used && strings.TrimSpace(text) != "" {
		return text, true, nil
	}
	return fallback, used, nil
}

func (a *app) generateDesignArtifacts(p project, fallbackHTML, fallbackNotes, fallbackChecklist string) (html, notes, checklist string, used bool, err error) {
	scope, _ := a.latestArtifactContent(p.ID, "accepted_scope", "accepted-scope")
	system := "You are AgentBoard's Designer Agent. Generate useful product UI mockups before development. Return strict JSON with keys html, notes, and checklist. The html value must be a complete static HTML document."
	user := fmt.Sprintf("Project: %s\nAccepted scope:\n%s\n\nReturn JSON only. notes and checklist should be Markdown strings.", p.Name, fallbackText(scope, "No accepted scope was generated yet."))
	text, used, err := a.generateStage("design", system, user, 9000)
	if err != nil {
		return fallbackHTML, fallbackNotes, fallbackChecklist, used, err
	}
	if !used {
		return fallbackHTML, fallbackNotes, fallbackChecklist, false, nil
	}
	var out struct {
		HTML      string `json:"html"`
		Notes     string `json:"notes"`
		Checklist string `json:"checklist"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(text)), &out); err != nil {
		return fallbackHTML, fallbackNotes, fallbackChecklist, true, nil
	}
	if strings.TrimSpace(out.HTML) == "" {
		out.HTML = fallbackHTML
	}
	if strings.TrimSpace(out.Notes) == "" {
		out.Notes = fallbackNotes
	}
	if strings.TrimSpace(out.Checklist) == "" {
		out.Checklist = fallbackChecklist
	}
	return out.HTML, out.Notes, out.Checklist, true, nil
}

func (a *app) generatePlanArtifacts(p project, fallbackPhase, fallbackSprint string, fallbackIssues []issueSpec) (phase, sprint string, issues []issueSpec, used bool, err error) {
	scope, _ := a.latestArtifactContent(p.ID, "accepted_scope", "accepted-scope")
	system := "You are AgentBoard's Planner Agent. Convert accepted product scope into phases, sprints, and implementation issues. Return strict JSON only with keys phase_markdown, sprint_markdown, and issues. issues must be an array of objects with id, title, priority, and body. Each body must include an Acceptance Criteria section."
	user := fmt.Sprintf("Project: %s\nAccepted scope:\n%s\n\nCreate the MVP foundation plan and issue backlog.", p.Name, fallbackText(scope, "No accepted scope was generated yet."))
	text, used, err := a.generateStage("planner", system, user, 9000)
	if err != nil {
		return fallbackPhase, fallbackSprint, fallbackIssues, used, err
	}
	if !used {
		return fallbackPhase, fallbackSprint, fallbackIssues, false, nil
	}
	var out struct {
		PhaseMarkdown  string      `json:"phase_markdown"`
		SprintMarkdown string      `json:"sprint_markdown"`
		Issues         []issueSpec `json:"issues"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(text)), &out); err != nil {
		return fallbackPhase, fallbackSprint, fallbackIssues, true, nil
	}
	if strings.TrimSpace(out.PhaseMarkdown) == "" {
		out.PhaseMarkdown = fallbackPhase
	}
	if strings.TrimSpace(out.SprintMarkdown) == "" {
		out.SprintMarkdown = fallbackSprint
	}
	if len(out.Issues) == 0 {
		out.Issues = fallbackIssues
	}
	for i := range out.Issues {
		if strings.TrimSpace(out.Issues[i].ID) == "" {
			out.Issues[i].ID = fmt.Sprintf("ISS-%04d", i+1)
		}
		if out.Issues[i].Priority <= 0 {
			out.Issues[i].Priority = 3
		}
		if strings.TrimSpace(out.Issues[i].Body) == "" {
			out.Issues[i].Body = issueBody(out.Issues[i].Title, []string{"Issue is implemented according to accepted scope."})
		}
	}
	return out.PhaseMarkdown, out.SprintMarkdown, out.Issues, true, nil
}

func (a *app) generateQAReview(p project, iss issue, runStatus, resultPath sql.NullString) (recommendation string, findings []string, used bool, err error) {
	result := ""
	if resultPath.Valid {
		if b, readErr := os.ReadFile(filepath.Join(a.root, resultPath.String)); readErr == nil {
			result = string(b)
		}
	}
	system := "You are AgentBoard's QA/Reviewer Agent. Check implementation output against issue acceptance criteria. Return strict JSON only with recommendation set to approve or rework, and findings as an array of concise strings."
	user := fmt.Sprintf("Project: %s\nIssue ID: %s\nIssue title: %s\nIssue body:\n%s\n\nLatest run status: %s\nLatest run result:\n%s", p.Name, iss.ID, iss.Title, iss.Body, fallbackText(runStatus.String, "none"), fallbackText(result, "No result file was found."))
	text, used, err := a.generateStage("qa", system, user, 4000)
	if err != nil {
		return "", nil, used, err
	}
	if !used {
		return "", nil, false, nil
	}
	var out struct {
		Recommendation string   `json:"recommendation"`
		Findings       []string `json:"findings"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(text)), &out); err != nil {
		return "", nil, true, nil
	}
	out.Recommendation = strings.ToLower(strings.TrimSpace(out.Recommendation))
	if out.Recommendation != "approve" && out.Recommendation != "rework" {
		out.Recommendation = "rework"
	}
	if len(out.Findings) == 0 {
		out.Findings = []string{"AI reviewer returned no findings."}
	}
	return out.Recommendation, out.Findings, true, nil
}

func (a *app) generateArtifactRegeneration(p project, row artifactRow, oldContent string, cr changeRequest, fallback string) (string, bool, error) {
	system := "You are AgentBoard's Change Request Agent. Regenerate the affected artifact so it reflects the requested product change. Preserve useful structure and output only the regenerated artifact content."
	user := fmt.Sprintf("Project: %s\nChange request: %s\nSummary: %s\nArtifact: %s/%s\nCurrent content:\n%s", p.Name, cr.ID, cr.Summary, row.Kind, row.Name, oldContent)
	text, used, err := a.generateStage("change", system, user, 7000)
	if err != nil {
		return fallback, used, err
	}
	if used && strings.TrimSpace(text) != "" {
		return text, true, nil
	}
	return fallback, used, nil
}

func (a *app) generateIssueRegeneration(p project, iss issue, cr changeRequest, fallback string) (string, bool, error) {
	system := "You are AgentBoard's Planner Agent. Regenerate this issue spec based on the change request. Keep the output as Markdown and include Acceptance Criteria."
	user := fmt.Sprintf("Project: %s\nChange request: %s\nSummary: %s\nIssue ID: %s\nTitle: %s\nCurrent issue:\n%s", p.Name, cr.ID, cr.Summary, iss.ID, iss.Title, iss.Body)
	text, used, err := a.generateStage("change", system, user, 5000)
	if err != nil {
		return fallback, used, err
	}
	if used && strings.TrimSpace(text) != "" {
		return text, true, nil
	}
	return fallback, used, nil
}
