package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func cmdAnalyze(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard analyze rfq-platform")
	}
	p, err := a.projectBySlug(args[0])
	if err != nil {
		return err
	}
	source, err := a.combinedSource(p)
	if err != nil {
		return err
	}
	brief := renderBrief(p, source)
	assumptions := renderAssumptions(p)
	questions := renderQuestions(p)
	risks := renderRisks(p)
	roles := renderUserRoles(p)
	journeys := renderUserJourneys(p)
	if aiBrief, used, err := a.generateProductArtifact("product brief", p, source, brief); err != nil {
		return err
	} else if used {
		brief = aiBrief
	}
	if aiAssumptions, used, err := a.generateProductArtifact("assumptions classified as safe, important, blocking questions, and edge cases", p, source, assumptions); err != nil {
		return err
	} else if used {
		assumptions = aiAssumptions
	}
	if aiQuestions, used, err := a.generateProductArtifact("clarification questions grouped by blocking, important, and edge cases", p, source, questions); err != nil {
		return err
	} else if used {
		questions = aiQuestions
	}
	if aiRisks, used, err := a.generateProductArtifact("risk register", p, source, risks); err != nil {
		return err
	} else if used {
		risks = aiRisks
	}
	if aiRoles, used, err := a.generateProductArtifact("user roles", p, source, roles); err != nil {
		return err
	} else if used {
		roles = aiRoles
	}
	if aiJourneys, used, err := a.generateProductArtifact("user journeys", p, source, journeys); err != nil {
		return err
	} else if used {
		journeys = aiJourneys
	}

	writes := []struct {
		kind    string
		name    string
		dir     string
		content string
	}{
		{"product_brief", "brief", filepath.Join("product", "brief"), brief},
		{"assumptions", "assumptions", filepath.Join("product", "assumptions"), assumptions},
		{"clarifications", "questions", filepath.Join("product", "questions"), questions},
		{"risks", "risks", filepath.Join("product", "risks"), risks},
		{"user_roles", "user-roles", filepath.Join("product", "user-roles"), roles},
		{"user_journeys", "user-journeys", filepath.Join("product", "user-journeys"), journeys},
	}
	for _, w := range writes {
		if _, err := a.writeArtifact(p, "project", p.ID, w.kind, w.name, w.dir, ".md", w.content, "draft", "product-analyst", "Generated from imported Markdown sources"); err != nil {
			return err
		}
	}
	fmt.Printf("generated product analysis for %s\n", p.Slug)
	return nil
}

