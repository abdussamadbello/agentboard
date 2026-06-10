package main

import (
	"bufio"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func appendEvent(root, relPath, eventType, message string) {
	abs := filepath.Join(root, relPath)
	_ = os.MkdirAll(filepath.Dir(abs), 0o755)
	f, err := os.OpenFile(abs, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	line := fmt.Sprintf(`{"ts":%q,"type":%q,"message":%q}`+"\n", time.Now().UTC().Format(time.RFC3339), eventType, message)
	_, _ = f.WriteString(line)
}

func runnerName(agentName, agentCmd, fallback string) string {
	if strings.TrimSpace(agentName) != "" {
		return agentName
	}
	if strings.TrimSpace(agentCmd) == "" {
		return "noop"
	}
	first := strings.Fields(agentCmd)
	if len(first) == 0 {
		return fallback
	}
	return first[0]
}

func isGitRepo(dir string) bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = dir
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

func renderBrief(p project, source string) string {
	headings := extractHeadings(source, 8)
	excerpt := firstParagraph(source)
	return fmt.Sprintf(`# Product Brief

Project: %s

## Summary

%s

## Source Signals

%s

## MVP Interpretation

AgentBoard should convert rough source material into structured product artifacts, an accepted scope, a design artifact, a plan, focused issue context, and a traceable agent run.
`, p.Name, excerpt, bulletList(headings))
}

func renderAssumptions(p project) string {
	return fmt.Sprintf(`# Assumptions

Project: %s

## Safe Assumptions

- The first version is local-first and stores data under .agentboard/.
- Markdown import is enough for the MVP.
- SQLite is the source of truth for workflow state.
- Files remain the human-readable artifact store.

## Important Assumptions

- Generated analysis can be deterministic until external LLM integration is configured.
- Design generation starts with static HTML before React/Tailwind support.
- A single issue run is enough to prove the orchestrator path.

## Blocking Questions

- Which external coding agent command should be used in production: Codex, Claude, OpenCode, or another runner?
- Should generated plans be overwritten, versioned, or require explicit change requests after approval?
`, p.Name)
}

func renderQuestions(p project) string {
	return fmt.Sprintf(`# Clarification Questions

Project: %s

## Blocking

- What command should AgentBoard execute for real developer-agent runs?

## Important

- Which approval gates should be mandatory for non-UI work?
- Should issue IDs be project-global or workspace-global?

## Edge Cases

- How should failed worktree creation be handled in repositories with dirty state?
- What should happen when imported source documents conflict?
`, p.Name)
}

func renderRisks(p project) string {
	return fmt.Sprintf(`# Risks

Project: %s

- Agent subprocesses can be destructive if they run without clear workspace boundaries.
- Generated plans can drift from accepted scope if artifacts are edited manually.
- Token budgets need estimation before real LLM calls are wired in.
- Git worktree creation can fail outside an initialized repository.
`, p.Name)
}

func renderUserRoles(p project) string {
	return fmt.Sprintf(`# User Roles

Project: %s

- Founder or product owner: provides rough source material and approves gates.
- Technical lead: reviews issue breakdown and execution results.
- Designer agent: creates mockups and acceptance checklists.
- Developer agent: executes focused issue prompts.
- QA reviewer: checks results against acceptance criteria.
`, p.Name)
}

func renderUserJourneys(p project) string {
	return fmt.Sprintf(`# User Journeys

Project: %s

## From PRD to Plan

1. Create a project.
2. Import Markdown source material.
3. Generate product analysis.
4. Accept assumptions and scope.
5. Generate phases, sprints, and issues.

## From Issue to Review

1. Mark an issue ready.
2. Compile a focused context pack.
3. Run the configured agent command.
4. Save prompt, logs, events, and result.
5. Move the issue to review or failed.
`, p.Name)
}

func renderAcceptedScope(p project, brief, assumptions, questions string) string {
	return fmt.Sprintf(`# Accepted Scope

Project: %s

Status: approved by default clarification pass

## Product Truth

AgentBoard MVP is a local-first Go CLI that stores state in SQLite and writes versioned artifacts under .agentboard/projects/%s.

## Included

- Project creation
- Markdown source import
- Product brief, assumptions, questions, risks, roles, and journeys
- Accepted scope artifact and approval record
- Static HTML design artifact
- Phase, sprint, and issue generation
- Focused context pack generation
- One issue runner with prompt, logs, result, and status transition

## Deferred

- Hosted web UI
- External tracker sync
- PDF/DOCX import
- Multi-agent scheduling
- Production deployment automation

## Inputs Reviewed

Brief length: %d characters
Assumptions length: %d characters
Questions length: %d characters
`, p.Name, p.Slug, len(brief), len(assumptions), len(questions))
}

func renderDesignHTML(p project) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s - AgentBoard Dashboard</title>
  <style>
    body { margin: 0; font-family: Inter, system-ui, sans-serif; background: #0f172a; color: #e2e8f0; }
    header { padding: 28px 36px; border-bottom: 1px solid #1e293b; background: #111827; }
    main { display: grid; grid-template-columns: 260px 1fr; min-height: calc(100vh - 86px); }
    nav { padding: 24px; border-right: 1px solid #1e293b; background: #020617; }
    nav a { display: block; color: #94a3b8; padding: 10px 12px; text-decoration: none; border-radius: 8px; }
    nav a.active { background: #1d4ed8; color: white; }
    section { padding: 28px 36px; }
    .cards { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px; margin-bottom: 28px; }
    .card, .panel { background: #111827; border: 1px solid #1e293b; border-radius: 14px; padding: 18px; }
    .muted { color: #94a3b8; }
    .board { display: grid; grid-template-columns: repeat(5, 1fr); gap: 14px; }
    .column { background: #020617; border: 1px solid #1e293b; border-radius: 12px; padding: 12px; min-height: 180px; }
    .issue { background: #172554; border: 1px solid #1d4ed8; border-radius: 10px; padding: 12px; margin-top: 10px; }
  </style>
</head>
<body>
  <header>
    <div class="muted">AgentBoard Project</div>
    <h1>%s</h1>
  </header>
  <main>
    <nav>
      <a class="active" href="#">Dashboard</a>
      <a href="#">Documents</a>
      <a href="#">Assumptions</a>
      <a href="#">Design</a>
      <a href="#">Plan</a>
      <a href="#">Runs</a>
    </nav>
    <section>
      <div class="cards">
        <div class="card"><div class="muted">Current Gate</div><h2>Plan Acceptance</h2></div>
        <div class="card"><div class="muted">Issues</div><h2>5</h2></div>
        <div class="card"><div class="muted">Running</div><h2>0</h2></div>
        <div class="card"><div class="muted">Failed</div><h2>0</h2></div>
      </div>
      <div class="panel">
        <h2>Issue Board</h2>
        <div class="board">
          <div class="column"><strong>Backlog</strong><div class="issue">ISS-0001 CLI and state</div></div>
          <div class="column"><strong>Ready</strong></div>
          <div class="column"><strong>Running</strong></div>
          <div class="column"><strong>Review</strong></div>
          <div class="column"><strong>Done</strong></div>
        </div>
      </div>
    </section>
  </main>
</body>
</html>
`, p.Name, p.Name)
}

func renderDesignNotes(p project) string {
	return fmt.Sprintf(`# Design Notes

Project: %s

- Project-first dashboard with workflow navigation.
- Gate status and issue health are visible above the board.
- Artifact views should sit beside approval actions in a later web UI.
- Dark shell keeps generated mockups compact and readable.
`, p.Name)
}

func renderDesignChecklist(p project) string {
	return fmt.Sprintf(`# Design Acceptance Checklist

Project: %s

- [ ] Dashboard shows current gate.
- [ ] Dashboard shows issue counts by state.
- [ ] Navigation includes Documents, Assumptions, Questions, Design, Plan, Issues, Runs, and Review.
- [ ] Issue board exposes Backlog, Ready, Running, Review, Done, Failed, and Blocked states.
`, p.Name)
}

func renderPhasePlan(p project) string {
	return fmt.Sprintf(`# Phase 001: Foundation

Project: %s

Goal: prove the local-first product shaping to agent execution loop.

## Outcomes

- CLI initializes state.
- Source material is imported.
- Product artifacts are generated.
- Planning artifacts and issues exist.
- One issue can run through the runner and reach review.
`, p.Name)
}

func renderSprintPlan(p project) string {
	return fmt.Sprintf(`# Sprint 001

Project: %s

Goal: build the smallest end-to-end AgentBoard MVP.

## Issues

- ISS-0001 Create Go CLI and initialize local state
- ISS-0002 Import Markdown source documents
- ISS-0003 Generate product analysis artifacts
- ISS-0004 Generate accepted scope and planning artifacts
- ISS-0005 Run one issue through an agent subprocess
`, p.Name)
}

func defaultPlanIssues() []issueSpec {
	return []issueSpec{
		{"ISS-0001", "Create Go CLI and initialize local state", 1, issueBody("Create Go CLI and initialize local state", []string{"agentboard init creates .agentboard/agent.db", "SQLite schema contains project, artifact, issue, run, approval, and context tables", "Command output is clear on success or failure"})},
		{"ISS-0002", "Import Markdown source documents", 1, issueBody("Import Markdown source documents", []string{"source add copies Markdown into project sources", "source artifact is versioned", "non-Markdown files are rejected in MVP"})},
		{"ISS-0003", "Generate product analysis artifacts", 2, issueBody("Generate product analysis artifacts", []string{"analyze writes brief, assumptions, questions, risks, roles, and journeys", "Artifacts are scoped to the project", "Generated content references the imported source material"})},
		{"ISS-0004", "Generate accepted scope and planning artifacts", 2, issueBody("Generate accepted scope and planning artifacts", []string{"clarify writes accepted scope and approval record", "plan creates phase, sprint, and issue records", "issue specs are written to project folders"})},
		{"ISS-0005", "Run one issue through an agent subprocess", 2, issueBody("Run one issue through an agent subprocess", []string{"run creates a focused context pack", "run saves prompt, stdout, stderr, events, and result", "successful run moves issue to review; failed run moves issue to failed"})},
	}
}

func issueBody(title string, acceptance []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintln(&b, "## Acceptance Criteria")
	fmt.Fprintln(&b)
	for _, item := range acceptance {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "## Implementation Notes")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Work from the focused context pack generated for this issue. Keep changes scoped to the issue acceptance criteria.")
	return b.String()
}

func renderContextPack(p project, iss issue, brief, scope string) string {
	return fmt.Sprintf(`# Developer Context Pack

Project: %s (%s)
Issue: %s
Mode: %s
Priority: P%d

## Issue

%s

## Project Brief

%s

## Accepted Scope

%s

## Coding Rules

- Work only on this issue's acceptance criteria.
- Keep logs and results readable.
- Run relevant tests before reporting success.
- Do not overwrite unrelated artifacts.
`, p.Name, p.Slug, iss.ID, iss.Mode, iss.Priority, iss.Body, fallbackText(brief, "No product brief generated yet."), fallbackText(scope, "No accepted scope generated yet."))
}

func renderPrompt(p project, iss issue, contextRel, workspaceRel string, runEnv runEnvironment) string {
	return fmt.Sprintf(`# AgentBoard Developer Prompt

You are executing one AgentBoard issue.

Project: %s
Issue: %s
Workspace: %s
Context pack: %s
Preview URL: %s

Read the context pack, implement the issue, run relevant tests, and write a concise result summary.

If you need to show an HTML or app prototype, bind the temporary preview server to %s:%d and report %s. Do not use a hard-coded shared port.
`, p.Name, iss.ID, workspaceRel, contextRel, runEnv.PreviewURL, runEnv.PreviewHost, runEnv.PreviewPort, runEnv.PreviewURL)
}

func renderRunResult(issueID string, attempt int, finalStatus, contextRel, workspaceRel, output string) string {
	return fmt.Sprintf(`# Run Result

Issue: %s
Attempt: %03d
Final status: %s
Context pack: %s
Workspace: %s

## Output Summary

%s
`, issueID, attempt, finalStatus, contextRel, workspaceRel, fallbackText(strings.TrimSpace(output), "No output captured."))
}

func renderQAResult(p project, iss issue, recommendation string, findings []string, resultPath sql.NullString) string {
	path := "No run result found."
	if resultPath.Valid {
		path = resultPath.String
	}
	return fmt.Sprintf(`# QA Review

Project: %s
Issue: %s
Recommendation: %s
Run result: %s

## Findings

%s

## Acceptance Criteria Checked

%s
`, p.Name, iss.ID, recommendation, path, bulletList(findings), extractAcceptanceCriteria(iss.Body))
}

func artifactPathForVersion(db *sql.DB, versionID string) string {
	var path string
	_ = db.QueryRow(`SELECT file_path FROM artifact_versions WHERE id = ?`, versionID).Scan(&path)
	return path
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "project"
	}
	return s
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}

func splitCSV(s string) []string {
	raw := strings.Split(s, ",")
	var out []string
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) >= 2 {
		lines = lines[1:]
	}
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

func extractAcceptanceCriteria(body string) string {
	lower := strings.ToLower(body)
	idx := strings.Index(lower, "## acceptance criteria")
	if idx < 0 {
		return "No explicit acceptance criteria section found."
	}
	rest := body[idx:]
	next := strings.Index(strings.ToLower(rest[len("## acceptance criteria"):]), "\n## ")
	if next >= 0 {
		return strings.TrimSpace(rest[:len("## acceptance criteria")+next])
	}
	return strings.TrimSpace(rest)
}

func extractHeadings(markdown string, limit int) []string {
	var headings []string
	scanner := bufio.NewScanner(strings.NewReader(markdown))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") {
			line = strings.TrimSpace(strings.TrimLeft(line, "#"))
			if line != "" {
				headings = append(headings, line)
			}
		}
		if len(headings) >= limit {
			break
		}
	}
	if len(headings) == 0 {
		headings = append(headings, "Imported Markdown source")
	}
	return headings
}

func firstParagraph(markdown string) string {
	scanner := bufio.NewScanner(strings.NewReader(markdown))
	var lines []string
	inFence := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence || line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			if len(lines) > 0 {
				break
			}
			continue
		}
		lines = append(lines, line)
		if len(strings.Join(lines, " ")) > 300 {
			break
		}
	}
	out := strings.Join(lines, " ")
	if out == "" {
		return "The imported source describes a local-first AI product development orchestrator."
	}
	if len(out) > 500 {
		return out[:500] + "..."
	}
	return out
}

func bulletList(items []string) string {
	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	return strings.TrimRight(b.String(), "\n")
}

func fallbackText(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
