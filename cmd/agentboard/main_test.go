package main

import (
	"archive/zip"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	got := slugify(" RFQ Platform!! ")
	if got != "rfq-platform" {
		t.Fatalf("slugify returned %q", got)
	}
}

func TestParseSourceAddArgsAllowsFlagAfterPath(t *testing.T) {
	src, project, err := parseSourceAddArgs([]string{"./prd.md", "--project", "rfq-platform"})
	if err != nil {
		t.Fatal(err)
	}
	if src != "./prd.md" || project != "rfq-platform" {
		t.Fatalf("got src=%q project=%q", src, project)
	}
}

func TestConfigStringIncludesRunners(t *testing.T) {
	cfg := appConfig{
		DefaultAgent: "codex",
		Timeout:      15 * time.Minute,
		Runners:      map[string]string{"codex": "codex exec", "noop": ""},
	}
	out := cfg.String()
	for _, want := range []string{"default_agent: codex", "timeout: 15m0s", "retries: 0", "stage_provider:", "stage_agents:", `codex: "codex exec"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("config output missing %q in:\n%s", want, out)
		}
	}
}

func TestGenerateStageCLI(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	cfg := defaultConfig()
	cfg.StageProvider = "cli"
	cfg.StageAgents["product"] = "printf stage-output"
	if err := a.saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	out, used, err := a.generateStage("product", "system", "user", 100)
	if err != nil {
		t.Fatal(err)
	}
	if !used || out != "stage-output" {
		t.Fatalf("got used=%v out=%q", used, out)
	}
}

func TestGenerateStageCLIReceivesPreviewURL(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	cfg := defaultConfig()
	cfg.StageProvider = "cli"
	cfg.StageAgents["design"] = "printenv AGENTBOARD_PREVIEW_URL"
	if err := a.saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	out, used, err := a.generateStage("design", "system", "user", 100)
	if err != nil {
		t.Fatal(err)
	}
	if !used || !strings.HasPrefix(out, "http://127.0.0.1:") {
		t.Fatalf("got used=%v out=%q", used, out)
	}
}

func TestRenderMarkdown(t *testing.T) {
	html := string(renderMarkdown("# Title\n\n- one\n- two\n\nBody"))
	for _, want := range []string{"<h1>Title</h1>", "<li>one</li>", "<p>Body</p>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("rendered markdown missing %q in:\n%s", want, html)
		}
	}
}

func TestExtractAcceptanceCriteria(t *testing.T) {
	body := "# Issue\n\n## Acceptance Criteria\n\n- first\n\n## Notes\n\nlater"
	got := extractAcceptanceCriteria(body)
	if !strings.Contains(got, "- first") || strings.Contains(got, "later") {
		t.Fatalf("unexpected acceptance criteria:\n%s", got)
	}
}

func TestExtractResponseText(t *testing.T) {
	data := []byte(`{"output":[{"content":[{"type":"output_text","text":"hello"},{"type":"output_text","text":"world"}]}]}`)
	got := extractResponseText(data)
	if got != "hello\nworld" {
		t.Fatalf("unexpected response text %q", got)
	}
}

func TestExtractHTMLText(t *testing.T) {
	got := extractHTMLText(`<html><style>.x{}</style><body><h1>Title</h1><script>x()</script><p>A &amp; B</p></body></html>`)
	if got != "Title A & B" {
		t.Fatalf("unexpected html text %q", got)
	}
}

func TestExtractDOCXText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.docx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>Hello</w:t></w:r></w:p><w:p><w:r><w:t>World</w:t></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := extractDOCXText(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "World") {
		t.Fatalf("unexpected docx text %q", got)
	}
}

func TestCollectMarkdownFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "extracted"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extracted", "b.md"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := collectMarkdownFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(files, ",")
	if !strings.Contains(got, "a.md") || !strings.Contains(got, filepath.Join("extracted", "b.md")) {
		t.Fatalf("unexpected files %v", files)
	}
}

func TestRegenerateArtifactContentIncludesChange(t *testing.T) {
	row := artifactRow{Kind: "product_brief", Name: "brief"}
	cr := changeRequest{ID: "CR-0001", Summary: "Make it simpler"}
	got := regenerateArtifactContent(row, "old content", cr)
	for _, want := range []string{"CR-0001", "Make it simpler", "old content"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRegenerateIssueBodyIncludesAcceptanceSource(t *testing.T) {
	iss := issue{ID: "ISS-0001", Title: "Build thing", Body: "## Acceptance Criteria\n\n- works"}
	cr := changeRequest{ID: "CR-0002", Summary: "Update thing"}
	got := regenerateIssueBody(iss, cr)
	if !strings.Contains(got, "CR-0002") || !strings.Contains(got, "Acceptance Criteria") {
		t.Fatalf("unexpected regenerated issue:\n%s", got)
	}
}

func TestRunEventsPath(t *testing.T) {
	got := runEventsPath(sqlNullString(".agentboard/projects/demo/runs/ISS-0001/attempt-001/prompt.md"))
	if !got.Valid || !strings.HasSuffix(got.String, filepath.Join("attempt-001", "events.jsonl")) {
		t.Fatalf("unexpected events path: %+v", got)
	}
}

func TestInferDependenciesFromIssueBody(t *testing.T) {
	body := "# Build child\n\n## Dependencies\n\n- ISS-0001\n- ISS-0003\n\n## Acceptance Criteria\n\n- works\n"
	got := strings.Join(inferDependenciesFromIssueBody("ISS-0002", body), ",")
	if got != "ISS-0001,ISS-0003" {
		t.Fatalf("unexpected deps %q", got)
	}
}

func TestOrchestrateProjectRunsDependencyDAG(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if err := cmdInit(a); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	p := project{ID: "prj_test", Name: "Demo", Slug: "demo", Status: "active"}
	if _, err := a.db.Exec(`INSERT INTO projects (id, name, slug, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, p.ID, p.Name, p.Slug, p.Status, now, now); err != nil {
		t.Fatal(err)
	}
	if err := ensureProjectDirs(a.root, p.Slug); err != nil {
		t.Fatal(err)
	}
	parentBody := issueBody("Parent", []string{"parent works"})
	childBody := issueBody("Child", []string{"child works"}) + "\n## Dependencies\n\n- ISS-0001\n"
	for _, row := range []struct {
		id       string
		title    string
		body     string
		priority int
	}{
		{"ISS-0001", "Parent", parentBody, 1},
		{"ISS-0002", "Child", childBody, 2},
	} {
		if _, err := a.db.Exec(`INSERT INTO issues (id, project_id, title, body, status, priority, mode, agent, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.id, p.ID, row.title, row.body, "backlog", row.priority, "standard", "noop", now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.orchestrateProject(orchestratorOptions{ProjectSlug: p.Slug, Concurrency: 2, PollInterval: time.Millisecond, QA: true, AgentName: "noop"}); err != nil {
		t.Fatal(err)
	}
	counts, err := a.issueStatusCounts(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if counts["done"] != 2 {
		t.Fatalf("expected two done issues, got counts=%v", counts)
	}
}

func TestAdjustConcurrencyAdaptive(t *testing.T) {
	opts := orchestratorOptions{Concurrency: 5, MinConcurrency: 1, Adaptive: true}
	if got := adjustConcurrency(1, opts, orchestratorWave{Started: 1}, 4); got != 2 {
		t.Fatalf("expected scale up to 2, got %d", got)
	}
	if got := adjustConcurrency(4, opts, orchestratorWave{Started: 4, Failures: 1}, 4); got != 2 {
		t.Fatalf("expected multiplicative decrease to 2, got %d", got)
	}
	if got := adjustConcurrency(1, opts, orchestratorWave{Started: 1, Failures: 1}, 4); got != 1 {
		t.Fatalf("expected min bound 1, got %d", got)
	}
}

func TestAdjustConcurrencyFixedMode(t *testing.T) {
	opts := orchestratorOptions{Concurrency: 4, MinConcurrency: 1, Adaptive: false}
	if got := adjustConcurrency(1, opts, orchestratorWave{Started: 1, Failures: 1}, 3); got != 4 {
		t.Fatalf("expected fixed max concurrency 4, got %d", got)
	}
}

func TestMakeRunEnvironmentAllocatesPreviewPort(t *testing.T) {
	env := makeRunEnvironment(project{Slug: "demo"}, issue{ID: "ISS-0001"}, ".agentboard/workspaces/iss")
	if env.PreviewHost != "127.0.0.1" || env.PreviewPort <= 0 {
		t.Fatalf("unexpected preview env: %+v", env)
	}
	if !strings.Contains(env.PreviewURL, ":"+envPort(env)) {
		t.Fatalf("preview URL missing port: %+v", env)
	}
}

func TestNormalizeListenURLForEphemeralBind(t *testing.T) {
	got := normalizeListenURL("0.0.0.0:43210")
	if got != "127.0.0.1:43210" {
		t.Fatalf("unexpected normalized URL %q", got)
	}
}

func TestPreviewServerRendersHTMLArtifact(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	p := project{ID: "prj_test", Name: "Demo", Slug: "demo", Status: "active"}
	if _, err := a.db.Exec(`INSERT INTO projects (id, name, slug, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, p.ID, p.Name, p.Slug, p.Status, now, now); err != nil {
		t.Fatal(err)
	}
	if err := ensureProjectDirs(a.root, p.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := a.writeArtifact(p, "phase", "phase-001", "ux_mockup", "option-a", filepath.Join("phases", "phase-001", "design"), ".html", "<!doctype html><h1>Option A</h1>", "draft", "test", "prototype"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	newPreviewServer(a, p.Slug, "").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "option-a") {
		t.Fatalf("unexpected index response status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestExportGitHubIssueNotes(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	p := project{ID: "prj_test", Name: "Demo", Slug: "demo", Status: "active"}
	if _, err := a.db.Exec(`INSERT INTO projects (id, name, slug, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, p.ID, p.Name, p.Slug, p.Status, now, now); err != nil {
		t.Fatal(err)
	}
	if err := ensureProjectDirs(a.root, p.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO issues (id, project_id, title, body, status, priority, mode, agent, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"ISS-0001", p.ID, "Build GitHub export", "## Acceptance Criteria\n\n- exports markdown", "ready", 1, "standard", "codex", now, now); err != nil {
		t.Fatal(err)
	}
	rows, err := a.exportGitHubIssueNotes(p.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !strings.Contains(rows[0].Path, filepath.Join(".agentboard", "projects", "demo", "github", "issues")) {
		t.Fatalf("unexpected export rows: %+v", rows)
	}
	content, err := os.ReadFile(filepath.Join(dir, rows[0].Path))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"title: \"ISS-0001: Build GitHub export\"", "status:ready", "Acceptance Criteria"} {
		if !strings.Contains(string(content), want) {
			t.Fatalf("export missing %q in:\n%s", want, string(content))
		}
	}
}

func envPort(env runEnvironment) string {
	return strings.TrimPrefix(env.PreviewURL, "http://"+env.PreviewHost+":")
}

func sqlNullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}

func TestRenderHomeTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, "AgentBoard", homeTemplate, map[string]any{"Projects": []map[string]string{{"Slug": "demo", "Name": "Demo", "Status": "active", "UpdatedAt": "now"}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Shape product work", "Demo", "workflow"} {
		if !strings.Contains(body, want) {
			t.Fatalf("rendered page missing %q", want)
		}
	}
}

func TestRenderProjectTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, "Demo", projectTemplate, map[string]any{
		"Project":    project{Name: "Demo", Slug: "demo", Status: "active"},
		"Counts":     map[string]int{"backlog": 1, "ready": 0, "running": 0, "review": 0, "done": 0, "failed": 0, "blocked": 0},
		"Issues":     []issue{{ID: "ISS-0001", Title: "Build", Status: "backlog", Priority: 1, Mode: "standard", Agent: "codex"}},
		"Runs":       []runRow{{IssueID: "ISS-0001", Attempt: 1, Status: "success", Agent: "noop"}},
		"Changes":    []map[string]string{{"ID": "CR-0001", "Status": "open", "Summary": "Change", "Affects": "ISS-0001"}},
		"Artifacts":  []artifactRow{{ID: "art_1", ScopeType: "project", ScopeID: "demo", Kind: "product_brief", Name: "brief", Status: "draft", VersionNumber: 1}},
		"GitHubPath": filepath.Join(".agentboard", "projects", "demo", "github", "issues"),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{"Project Dashboard", "Issue Board", "Recent Runs", "GitHub Notes", "Artifacts"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("project page missing %q", want)
		}
	}
}

func TestRenderIssueTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, "ISS-0001", issueTemplate, map[string]any{
		"Project":     project{Name: "Demo", Slug: "demo"},
		"Issue":       issue{ID: "ISS-0001", Title: "Build", Status: "ready", Priority: 1, Mode: "standard", Agent: "codex", Body: "## Acceptance Criteria\n\n- works"},
		"Runs":        []runRow{{IssueID: "ISS-0001", Attempt: 1, Status: "success", Agent: "noop"}},
		"ContextPath": "ctx.md",
		"Context":     "context",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{"Specification", "Context Pack", "Run History"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("issue page missing %q", want)
		}
	}
}