func cmdClarify(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard clarify rfq-platform")
	}
	p, err := a.projectBySlug(args[0])
	if err != nil {
		return err
	}
	brief, _ := a.latestArtifactContent(p.ID, "product_brief", "brief")
	assumptions, _ := a.latestArtifactContent(p.ID, "assumptions", "assumptions")
	questions, _ := a.latestArtifactContent(p.ID, "clarifications", "questions")
	scope := renderAcceptedScope(p, brief, assumptions, questions)
	if aiScope, used, err := a.generateAcceptedScope(p, brief, assumptions, questions, scope); err != nil {
		return err
	} else if used {
		scope = aiScope
	}
	versionID, err := a.writeArtifact(p, "project", p.ID, "accepted_scope", "accepted-scope", filepath.Join("product", "accepted-scope"), ".md", scope, "approved", "clarification-agent", "Accepted defaults from generated assumptions and questions")
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`INSERT INTO approvals (id, project_id, artifact_version_id, approval_type, status, approved_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID("appr"), p.ID, versionID, "clarification_gate", "approved", now, now); err != nil {
		return err
	}
	fmt.Printf("created accepted scope for %s\n", p.Slug)
	return nil
}

func cmdDesign(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard design rfq-platform")
	}
	p, err := a.projectBySlug(args[0])
	if err != nil {
		return err
	}
	if _, err := a.ensurePhase(p, "phase-001-foundation", "Foundation", "Walking skeleton and first usable workflow", 1); err != nil {
		return err
	}
	html := renderDesignHTML(p)
	notes := renderDesignNotes(p)
	checklist := renderDesignChecklist(p)
	if aiHTML, aiNotes, aiChecklist, used, err := a.generateDesignArtifacts(p, html, notes, checklist); err != nil {
		return err
	} else if used {
		html, notes, checklist = aiHTML, aiNotes, aiChecklist
	}
	base := filepath.Join("phases", "phase-001-foundation", "design", "dashboard")
	if _, err := a.writeArtifact(p, "phase", "phase-001-foundation", "ux_mockup", "dashboard", base, ".html", html, "draft", "designer-agent", "Generated static dashboard mockup"); err != nil {
		return err
	}
	if _, err := a.writeArtifact(p, "phase", "phase-001-foundation", "design_notes", "dashboard-notes", base, ".md", notes, "draft", "designer-agent", "Generated design notes"); err != nil {
		return err
	}
	if _, err := a.writeArtifact(p, "phase", "phase-001-foundation", "design_acceptance", "acceptance-checklist", base, ".md", checklist, "draft", "designer-agent", "Generated design acceptance checklist"); err != nil {
		return err
	}
	fmt.Printf("generated design artifacts for %s\n", p.Slug)
	return nil
}

func cmdPlan(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard plan rfq-platform")
	}
	p, err := a.projectBySlug(args[0])
	if err != nil {
		return err
	}
	count, err := a.issueCount(p.ID)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("project already has %d issues; refusing to duplicate plan", count)
	}
	phaseID, err := a.ensurePhase(p, "phase-001-foundation", "Foundation", "Walking skeleton and first usable workflow", 1)
	if err != nil {
		return err
	}
	sprintID, err := a.ensureSprint(p, phaseID, "sprint-001", "Sprint 001", "Prove the AgentBoard MVP workflow end to end", 1)
	if err != nil {
		return err
	}
	phaseMD := renderPhasePlan(p)
	sprintMD := renderSprintPlan(p)
	issues := defaultPlanIssues()
	if aiPhase, aiSprint, aiIssues, used, err := a.generatePlanArtifacts(p, phaseMD, sprintMD, issues); err != nil {
		return err
	} else if used {
		phaseMD = aiPhase
		sprintMD = aiSprint
		if len(aiIssues) > 0 {
			issues = aiIssues
		}
	}
	if err := os.MkdirAll(a.projectPath(p.Slug, "phases", "phase-001-foundation", "sprints", "sprint-001", "issues"), 0o755); err != nil {
		return err
	}
	if _, err := a.writeArtifact(p, "phase", phaseID, "phase_plan", "phase", filepath.Join("phases", "phase-001-foundation"), ".md", phaseMD, "draft", "planner-agent", "Generated MVP phase"); err != nil {
		return err
	}
	if _, err := a.writeArtifact(p, "sprint", sprintID, "sprint_plan", "sprint", filepath.Join("phases", "phase-001-foundation", "sprints", "sprint-001"), ".md", sprintMD, "draft", "planner-agent", "Generated MVP sprint"); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, spec := range issues {
		if _, err := a.db.Exec(`INSERT INTO issues (id, project_id, phase_id, sprint_id, title, body, status, priority, mode, agent, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			spec.ID, p.ID, phaseID, sprintID, spec.Title, spec.Body, "backlog", spec.Priority, "standard", "codex", now, now); err != nil {
			return err
		}
		dir := filepath.Join("phases", "phase-001-foundation", "sprints", "sprint-001", "issues", spec.ID)
		if _, err := a.writeArtifact(p, "issue", spec.ID, "issue_spec", "issue", dir, ".md", spec.Body, "draft", "planner-agent", "Generated issue spec"); err != nil {
			return err
		}
	}
	fmt.Printf("created 1 phase, 1 sprint, and %d issues for %s\n", len(issues), p.Slug)
	return nil
}

func cmdIssue(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard issue list|ready")
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("issue list", flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return a.listIssues(*projectSlug)
	case "ready":
		if len(args) != 2 {
			return errors.New("usage: agentboard issue ready ISS-0001")
		}
		return a.setIssueStatus(args[1], "ready")
	case "depend":
		if len(args) != 3 {
			return errors.New("usage: agentboard issue depend ISS-0002 ISS-0001")
		}
		return a.addIssueDependency(args[1], args[2])
	default:
		return errors.New("usage: agentboard issue list|ready|depend")
	}
}

