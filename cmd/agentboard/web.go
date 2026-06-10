package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func newWebServer(a *app) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.webHome)
	mux.HandleFunc("/projects/", a.webProject)
	mux.HandleFunc("/issues/", a.webIssue)
	mux.HandleFunc("/changes/", a.webChangeAction)
	mux.HandleFunc("/github/", a.webGitHubAction)
	mux.HandleFunc("/artifacts/", a.webArtifact)
	mux.HandleFunc("/runs/", a.webRun)
	return mux
}

func newPreviewServer(a *app, projectSlug, artifactID string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if artifactID != "" {
			http.Redirect(w, r, "/artifacts/"+artifactID, http.StatusSeeOther)
			return
		}
		rows, err := a.listHTMLArtifacts(projectSlug)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>AgentBoard Prototype Preview</title><style>body{font-family:Inter,system-ui,sans-serif;margin:32px;background:#0f172a;color:#e5e7eb}a{color:#93c5fd}.grid{display:grid;gap:16px}.card{padding:16px;border:1px solid #334155;border-radius:14px;background:#111827}.muted{color:#94a3b8}</style></head><body><h1>Prototype Options</h1>`)
		if projectSlug != "" {
			fmt.Fprintf(&b, `<p class="muted">Project: %s</p>`, template.HTMLEscapeString(projectSlug))
		}
		if len(rows) == 0 {
			b.WriteString(`<div class="card">No HTML prototype artifacts found yet. Run <code>agentboard design PROJECT</code> or configure a stage agent to generate HTML mockups.</div>`)
		} else {
			b.WriteString(`<div class="grid">`)
			for _, row := range rows {
				fmt.Fprintf(&b, `<div class="card"><h2><a href="/artifacts/%s">%s / %s</a></h2><p class="muted">%s · v%03d · %s</p></div>`,
					template.URLQueryEscaper(row.ID),
					template.HTMLEscapeString(row.Kind),
					template.HTMLEscapeString(row.Name),
					template.HTMLEscapeString(row.ProjectSlug),
					row.VersionNumber,
					template.HTMLEscapeString(row.FilePath))
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</body></html>`)
		_, _ = w.Write([]byte(b.String()))
	})
	mux.HandleFunc("/artifacts/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/artifacts/")
		if id == "" {
			http.NotFound(w, r)
			return
		}
		row, content, err := a.artifactContent(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if !strings.HasSuffix(strings.ToLower(row.FilePath), ".html") {
			http.Error(w, "artifact is not an HTML prototype", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(content))
	})
	return mux
}

func (a *app) webHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	rows, err := a.db.Query(`SELECT slug, name, status, updated_at FROM projects ORDER BY updated_at DESC`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type row struct {
		Slug      string
		Name      string
		Status    string
		UpdatedAt string
	}
	var projects []row
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.Slug, &item.Name, &item.Status, &item.UpdatedAt); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		projects = append(projects, item)
	}
	renderPage(w, "AgentBoard", homeTemplate, map[string]any{"Projects": projects})
}

func (a *app) webProject(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[0] == "projects" && parts[2] == "action" {
		a.webProjectAction(w, r, parts[1])
		return
	}
	if len(parts) != 2 || parts[0] != "projects" {
		http.NotFound(w, r)
		return
	}
	p, err := a.projectBySlug(parts[1])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	artifacts, err := a.listArtifacts(p.Slug)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	issues, err := a.issueRows(p.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	runs, err := a.runRows(p.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	changes, err := a.changeRows(p.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	counts, err := a.issueStatusCounts(p.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	data := map[string]any{
		"Project":    p,
		"Artifacts":  artifacts,
		"Issues":     issues,
		"Runs":       runs,
		"Changes":    changes,
		"Counts":     counts,
		"GitHubPath": filepath.Join(appDir, "projects", p.Slug, "github", "issues"),
	}
	renderPage(w, p.Name, projectTemplate, data)
}

func (a *app) webProjectAction(w http.ResponseWriter, r *http.Request, slug string) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	action := r.FormValue("action")
	var err error
	switch action {
	case "analyze":
		err = cmdAnalyze(a, []string{slug})
	case "clarify":
		err = cmdClarify(a, []string{slug})
	case "design":
		err = cmdDesign(a, []string{slug})
	case "plan":
		err = cmdPlan(a, []string{slug})
	default:
		err = fmt.Errorf("unknown project action %q", action)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+slug, http.StatusSeeOther)
}

func (a *app) webIssue(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[0] == "issues" && parts[2] == "action" {
		a.webIssueAction(w, r)
		return
	}
	if len(parts) != 2 || parts[0] != "issues" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	issueID := parts[1]
	iss, err := a.getIssue(issueID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	p, err := a.projectForIssue(issueID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	runs, err := a.issueRunRows(issueID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	contextPath, contextContent := a.latestContextPack(issueID)
	renderPage(w, issueID, issueTemplate, map[string]any{
		"Issue":       iss,
		"Project":     p,
		"Runs":        runs,
		"ContextPath": contextPath,
		"Context":     contextContent,
	})
}

func (a *app) webIssueAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "issues" || parts[2] != "action" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	issueID := parts[1]
	p, err := a.projectForIssue(issueID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	action := r.FormValue("action")
	switch action {
	case "ready":
		err = a.setIssueStatus(issueID, "ready")
	case "retry":
		err = a.setIssueStatus(issueID, "ready")
	case "run":
		cfg, cfgErr := a.loadConfig()
		if cfgErr != nil {
			err = cfgErr
			break
		}
		err = a.runIssueWithRetries(issueID, cfg.DefaultAgent, cfg.Runners[cfg.DefaultAgent], cfg.Timeout, cfg.Retries)
	case "cancel":
		err = a.cancelRun(issueID)
	case "qa":
		err = a.reviewIssue(issueID)
	default:
		err = fmt.Errorf("unknown issue action %q", action)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+p.Slug, http.StatusSeeOther)
}

func (a *app) webChangeAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "changes" || parts[2] != "action" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	cr, err := a.changeRequestByID(parts[1])
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	action := r.FormValue("action")
	switch action {
	case "regenerate":
		_, err = a.regenerateChangeRequest(cr.ID)
	default:
		err = fmt.Errorf("unknown change action %q", action)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+cr.ProjectSlug, http.StatusSeeOther)
}

func (a *app) webGitHubAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "github" || parts[2] != "action" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	action := r.FormValue("action")
	switch action {
	case "export":
		if _, err := a.exportGitHubIssueNotes(parts[1]); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, fmt.Sprintf("unknown GitHub action %q", action), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+parts[1], http.StatusSeeOther)
}

func (a *app) webArtifact(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/approval") {
		a.webArtifactApproval(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/artifacts/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	row, content, err := a.artifactContent(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rendered := template.HTML("")
	if strings.HasSuffix(row.FilePath, ".md") {
		rendered = renderMarkdown(content)
	}
	renderPage(w, row.Name, artifactTemplate, map[string]any{"Artifact": row, "Content": content, "Rendered": rendered, "IsHTML": strings.HasSuffix(row.FilePath, ".html")})
}

func (a *app) webArtifactApproval(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/artifacts/"), "/approval")
	row, err := a.artifactRowByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	status := r.FormValue("status")
	if status != "approve" && status != "reject" {
		http.Error(w, "status must be approve or reject", http.StatusBadRequest)
		return
	}
	approvalStatus := "approved"
	if status == "reject" {
		approvalStatus = "rejected"
	}
	typ := r.FormValue("type")
	if typ == "" {
		typ = "manual"
	}
	versionID, projectID, err := a.resolveArtifactVersion(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	approvedAt := sql.NullString{}
	if approvalStatus == "approved" {
		approvedAt = sql.NullString{String: now, Valid: true}
	}
	if _, err := a.db.Exec(`INSERT INTO approvals (id, project_id, artifact_version_id, approval_type, status, approved_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID("appr"), projectID, versionID, typ, approvalStatus, approvedAt, now); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/projects/"+row.ProjectSlug, http.StatusSeeOther)
}

func (a *app) webRun(w http.ResponseWriter, r *http.Request) {
	issueID := strings.TrimPrefix(r.URL.Path, "/runs/")
	if issueID == "" {
		http.NotFound(w, r)
		return
	}
	var stdoutPath, stderrPath, resultPath, promptPath sql.NullString
	var attempt int
	var status string
	err := a.db.QueryRow(`SELECT attempt, status, prompt_path, stdout_path, stderr_path, result_path FROM runs WHERE issue_id = ? ORDER BY attempt DESC LIMIT 1`, issueID).
		Scan(&attempt, &status, &promptPath, &stdoutPath, &stderrPath, &resultPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	read := func(path sql.NullString) string {
		if !path.Valid {
			return ""
		}
		b, _ := os.ReadFile(filepath.Join(a.root, path.String))
		return string(b)
	}
	renderPage(w, "Run "+issueID, runTemplate, map[string]any{
		"IssueID":     issueID,
		"Attempt":     attempt,
		"Status":      status,
		"AutoRefresh": status == "running",
		"Events":      read(runEventsPath(promptPath)),
		"Stdout":      read(stdoutPath),
		"Stderr":      read(stderrPath),
		"Result":      read(resultPath),
	})
}

func runEventsPath(promptPath sql.NullString) sql.NullString {
	if !promptPath.Valid || promptPath.String == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: filepath.Join(filepath.Dir(promptPath.String), "events.jsonl"), Valid: true}
}

func renderPage(w http.ResponseWriter, title, body string, data map[string]any) {
	data["Title"] = title
	tmpl := template.Must(template.New("page").Parse(layoutTemplate + body))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func renderMarkdown(md string) template.HTML {
	var b strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(md))
	inList := false
	inCode := false
	var para []string
	flushPara := func() {
		if len(para) > 0 {
			fmt.Fprintf(&b, "<p>%s</p>\n", template.HTMLEscapeString(strings.Join(para, " ")))
			para = nil
		}
	}
	closeList := func() {
		if inList {
			b.WriteString("</ul>\n")
			inList = false
		}
	}
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			flushPara()
			closeList()
			if inCode {
				b.WriteString("</code></pre>\n")
				inCode = false
			} else {
				b.WriteString("<pre><code>")
				inCode = true
			}
			continue
		}
		if inCode {
			b.WriteString(template.HTMLEscapeString(line))
			b.WriteByte('\n')
			continue
		}
		if trimmed == "" {
			flushPara()
			closeList()
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			flushPara()
			closeList()
			level := 0
			for level < len(trimmed) && trimmed[level] == '#' {
				level++
			}
			if level > 6 {
				level = 6
			}
			text := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, template.HTMLEscapeString(text), level)
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			flushPara()
			if !inList {
				b.WriteString("<ul>\n")
				inList = true
			}
			fmt.Fprintf(&b, "<li>%s</li>\n", template.HTMLEscapeString(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))))
			continue
		}
		para = append(para, trimmed)
	}
	flushPara()
	closeList()
	if inCode {
		b.WriteString("</code></pre>\n")
	}
	return template.HTML(b.String())
}
