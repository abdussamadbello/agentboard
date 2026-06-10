package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

func (a *app) runIssueWithRetries(issueID, agentName, agentCmd string, timeout time.Duration, retries int) error {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			if err := a.setIssueStatusQuiet(issueID, "ready"); err != nil {
				return err
			}
		}
		lastErr = a.runIssue(issueID, agentName, agentCmd, timeout)
		if lastErr == nil {
			return nil
		}
	}
	if lastErr != nil {
		_ = a.setIssueStatusQuiet(issueID, "failed")
	}
	return lastErr
}

func (a *app) orchestrateProject(opts orchestratorOptions) error {
	p, err := a.projectBySlug(opts.ProjectSlug)
	if err != nil {
		return err
	}
	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	if opts.MinConcurrency < 1 {
		opts.MinConcurrency = 1
	}
	if opts.MinConcurrency > opts.Concurrency {
		opts.MinConcurrency = opts.Concurrency
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 5 * time.Second
	}
	currentConcurrency := opts.Concurrency
	if opts.Adaptive {
		currentConcurrency = opts.MinConcurrency
	}
	logOrchestrator("started", "project", p.Slug, "concurrency", fmt.Sprint(currentConcurrency), "max_concurrency", fmt.Sprint(opts.Concurrency), "min_concurrency", fmt.Sprint(opts.MinConcurrency), "adaptive", fmt.Sprint(opts.Adaptive), "qa", fmt.Sprint(opts.QA))
	var summary orchestratorSummary
	for {
		wave, err := a.dispatchOrchestratorWave(p, opts, currentConcurrency)
		if err != nil {
			return err
		}
		summary.Started += wave.Started
		counts, err := a.issueStatusCounts(p.ID)
		if err != nil {
			return err
		}
		summary.Done = counts["done"]
		summary.Blocked = counts["blocked"]
		summary.Failed = counts["failed"]
		summary.Remaining = counts["backlog"] + counts["ready"] + counts["running"] + counts["review"]
		nextConcurrency := adjustConcurrency(currentConcurrency, opts, wave, summary.Remaining)
		logOrchestrator("wave_completed", "project", p.Slug, "started", fmt.Sprint(wave.Started), "failures", fmt.Sprint(wave.Failures), "concurrency", fmt.Sprint(currentConcurrency), "next_concurrency", fmt.Sprint(nextConcurrency), "done", fmt.Sprint(summary.Done), "remaining", fmt.Sprint(summary.Remaining), "failed", fmt.Sprint(summary.Failed), "blocked", fmt.Sprint(summary.Blocked))
		currentConcurrency = nextConcurrency
		if opts.Once {
			break
		}
		if summary.Remaining == 0 {
			break
		}
		if wave.Started == 0 {
			blocked, reason, err := a.describeOrchestratorBlockage(p, opts)
			if err != nil {
				return err
			}
			if blocked {
				logOrchestrator("blocked", "project", p.Slug, "reason", reason)
				break
			}
		}
		time.Sleep(opts.PollInterval)
	}
	fmt.Printf("orchestrator project=%s started=%d done=%d remaining=%d failed=%d blocked=%d\n", p.Slug, summary.Started, summary.Done, summary.Remaining, summary.Failed, summary.Blocked)
	return nil
}

func adjustConcurrency(current int, opts orchestratorOptions, wave orchestratorWave, remaining int) int {
	if !opts.Adaptive {
		return opts.Concurrency
	}
	if current < opts.MinConcurrency {
		current = opts.MinConcurrency
	}
	if current > opts.Concurrency {
		current = opts.Concurrency
	}
	next := current
	if wave.Failures > 0 {
		next = current / 2
	} else if remaining > 0 && wave.Started >= current && current < opts.Concurrency {
		next = current + 1
	}
	if next < opts.MinConcurrency {
		next = opts.MinConcurrency
	}
	if next > opts.Concurrency {
		next = opts.Concurrency
	}
	return next
}