func cmdRun(a *app, args []string) error {
	if len(args) >= 1 && args[0] == "cancel" {
		if len(args) != 2 {
			return errors.New("usage: agentboard run cancel ISS-0001")
		}
		return a.cancelRun(args[1])
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	issueID := fs.String("issue", "", "issue id")
	agentName := fs.String("agent", "", "configured agent runner name")
	agentCmd := fs.String("agent-cmd", "", "agent command to execute; receives prompt path in AGENTBOARD_PROMPT")
	timeout := fs.Duration("timeout", 0, "run timeout, for example 30m or 120s")
	retries := fs.Int("retries", -1, "number of retries after a failed run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *issueID == "" {
		return errors.New("usage: agentboard run --issue ISS-0001 [--agent-cmd \"codex exec ...\"]")
	}
	cfg, err := a.loadConfig()
	if err != nil {
		return err
	}
	resolvedAgent := *agentName
	if resolvedAgent == "" {
		resolvedAgent = cfg.DefaultAgent
	}
	resolvedCmd := *agentCmd
	if resolvedCmd == "" && resolvedAgent != "" {
		resolvedCmd = cfg.Runners[resolvedAgent]
	}
	resolvedTimeout := *timeout
	if resolvedTimeout == 0 {
		resolvedTimeout = cfg.Timeout
	}
	resolvedRetries := *retries
	if resolvedRetries < 0 {
		resolvedRetries = cfg.Retries
	}
	return a.runIssueWithRetries(*issueID, resolvedAgent, resolvedCmd, resolvedTimeout, resolvedRetries)
}

func cmdOrchestrate(a *app, args []string) error {
	fs := flag.NewFlagSet("orchestrate", flag.ContinueOnError)
	projectSlug := fs.String("project", "", "project slug")
	concurrency := fs.Int("concurrency", 2, "maximum parallel issue runs")
	minConcurrency := fs.Int("min-concurrency", 1, "minimum parallel issue runs for adaptive orchestration")
	adaptive := fs.Bool("adaptive", true, "automatically increase/decrease concurrency during orchestration")
	poll := fs.Duration("poll", 5*time.Second, "poll interval when waiting for more runnable work")
	once := fs.Bool("once", false, "run one dispatch wave, then stop")
	qa := fs.Bool("qa", true, "run QA after each successful issue run")
	agentName := fs.String("agent", "", "configured agent runner name")
	agentCmd := fs.String("agent-cmd", "", "agent command to execute")
	timeout := fs.Duration("timeout", 0, "per-issue run timeout")
	retries := fs.Int("retries", -1, "per-issue retries after failure")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *projectSlug == "" {
		return errors.New("usage: agentboard orchestrate --project rfq-platform [--concurrency 3]")
	}
	if *concurrency < 1 {
		return errors.New("concurrency must be at least 1")
	}
	if *minConcurrency < 1 {
		return errors.New("min-concurrency must be at least 1")
	}
	if *minConcurrency > *concurrency {
		return errors.New("min-concurrency cannot be greater than concurrency")
	}
	if *poll <= 0 {
		return errors.New("poll interval must be positive")
	}
	cfg, err := a.loadConfig()
	if err != nil {
		return err
	}
	resolvedAgent := *agentName
	if resolvedAgent == "" {
		resolvedAgent = cfg.DefaultAgent
	}
	resolvedCmd := *agentCmd
	if resolvedCmd == "" && resolvedAgent != "" {
		resolvedCmd = cfg.Runners[resolvedAgent]
	}
	resolvedTimeout := *timeout
	if resolvedTimeout == 0 {
		resolvedTimeout = cfg.Timeout
	}
	resolvedRetries := *retries
	if resolvedRetries < 0 {
		resolvedRetries = cfg.Retries
	}
	return a.orchestrateProject(orchestratorOptions{
		ProjectSlug:    *projectSlug,
		Concurrency:    *concurrency,
		MinConcurrency: *minConcurrency,
		Adaptive:       *adaptive,
		PollInterval:   *poll,
		Once:           *once,
		QA:             *qa,
		AgentName:      resolvedAgent,
		AgentCmd:       resolvedCmd,
		Timeout:        resolvedTimeout,
		Retries:        resolvedRetries,
	})
}

func cmdConfig(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard config show|set-runner|set-default|set-timeout|set-ai")
	}
	switch args[0] {
	case "show":
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		fmt.Print(cfg.String())
		return nil
	case "set-runner":
		if len(args) < 3 {
			return errors.New(`usage: agentboard config set-runner codex "codex exec ..."`)
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.Runners[args[1]] = strings.Join(args[2:], " ")
		return a.saveConfig(cfg)
	case "set-default":
		if len(args) != 2 {
			return errors.New("usage: agentboard config set-default codex")
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.DefaultAgent = args[1]
		return a.saveConfig(cfg)
	case "set-timeout":
		if len(args) != 2 {
			return errors.New("usage: agentboard config set-timeout 30m")
		}
		d, err := time.ParseDuration(args[1])
		if err != nil {
			return err
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.Timeout = d
		return a.saveConfig(cfg)
	case "set-retries":
		if len(args) != 2 {
			return errors.New("usage: agentboard config set-retries 1")
		}
		var retries int
		if _, err := fmt.Sscanf(args[1], "%d", &retries); err != nil || retries < 0 {
			return errors.New("retries must be a non-negative integer")
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.Retries = retries
		return a.saveConfig(cfg)
	case "set-ai":
		if len(args) < 2 || len(args) > 3 {
			return errors.New("usage: agentboard config set-ai auto|template|openai [model]")
		}
		provider := args[1]
		if provider != "auto" && provider != "template" && provider != "openai" {
			return errors.New("AI provider must be auto, template, or openai")
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.AIProvider = provider
		if len(args) == 3 {
			cfg.OpenAIModel = args[2]
		}
		return a.saveConfig(cfg)
	case "set-stage-provider":
		if len(args) != 2 {
			return errors.New("usage: agentboard config set-stage-provider cli|api|template")
		}
		provider := args[1]
		if provider != "cli" && provider != "api" && provider != "template" {
			return errors.New("stage provider must be cli, api, or template")
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.StageProvider = provider
		return a.saveConfig(cfg)
	case "set-stage-agent":
		if len(args) < 3 {
			return errors.New(`usage: agentboard config set-stage-agent product "codex exec"`)
		}
		stage := args[1]
		if !validStage(stage) {
			return errors.New("stage must be product, clarify, design, planner, qa, or change")
		}
		cfg, err := a.loadConfig()
		if err != nil {
			return err
		}
		cfg.StageAgents[stage] = strings.Join(args[2:], " ")
		return a.saveConfig(cfg)
	default:
		return errors.New("usage: agentboard config show|set-runner|set-default|set-timeout|set-ai|set-stage-provider|set-stage-agent")
	}
}

func cmdServe(a *app, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srv := newWebServer(a)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	fmt.Printf("serving AgentBoard at http://%s\n", normalizeListenURL(ln.Addr().String()))
	return http.Serve(ln, srv)
}

func cmdPreview(a *app, args []string) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	projectSlug := fs.String("project", "", "project slug")
	artifactID := fs.String("artifact", "", "specific HTML artifact or version id")
	addr := fs.String("addr", "127.0.0.1:0", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *projectSlug == "" && *artifactID == "" {
		return errors.New("usage: agentboard preview --project rfq-platform [--artifact art_123] [--addr 127.0.0.1:0]")
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url := "http://" + normalizeListenURL(ln.Addr().String())
	if *artifactID != "" {
		url += "/artifacts/" + *artifactID
	}
	fmt.Printf("serving AgentBoard prototype preview at %s\n", url)
	return http.Serve(ln, newPreviewServer(a, *projectSlug, *artifactID))
}

func cmdArtifact(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard artifact list|show")
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("artifact list", flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		rows, err := a.listArtifacts(*projectSlug)
		if err != nil {
			return err
		}
		for _, row := range rows {
			fmt.Printf("%-16s %-12s %-18s v%03d %-9s %s\n", row.ID, row.ProjectSlug, row.Kind+"/"+row.Name, row.VersionNumber, row.Status, row.FilePath)
		}
		return nil
	case "show":
		if len(args) != 2 {
			return errors.New("usage: agentboard artifact show <artifact-id|version-id>")
		}
		row, content, err := a.artifactContent(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("%s %s/%s v%03d [%s]\n%s\n\n", row.ID, row.Kind, row.Name, row.VersionNumber, row.Status, row.FilePath)
		fmt.Print(content)
		if !strings.HasSuffix(content, "\n") {
			fmt.Println()
		}
		return nil
	default:
		return errors.New("usage: agentboard artifact list|show")
	}
}

func cmdApproval(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard approval list|approve|reject")
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("approval list", flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return a.listApprovals(*projectSlug)
	case "approve", "reject":
		if len(args) < 2 {
			return fmt.Errorf("usage: agentboard approval %s <artifact-id|version-id> --type design_acceptance", args[0])
		}
		fs := flag.NewFlagSet("approval "+args[0], flag.ContinueOnError)
		approvalType := fs.String("type", "manual", "approval type")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		status := "approved"
		if args[0] == "reject" {
			status = "rejected"
		}
		versionID, projectID, err := a.resolveArtifactVersion(args[1])
		if err != nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		approvedAt := sql.NullString{}
		if status == "approved" {
			approvedAt = sql.NullString{String: now, Valid: true}
		}
		if _, err := a.db.Exec(`INSERT INTO approvals (id, project_id, artifact_version_id, approval_type, status, approved_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			newID("appr"), projectID, versionID, *approvalType, status, approvedAt, now); err != nil {
			return err
		}
		fmt.Printf("%s %s as %s\n", args[1], status, *approvalType)
		return nil
	default:
		return errors.New("usage: agentboard approval list|approve|reject")
	}
}

func cmdChange(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard change create|list|regenerate|close")
	}
	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("change create", flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		summary := fs.String("summary", "", "change summary")
		affects := fs.String("affects", "", "comma-separated affected artifact/issue ids")
		source := fs.String("source", "cli", "source")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *projectSlug == "" || *summary == "" {
			return errors.New(`usage: agentboard change create --project rfq-platform --summary "Make dashboard simpler" --affects ISS-0003,ISS-0004`)
		}
		p, err := a.projectBySlug(*projectSlug)
		if err != nil {
			return err
		}
		id, err := a.createChangeRequest(p, *source, *summary, *affects)
		if err != nil {
			return err
		}
		fmt.Printf("created change request %s\n", id)
		return nil
	case "list":
		fs := flag.NewFlagSet("change list", flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return a.listChangeRequests(*projectSlug)
	case "regenerate":
		if len(args) != 2 {
			return errors.New("usage: agentboard change regenerate CR-0001")
		}
		count, err := a.regenerateChangeRequest(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("regenerated %d artifacts for %s\n", count, args[1])
		return nil
	case "close":
		if len(args) != 2 {
			return errors.New("usage: agentboard change close CR-0001")
		}
		now := time.Now().UTC().Format(time.RFC3339)
		res, err := a.db.Exec(`UPDATE change_requests SET status = ?, updated_at = ? WHERE id = ?`, "closed", now, args[1])
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return fmt.Errorf("change request %q not found", args[1])
		}
		fmt.Printf("%s closed\n", args[1])
		return nil
	default:
		return errors.New("usage: agentboard change create|list|regenerate|close")
	}
}

func cmdQA(a *app, args []string) error {
	if len(args) < 1 || args[0] != "review" {
		return errors.New("usage: agentboard qa review ISS-0001")
	}
	if len(args) != 2 {
		return errors.New("usage: agentboard qa review ISS-0001")
	}
	return a.reviewIssue(args[1])
}

func cmdStatus(a *app) error {
	rows, err := a.db.Query(`SELECT slug, status FROM projects ORDER BY created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		found = true
		var slug, status string
		if err := rows.Scan(&slug, &status); err != nil {
			return err
		}
		p, err := a.projectBySlug(slug)
		if err != nil {
			return err
		}
		counts, err := a.issueStatusCounts(p.ID)
		if err != nil {
			return err
		}
		fmt.Printf("%s [%s]\n", slug, status)
		for _, key := range []string{"backlog", "ready", "running", "review", "done", "failed", "blocked"} {
			fmt.Printf("  %-8s %d\n", key, counts[key])
		}
	}
	if !found {
		fmt.Println("no projects")
	}
	return rows.Err()
}

func cmdLogs(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard logs ISS-0001")
	}
	var stdoutPath, stderrPath, resultPath sql.NullString
	var attempt int
	var status string
	err := a.db.QueryRow(`SELECT attempt, status, stdout_path, stderr_path, result_path FROM runs WHERE issue_id = ? ORDER BY attempt DESC LIMIT 1`, args[0]).
		Scan(&attempt, &status, &stdoutPath, &stderrPath, &resultPath)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no runs found for %s", args[0])
		}
		return err
	}
	fmt.Printf("%s attempt %d [%s]\n", args[0], attempt, status)
	for _, item := range []struct {
		label string
		path  sql.NullString
	}{
		{"stdout", stdoutPath},
		{"stderr", stderrPath},
		{"result", resultPath},
	} {
		if !item.path.Valid || item.path.String == "" {
			continue
		}
		fmt.Printf("\n== %s: %s ==\n", item.label, item.path.String)
		content, err := os.ReadFile(filepath.Join(a.root, item.path.String))
		if err != nil {
			fmt.Printf("(cannot read: %v)\n", err)
			continue
		}
		fmt.Print(string(content))
		if len(content) > 0 && content[len(content)-1] != '\n' {
			fmt.Println()
		}
	}
	return nil
}

func cmdRetry(a *app, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agentboard retry ISS-0001")
	}
	if err := a.setIssueStatus(args[0], "ready"); err != nil {
		return err
	}
	fmt.Printf("%s moved to ready\n", args[0])
	return nil
}