func (a *app) dispatchOrchestratorWave(p project, opts orchestratorOptions, capacity int) (orchestratorWave, error) {
	if capacity < 1 {
		capacity = 1
	}
	if opts.QA {
		reviewables, err := a.reviewableIssues(p)
		if err != nil {
			return orchestratorWave{}, err
		}
		if len(reviewables) > 0 {
			if len(reviewables) > capacity {
				reviewables = reviewables[:capacity]
			}
			var wg sync.WaitGroup
			errCh := make(chan error, len(reviewables))
			for _, iss := range reviewables {
				iss := iss
				wg.Add(1)
				go func() {
					defer wg.Done()
					logOrchestrator("qa_dispatch", "issue_id", iss.ID, "issue_identifier", iss.ID, "project", p.Slug)
					if err := a.reviewIssue(iss.ID); err != nil {
						logOrchestrator("qa_failed", "issue_id", iss.ID, "issue_identifier", iss.ID, "error", err.Error())
						errCh <- err
					}
				}()
			}
			wg.Wait()
			close(errCh)
			failures := countErrors(errCh)
			return orchestratorWave{Started: len(reviewables), Failures: failures, Capacity: capacity}, nil
		}
	}
	candidates, err := a.runnableIssues(p, opts)
	if err != nil {
		return orchestratorWave{}, err
	}
	if len(candidates) == 0 {
		return orchestratorWave{Capacity: capacity}, nil
	}
	if len(candidates) > capacity {
		candidates = candidates[:capacity]
	}
	var wg sync.WaitGroup
	errCh := make(chan error, len(candidates))
	for _, iss := range candidates {
		iss := iss
		if err := a.setIssueStatusQuiet(iss.ID, "ready"); err != nil {
			return orchestratorWave{}, err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			logOrchestrator("dispatch", "issue_id", iss.ID, "issue_identifier", iss.ID, "project", p.Slug)
			if err := a.runIssueWithRetries(iss.ID, opts.AgentName, opts.AgentCmd, opts.Timeout, opts.Retries); err != nil {
				logOrchestrator("run_failed", "issue_id", iss.ID, "issue_identifier", iss.ID, "error", err.Error())
				errCh <- err
				return
			}
			if opts.QA {
				if err := a.reviewIssue(iss.ID); err != nil {
					logOrchestrator("qa_failed", "issue_id", iss.ID, "issue_identifier", iss.ID, "error", err.Error())
					errCh <- err
					return
				}
			}
			logOrchestrator("completed", "issue_id", iss.ID, "issue_identifier", iss.ID)
		}()
	}
	wg.Wait()
	close(errCh)
	failures := countErrors(errCh)
	if failures > 0 {
		logOrchestrator("wave_failures", "project", p.Slug, "failures", fmt.Sprint(failures))
	}
	return orchestratorWave{Started: len(candidates), Failures: failures, Capacity: capacity}, nil
}

func countErrors(errCh <-chan error) int {
	failures := 0
	for err := range errCh {
		if err != nil {
			failures++
		}
	}
	return failures
}

func (a *app) reviewableIssues(p project) ([]issue, error) {
	issues, err := a.issueRows(p.ID)
	if err != nil {
		return nil, err
	}
	var out []issue
	for _, iss := range issues {
		if iss.Status == "review" {
			out = append(out, iss)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (a *app) runnableIssues(p project, opts orchestratorOptions) ([]issue, error) {
	issues, err := a.issueRows(p.ID)
	if err != nil {
		return nil, err
	}
	statusByID := map[string]string{}
	issueByID := map[string]issue{}
	for _, iss := range issues {
		statusByID[iss.ID] = iss.Status
		issueByID[iss.ID] = iss
	}
	var out []issue
	for _, iss := range issues {
		if iss.Status != "backlog" && iss.Status != "ready" {
			continue
		}
		deps, err := a.issueDependencyIDs(iss)
		if err != nil {
			return nil, err
		}
		if dependenciesSatisfied(deps, statusByID, opts.QA) {
			out = append(out, issueByID[iss.ID])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (a *app) issueDependencyIDs(iss issue) ([]string, error) {
	seen := map[string]bool{}
	rows, err := a.db.Query(`SELECT depends_on_issue_id FROM issue_dependencies WHERE issue_id = ? ORDER BY depends_on_issue_id`, iss.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dep string
		if err := rows.Scan(&dep); err != nil {
			return nil, err
		}
		dep = strings.TrimSpace(dep)
		if dep != "" && dep != iss.ID {
			seen[dep] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, dep := range inferDependenciesFromIssueBody(iss.ID, iss.Body) {
		seen[dep] = true
	}
	out := make([]string, 0, len(seen))
	for dep := range seen {
		out = append(out, dep)
	}
	sort.Strings(out)
	return out, nil
}

func dependenciesSatisfied(deps []string, statusByID map[string]string, qa bool) bool {
	for _, dep := range deps {
		status := statusByID[dep]
		if qa {
			if status != "done" {
				return false
			}
			continue
		}
		if status != "done" && status != "review" {
			return false
		}
	}
	return true
}

func (a *app) describeOrchestratorBlockage(p project, opts orchestratorOptions) (bool, string, error) {
	issues, err := a.issueRows(p.ID)
	if err != nil {
		return false, "", err
	}
	statusByID := map[string]string{}
	for _, iss := range issues {
		statusByID[iss.ID] = iss.Status
	}
	var waiting []string
	var runnableNonTerminal int
	for _, iss := range issues {
		switch iss.Status {
		case "backlog", "ready":
			deps, err := a.issueDependencyIDs(iss)
			if err != nil {
				return false, "", err
			}
			if dependenciesSatisfied(deps, statusByID, opts.QA) {
				runnableNonTerminal++
				continue
			}
			waiting = append(waiting, fmt.Sprintf("%s waits for %s", iss.ID, strings.Join(incompleteDependencies(deps, statusByID, opts.QA), ",")))
		case "running", "review":
			runnableNonTerminal++
		}
	}
	if runnableNonTerminal > 0 {
		return false, "", nil
	}
	if len(waiting) > 0 {
		return true, strings.Join(waiting, "; "), nil
	}
	return true, "no runnable issues remain", nil
}

func incompleteDependencies(deps []string, statusByID map[string]string, qa bool) []string {
	var out []string
	for _, dep := range deps {
		if !dependenciesSatisfied([]string{dep}, statusByID, qa) {
			out = append(out, dep+"="+fallbackText(statusByID[dep], "missing"))
		}
	}
	return out
}

func inferDependenciesFromIssueBody(issueID, body string) []string {
	var out []string
	seen := map[string]bool{}
	lines := strings.Split(body, "\n")
	inDependencySection := false
	idRe := regexp.MustCompile(`\bISS-\d{4,}\b`)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(trimmed, "#") {
			inDependencySection = strings.Contains(lower, "dependenc") || strings.Contains(lower, "blocked by")
			continue
		}
		dependencyLine := inDependencySection || strings.Contains(lower, "depends on") || strings.Contains(lower, "blocked by") || strings.Contains(lower, "after ")
		if !dependencyLine {
			continue
		}
		for _, dep := range idRe.FindAllString(trimmed, -1) {
			if dep != issueID && !seen[dep] {
				seen[dep] = true
				out = append(out, dep)
			}
		}
	}
	sort.Strings(out)
	return out
}

func logOrchestrator(event string, kv ...string) {
	var b strings.Builder
	fmt.Fprintf(&b, "event=%s", event)
	for i := 0; i+1 < len(kv); i += 2 {
		key := sanitizeLogToken(kv[i])
		val := strings.ReplaceAll(kv[i+1], "\n", " ")
		fmt.Fprintf(&b, " %s=%q", key, val)
	}
	fmt.Println(b.String())
}

func sanitizeLogToken(s string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9_]+`)
	out := re.ReplaceAllString(s, "_")
	out = strings.Trim(out, "_")
	if out == "" {
		return "field"
	}
	return out
}

func (a *app) cancelRun(issueID string) error {
	var runID string
	var pid sql.NullInt64
	err := a.db.QueryRow(`SELECT id, pid FROM runs WHERE issue_id = ? AND status = 'running' ORDER BY attempt DESC LIMIT 1`, issueID).Scan(&runID, &pid)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no running run found for %s", issueID)
		}
		return err
	}
	if !pid.Valid || pid.Int64 <= 0 {
		return fmt.Errorf("running run for %s does not have a process id yet", issueID)
	}
	if err := syscall.Kill(-int(pid.Int64), syscall.SIGTERM); err != nil {
		proc, findErr := os.FindProcess(int(pid.Int64))
		if findErr != nil {
			return findErr
		}
		if signalErr := proc.Signal(syscall.SIGTERM); signalErr != nil {
			return signalErr
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`UPDATE runs SET status = ?, ended_at = ?, error = ? WHERE id = ?`, "cancelled", now, "cancelled by user", runID); err != nil {
		return err
	}
	if _, err := a.db.Exec(`UPDATE issues SET status = ?, updated_at = ? WHERE id = ?`, "failed", now, issueID); err != nil {
		return err
	}
	fmt.Printf("%s cancelled pid %d\n", issueID, pid.Int64)
	return nil
}

func (a *app) runIssue(issueID, agentName, agentCmd string, timeout time.Duration) error {
	iss, err := a.getIssue(issueID)
	if err != nil {
		return err
	}
	if iss.Status != "ready" && iss.Status != "failed" && iss.Status != "retry" {
		return fmt.Errorf("issue %s is %q; move it to ready first", issueID, iss.Status)
	}
	p, err := a.projectForIssue(issueID)
	if err != nil {
		return err
	}
	attempt, err := a.nextAttempt(issueID)
	if err != nil {
		return err
	}
	runRel := filepath.Join(appDir, "projects", p.Slug, "runs", issueID, fmt.Sprintf("attempt-%03d", attempt))
	runAbs := filepath.Join(a.root, runRel)
	if err := os.MkdirAll(runAbs, 0o755); err != nil {
		return err
	}
	workspaceRel, err := a.prepareWorkspace(p, iss)
	if err != nil {
		return err
	}
	contextRel, err := a.compileContextPack(p, iss)
	if err != nil {
		return err
	}
	runEnv := makeRunEnvironment(p, iss, workspaceRel)
	prompt := renderPrompt(p, iss, contextRel, workspaceRel, runEnv)
	promptRel := filepath.Join(runRel, "prompt.md")
	stdoutRel := filepath.Join(runRel, "stdout.log")
	stderrRel := filepath.Join(runRel, "stderr.log")
	resultRel := filepath.Join(runRel, "result.md")
	eventsRel := filepath.Join(runRel, "events.jsonl")
	if err := os.WriteFile(filepath.Join(a.root, promptRel), []byte(prompt), 0o644); err != nil {
		return err
	}
	runID := newID("run")
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`UPDATE issues SET status = ?, workspace_path = ?, updated_at = ? WHERE id = ?`, "running", workspaceRel, now, issueID); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT INTO runs (id, issue_id, attempt, status, agent, started_at, prompt_path, stdout_path, stderr_path, result_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		runID, issueID, attempt, "running", runnerName(agentName, agentCmd, iss.Agent), now, promptRel, stdoutRel, stderrRel, resultRel); err != nil {
		return err
	}
	appendEvent(a.root, eventsRel, "started", fmt.Sprintf("issue %s attempt %d started", issueID, attempt))
	appendEvent(a.root, eventsRel, "preview", fmt.Sprintf("preview URL allocated: %s", runEnv.PreviewURL))
	status := "success"
	result := ""
	errText := ""
	pid := 0
	if strings.TrimSpace(agentCmd) == "" {
		result = "No external agent command was provided. AgentBoard generated the context pack and prompt, then completed this MVP run with the built-in no-op runner.\n"
		if err := os.WriteFile(filepath.Join(a.root, stdoutRel), []byte(result), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(a.root, stderrRel), nil, 0o644); err != nil {
			return err
		}
		appendEvent(a.root, eventsRel, "noop_runner", "completed without external agent command")
	} else {
		ctx := context.Background()
		cancel := func() {}
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, timeout)
		}
		defer cancel()
		pid, status, result, errText = executeAgent(ctx, agentCmd, filepath.Join(a.root, promptRel), filepath.Join(a.root, workspaceRel), filepath.Join(a.root, stdoutRel), filepath.Join(a.root, stderrRel), runEnv, func(startedPID int) {
			_, _ = a.db.Exec(`UPDATE runs SET pid = ? WHERE id = ?`, startedPID, runID)
			appendEvent(a.root, eventsRel, "pid", fmt.Sprintf("agent process started with pid %d", startedPID))
		})
		appendEvent(a.root, eventsRel, status, strings.TrimSpace(result+errText))
	}
	ended := time.Now().UTC().Format(time.RFC3339)
	if status == "success" {
		if err := os.WriteFile(filepath.Join(a.root, resultRel), []byte(renderRunResult(issueID, attempt, "review", contextRel, workspaceRel, result)), 0o644); err != nil {
			return err
		}
		_, err = a.db.Exec(`UPDATE runs SET status = ?, pid = ?, ended_at = ? WHERE id = ?`, "success", pid, ended, runID)
		if err == nil {
			_, err = a.db.Exec(`UPDATE issues SET status = ?, updated_at = ? WHERE id = ?`, "review", ended, issueID)
		}
		if err != nil {
			return err
		}
		fmt.Printf("%s moved to review\n", issueID)
		return nil
	}
	if err := os.WriteFile(filepath.Join(a.root, resultRel), []byte(renderRunResult(issueID, attempt, "failed", contextRel, workspaceRel, result+"\n"+errText)), 0o644); err != nil {
		return err
	}
	if _, err := a.db.Exec(`UPDATE runs SET status = ?, pid = ?, ended_at = ?, error = ? WHERE id = ?`, "failed", pid, ended, errText, runID); err != nil {
		return err
	}
	if _, err := a.db.Exec(`UPDATE issues SET status = ?, updated_at = ? WHERE id = ?`, "failed", ended, issueID); err != nil {
		return err
	}
	return fmt.Errorf("agent command failed for %s", issueID)
}

func (a *app) reviewIssue(issueID string) error {
	iss, err := a.getIssue(issueID)
	if err != nil {
		return err
	}
	p, err := a.projectForIssue(issueID)
	if err != nil {
		return err
	}
	var runStatus sql.NullString
	var resultPath sql.NullString
	var endedAt sql.NullString
	err = a.db.QueryRow(`SELECT status, result_path, ended_at FROM runs WHERE issue_id = ? ORDER BY attempt DESC LIMIT 1`, issueID).
		Scan(&runStatus, &resultPath, &endedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	findings := []string{}
	recommendation := "approve"
	if iss.Status != "review" && iss.Status != "done" {
		findings = append(findings, "Issue is not in review or done status.")
		recommendation = "rework"
	}
	if !runStatus.Valid || runStatus.String != "success" {
		findings = append(findings, "No successful run was found for this issue.")
		recommendation = "rework"
	}
	if strings.TrimSpace(iss.Body) == "" {
		findings = append(findings, "Issue body is empty.")
		recommendation = "rework"
	}
	if !strings.Contains(strings.ToLower(iss.Body), "acceptance criteria") {
		findings = append(findings, "Issue body does not include an Acceptance Criteria section.")
		recommendation = "rework"
	}
	if len(findings) == 0 {
		findings = append(findings, "Latest run succeeded and issue has acceptance criteria.")
	}
	if aiRecommendation, aiFindings, used, err := a.generateQAReview(p, iss, runStatus, resultPath); err != nil {
		return err
	} else if used {
		recommendation = aiRecommendation
		findings = aiFindings
	}
	body := renderQAResult(p, iss, recommendation, findings, resultPath)
	dir := filepath.Join("phases", "phase-001-foundation", "sprints", "sprint-001", "issues", issueID)
	versionID, err := a.writeArtifact(p, "issue", issueID, "qa_result", "qa-result", dir, ".md", body, recommendation, "qa-agent", "Generated QA review")
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`INSERT INTO qa_reviews (id, issue_id, status, findings, result_path, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		newID("qa"), issueID, recommendation, strings.Join(findings, "\n"), artifactPathForVersion(a.db, versionID), now); err != nil {
		return err
	}
	nextStatus := "done"
	if recommendation != "approve" {
		nextStatus = "blocked"
	}
	if _, err := a.db.Exec(`UPDATE issues SET status = ?, updated_at = ? WHERE id = ?`, nextStatus, now, issueID); err != nil {
		return err
	}
	fmt.Printf("%s QA recommendation: %s; issue -> %s\n", issueID, recommendation, nextStatus)
	return nil
}

func (a *app) nextAttempt(issueID string) (int, error) {
	var attempt int
	err := a.db.QueryRow(`SELECT COALESCE(MAX(attempt), 0) + 1 FROM runs WHERE issue_id = ?`, issueID).Scan(&attempt)
	return attempt, err
}

func (a *app) prepareWorkspace(p project, iss issue) (string, error) {
	branch := strings.ToLower(iss.ID + "-" + slugify(iss.Title))
	rel := filepath.Join(appDir, "workspaces", branch)
	abs := filepath.Join(a.root, rel)
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	if isGitRepo(a.root) {
		if _, err := os.Stat(filepath.Join(abs, ".git")); errors.Is(err, os.ErrNotExist) {
			cmd := exec.Command("git", "worktree", "add", abs, "-b", branch)
			cmd.Dir = a.root
			if out, err := cmd.CombinedOutput(); err != nil {
				note := fmt.Sprintf("git worktree add failed, using plain workspace directory instead:\n%s\n", string(out))
				_ = os.WriteFile(filepath.Join(abs, "WORKSPACE_NOTE.md"), []byte(note), 0o644)
			}
		}
	}
	return rel, nil
}

func (a *app) compileContextPack(p project, iss issue) (string, error) {
	brief, _ := a.latestArtifactContent(p.ID, "product_brief", "brief")
	scope, _ := a.latestArtifactContent(p.ID, "accepted_scope", "accepted-scope")
	rel := filepath.Join(appDir, "projects", p.Slug, "context", fmt.Sprintf("issue-%s-dev-context.md", iss.ID))
	content := renderContextPack(p, iss, brief, scope)
	if err := os.WriteFile(filepath.Join(a.root, rel), []byte(content), 0o644); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(content))
	now := time.Now().UTC().Format(time.RFC3339)
	tokens := len(strings.Fields(content))
	if _, err := a.db.Exec(`INSERT INTO context_packs (id, project_id, scope_type, scope_id, purpose, file_path, token_estimate, content_hash, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newID("ctx"), p.ID, "issue", iss.ID, "developer", rel, tokens, hex.EncodeToString(sum[:]), now); err != nil {
		return "", err
	}
	return rel, nil
}

func makeRunEnvironment(p project, iss issue, workspaceRel string) runEnvironment {
	host := "127.0.0.1"
	port := allocateLocalPort(host)
	return runEnvironment{
		ProjectSlug: p.Slug,
		IssueID:     iss.ID,
		Workspace:   workspaceRel,
		PreviewHost: host,
		PreviewPort: port,
		PreviewURL:  fmt.Sprintf("http://%s:%d", host, port),
	}
}

func makeStageEnvironment(stage string) runEnvironment {
	host := "127.0.0.1"
	port := allocateLocalPort(host)
	return runEnvironment{
		IssueID:     stage,
		PreviewHost: host,
		PreviewPort: port,
		PreviewURL:  fmt.Sprintf("http://%s:%d", host, port),
	}
}

func allocateLocalPort(host string) int {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return fallbackPreviewPort()
	}
	defer ln.Close()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return fallbackPreviewPort()
	}
	var n int
	if _, err := fmt.Sscanf(port, "%d", &n); err != nil {
		return fallbackPreviewPort()
	}
	return n
}

func fallbackPreviewPort() int {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 49152
	}
	return 49152 + int(uint16(b[0])<<8|uint16(b[1]))%12000
}

func normalizeListenURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func executeAgent(ctx context.Context, command, promptPath, workspacePath, stdoutPath, stderrPath string, runEnv runEnvironment, onStart func(int)) (int, string, string, string) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = workspacePath
	cmd.Env = append(os.Environ(),
		"AGENTBOARD_PROMPT="+promptPath,
		"AGENTBOARD_PROJECT="+runEnv.ProjectSlug,
		"AGENTBOARD_ISSUE="+runEnv.IssueID,
		"AGENTBOARD_WORKSPACE="+workspacePath,
		"AGENTBOARD_PREVIEW_HOST="+runEnv.PreviewHost,
		"AGENTBOARD_PREVIEW_PORT="+fmt.Sprint(runEnv.PreviewPort),
		"AGENTBOARD_PREVIEW_URL="+runEnv.PreviewURL,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdoutFile, err := os.Create(stdoutPath)
	if err != nil {
		return 0, "failed", "", err.Error()
	}
	defer stdoutFile.Close()
	stderrFile, err := os.Create(stderrPath)
	if err != nil {
		return 0, "failed", "", err.Error()
	}
	defer stderrFile.Close()
	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrFile
	if err := cmd.Start(); err != nil {
		return 0, "failed", "", err.Error()
	}
	pid := cmd.Process.Pid
	if onStart != nil {
		onStart(pid)
	}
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
		return pid, "failed", string(stdout), string(stderr) + "\nrun timed out"
	}
	if err != nil {
		return pid, "failed", string(stdout), string(stderr) + "\n" + err.Error()
	}
	return pid, "success", string(stdout), string(stderr)
}
