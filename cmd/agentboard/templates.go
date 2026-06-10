package main

const layoutTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  {{if .AutoRefresh}}<meta http-equiv="refresh" content="3">{{end}}
  <title>{{.Title}} - AgentBoard</title>
  <style>
    :root { color-scheme: dark; --bg: #080b12; --shell: #0d1320; --panel: #111827; --panel2: #0f172a; --line: #243044; --text: #edf2f7; --muted: #95a3b8; --soft: #172033; --blue: #3b82f6; --green: #22c55e; --red: #ef4444; --yellow: #f59e0b; --purple: #8b5cf6; }
    * { box-sizing: border-box; }
    body { margin: 0; font-family: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: radial-gradient(circle at top left, #172554 0, transparent 34%), var(--bg); color: var(--text); }
    a { color: inherit; text-decoration: none; }
    .app { min-height: 100vh; display: grid; grid-template-rows: auto 1fr; }
    header { height: 72px; display: flex; align-items: center; justify-content: space-between; padding: 0 28px; border-bottom: 1px solid var(--line); background: rgba(13, 19, 32, .86); backdrop-filter: blur(16px); position: sticky; top: 0; z-index: 10; }
    .brand { display: flex; align-items: center; gap: 12px; font-weight: 750; letter-spacing: -.02em; }
    .mark { width: 36px; height: 36px; border-radius: 12px; display: grid; place-items: center; background: linear-gradient(135deg, var(--blue), var(--purple)); box-shadow: 0 12px 28px rgba(59, 130, 246, .28); }
    .topnav { display: flex; gap: 8px; align-items: center; color: var(--muted); font-size: 14px; }
    .topnav a { padding: 8px 10px; border-radius: 10px; }
    .topnav a:hover { background: var(--soft); color: var(--text); }
    main { width: min(1500px, calc(100vw - 40px)); margin: 0 auto; padding: 28px 0 48px; }
    h1, h2, h3 { margin: 0; letter-spacing: -.03em; }
    h1 { font-size: clamp(32px, 4vw, 56px); line-height: .98; }
    h2 { font-size: 20px; margin-bottom: 14px; }
    h3 { font-size: 15px; }
    p { line-height: 1.6; }
    .muted { color: var(--muted); }
    .eyebrow { color: #93c5fd; text-transform: uppercase; letter-spacing: .14em; font-size: 12px; font-weight: 700; }
    .hero { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 24px; align-items: end; margin-bottom: 24px; }
    .hero-copy { max-width: 820px; }
    .actions { display: flex; flex-wrap: wrap; gap: 8px; }
    .grid { display: grid; gap: 16px; }
    .two { grid-template-columns: minmax(0, 1.1fr) minmax(320px, .9fr); }
    .three { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .seven { grid-template-columns: repeat(7, minmax(0, 1fr)); }
    .panel, .card, .item, pre { background: rgba(17, 24, 39, .86); border: 1px solid var(--line); border-radius: 18px; box-shadow: 0 18px 60px rgba(0, 0, 0, .20); }
    .panel { padding: 18px; }
    .card { padding: 18px; }
    .item { padding: 14px; }
    .section { margin-top: 22px; }
    .stat { min-height: 104px; }
    .stat .num { font-size: 34px; font-weight: 800; margin-top: 8px; }
    .pill { display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; border-radius: 999px; background: #1f2937; color: var(--text); font-size: 12px; font-weight: 700; text-transform: lowercase; }
    .pill:before { content: ""; width: 7px; height: 7px; border-radius: 50%; background: currentColor; opacity: .85; }
    .backlog { color: #cbd5e1; } .ready { color: #93c5fd; } .running { color: #fbbf24; } .review { color: #c4b5fd; } .done { color: #86efac; } .failed, .blocked { color: #fca5a5; }
    .workflow { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
    .step { padding: 14px; border-radius: 16px; border: 1px solid var(--line); background: linear-gradient(180deg, rgba(30, 41, 59, .72), rgba(15, 23, 42, .72)); }
    .step strong { display: block; margin-bottom: 4px; }
    .list { display: grid; gap: 10px; }
    .row { display: grid; grid-template-columns: auto 1fr auto; gap: 12px; align-items: center; padding: 12px; border: 1px solid var(--line); border-radius: 14px; background: rgba(15, 23, 42, .72); }
    .row-main { min-width: 0; }
    .row-main a { font-weight: 750; }
    .row-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
    pre { padding: 16px; white-space: pre-wrap; line-height: 1.55; overflow: auto; color: #dbeafe; }
    iframe { width: 100%; height: 720px; border: 1px solid var(--line); border-radius: 18px; background: white; }
    form.inline { display: inline; }
    button, .button { background: linear-gradient(135deg, #2563eb, #4f46e5); color: white; border: 0; border-radius: 11px; padding: 8px 12px; cursor: pointer; font-weight: 750; font-size: 13px; display: inline-flex; align-items: center; gap: 6px; }
    button.secondary, .button.secondary { background: #263244; color: #dbeafe; }
    button.danger { background: var(--red); }
    input, textarea, select { width: 100%; background: #0b1120; color: var(--text); border: 1px solid var(--line); border-radius: 12px; padding: 10px 12px; }
    label { display: grid; gap: 6px; color: var(--muted); font-size: 13px; }
    .empty { padding: 22px; border: 1px dashed var(--line); border-radius: 16px; color: var(--muted); background: rgba(15, 23, 42, .48); }
    .artifact-preview h1, .artifact-preview h2, .artifact-preview h3 { margin: 14px 0 8px; }
    .artifact-preview ul { padding-left: 20px; }
    @media (max-width: 1000px) { header { height: auto; min-height: 72px; padding: 14px 16px; gap: 12px; } .topnav span { display: none; } main { width: min(100% - 28px, 1500px); } .hero, .two, .three, .seven, .workflow { grid-template-columns: 1fr; } .row { grid-template-columns: 1fr; } .row-actions { justify-content: flex-start; } }
  </style>
</head>
<body>
  <div class="app">
    <header>
      <a class="brand" href="/"><span class="mark">A</span><span>AgentBoard</span></a>
      <nav class="topnav"><a href="/">Projects</a><span>Local-first AI product orchestration</span></nav>
    </header>
    <main>{{template "content" .}}</main>
  </div>
</body>
</html>`

const homeTemplate = `{{define "content"}}
<section class="hero">
  <div class="hero-copy">
    <div class="eyebrow">Workspace</div>
    <h1>Shape product work before agents touch code.</h1>
    <p class="muted">Import rough material, clarify scope, approve design, plan issues, run agents, and review results from one local dashboard.</p>
  </div>
  <div class="panel">
    <div class="eyebrow">CLI starter</div>
    <pre>agentboard project create "New Product"
agentboard source add ./prd.md --project new-product</pre>
  </div>
</section>

<section class="workflow">
  <div class="step"><strong>1. Documents</strong><span class="muted">PRDs, notes, HTML, DOCX, PDFs, screenshots.</span></div>
  <div class="step"><strong>2. Scope</strong><span class="muted">Briefs, assumptions, questions, accepted scope.</span></div>
  <div class="step"><strong>3. Plan</strong><span class="muted">Design, phases, sprints, and issue backlog.</span></div>
  <div class="step"><strong>4. Execute</strong><span class="muted">Focused context, agent runs, QA, approvals.</span></div>
</section>

<section class="section">
  <h2>Projects</h2>
  {{if .Projects}}
  <div class="list">
    {{range .Projects}}
    <div class="row">
      <span class="pill {{.Status}}">{{.Status}}</span>
      <div class="row-main"><a href="/projects/{{.Slug}}">{{.Name}}</a><div class="muted">{{.Slug}} · updated {{.UpdatedAt}}</div></div>
      <a class="button secondary" href="/projects/{{.Slug}}">Open</a>
    </div>
    {{end}}
  </div>
  {{else}}
  <div class="empty">No projects yet. Create one from the CLI, then refresh this page.</div>
  {{end}}
</section>
{{end}}`

const projectTemplate = `{{define "content"}}
<section class="hero">
  <div class="hero-copy">
    <div class="eyebrow">Project Dashboard</div>
    <h1>{{.Project.Name}}</h1>
    <p class="muted">{{.Project.Slug}} · {{.Project.Status}} · local artifacts and state are stored under .agentboard</p>
  </div>
  <div class="actions">
    <form class="inline" method="post" action="/projects/{{.Project.Slug}}/action"><input type="hidden" name="action" value="analyze"><button>Analyze</button></form>
    <form class="inline" method="post" action="/projects/{{.Project.Slug}}/action"><input type="hidden" name="action" value="clarify"><button>Clarify</button></form>
    <form class="inline" method="post" action="/projects/{{.Project.Slug}}/action"><input type="hidden" name="action" value="design"><button>Design</button></form>
    <form class="inline" method="post" action="/projects/{{.Project.Slug}}/action"><input type="hidden" name="action" value="plan"><button>Plan</button></form>
    <form class="inline" method="post" action="/github/{{.Project.Slug}}/action"><input type="hidden" name="action" value="export"><button class="secondary">GitHub Notes</button></form>
  </div>
</section>

<section class="grid seven">
  <div class="card stat"><span class="pill backlog">backlog</span><div class="num">{{index .Counts "backlog"}}</div></div>
  <div class="card stat"><span class="pill ready">ready</span><div class="num">{{index .Counts "ready"}}</div></div>
  <div class="card stat"><span class="pill running">running</span><div class="num">{{index .Counts "running"}}</div></div>
  <div class="card stat"><span class="pill review">review</span><div class="num">{{index .Counts "review"}}</div></div>
  <div class="card stat"><span class="pill done">done</span><div class="num">{{index .Counts "done"}}</div></div>
  <div class="card stat"><span class="pill failed">failed</span><div class="num">{{index .Counts "failed"}}</div></div>
  <div class="card stat"><span class="pill blocked">blocked</span><div class="num">{{index .Counts "blocked"}}</div></div>
</section>

<section class="section workflow">
  <div class="step"><strong>Documents</strong><span class="muted">Import and extract source material.</span></div>
  <div class="step"><strong>Assumptions</strong><span class="muted">Analyze, question, and accept scope.</span></div>
  <div class="step"><strong>Design</strong><span class="muted">Mockup and checklist before build.</span></div>
  <div class="step"><strong>Development</strong><span class="muted">Run focused issues through agents.</span></div>
</section>

<section class="section grid two">
  <div class="panel">
    <h2>Issue Board</h2>
    {{if .Issues}}
    <div class="list">
      {{range .Issues}}
      <div class="row">
        <span class="pill {{.Status}}">{{.Status}}</span>
        <div class="row-main"><a href="/issues/{{.ID}}">{{.ID}} · {{.Title}}</a><div class="muted">P{{.Priority}} · {{.Mode}} · {{.Agent}}</div></div>
        <div class="row-actions">
          <form class="inline" method="post" action="/issues/{{.ID}}/action"><input type="hidden" name="action" value="ready"><button class="secondary">Ready</button></form>
          <form class="inline" method="post" action="/issues/{{.ID}}/action"><input type="hidden" name="action" value="run"><button>Run</button></form>
          <form class="inline" method="post" action="/issues/{{.ID}}/action"><input type="hidden" name="action" value="qa"><button class="secondary">QA</button></form>
          <form class="inline" method="post" action="/issues/{{.ID}}/action"><input type="hidden" name="action" value="cancel"><button class="danger">Cancel</button></form>
        </div>
      </div>
      {{end}}
    </div>
    {{else}}<div class="empty">No issues yet. Generate a plan to create the first backlog.</div>{{end}}
  </div>

  <div class="grid">
    <div class="panel">
      <h2>Recent Runs</h2>
      {{if .Runs}}<div class="list">{{range .Runs}}<div class="row"><span class="pill {{.Status}}">{{.Status}}</span><div class="row-main"><a href="/runs/{{.IssueID}}">{{.IssueID}} attempt {{.Attempt}}</a><div class="muted">{{.Agent}}</div></div></div>{{end}}</div>{{else}}<div class="empty">No runs yet.</div>{{end}}
    </div>
    <div class="panel">
      <h2>Change Requests</h2>
      {{if .Changes}}<div class="list">{{range .Changes}}<div class="row"><span class="pill {{.Status}}">{{.Status}}</span><div class="row-main"><strong>{{.ID}}</strong><div>{{.Summary}}</div><div class="muted">{{.Affects}}</div></div><form class="inline" method="post" action="/changes/{{.ID}}/action"><input type="hidden" name="action" value="regenerate"><button class="secondary">Regenerate</button></form></div>{{end}}</div>{{else}}<div class="empty">No change requests yet.</div>{{end}}
    </div>
    <div class="panel">
      <h2>GitHub Notes</h2>
      <p class="muted">Export the current issue board into GitHub-ready Markdown files.</p>
      <div class="row">
        <span class="pill ready">local</span>
        <div class="row-main"><strong>{{.GitHubPath}}</strong><div class="muted">Use these files to create or update GitHub issues.</div></div>
        <form class="inline" method="post" action="/github/{{.Project.Slug}}/action"><input type="hidden" name="action" value="export"><button class="secondary">Export</button></form>
      </div>
    </div>
  </div>
</section>

<section class="section panel">
  <h2>Artifacts</h2>
  {{if .Artifacts}}
  <div class="list">
    {{range .Artifacts}}
    <div class="row">
      <span class="pill {{.Status}}">{{.Status}}</span>
      <div class="row-main"><a href="/artifacts/{{.ID}}">{{.Kind}} / {{.Name}}</a><div class="muted">{{.ScopeType}}: {{.ScopeID}} · v{{printf "%03d" .VersionNumber}}</div></div>
      <div class="row-actions">
        <form class="inline" method="post" action="/artifacts/{{.ID}}/approval"><input type="hidden" name="status" value="approve"><input type="hidden" name="type" value="manual"><button class="secondary">Approve</button></form>
        <form class="inline" method="post" action="/artifacts/{{.ID}}/approval"><input type="hidden" name="status" value="reject"><input type="hidden" name="type" value="manual"><button class="danger">Reject</button></form>
      </div>
    </div>
    {{end}}
  </div>
  {{else}}<div class="empty">Artifacts will appear after import, analysis, design, planning, or runs.</div>{{end}}
</section>
{{end}}`

const artifactTemplate = `{{define "content"}}
<section class="hero">
  <div class="hero-copy">
    <div class="eyebrow">Artifact</div>
    <h1>{{.Artifact.Kind}} / {{.Artifact.Name}}</h1>
    <p class="muted">{{.Artifact.FilePath}} · v{{printf "%03d" .Artifact.VersionNumber}}</p>
  </div>
  <div class="actions">
    <span class="pill {{.Artifact.Status}}">{{.Artifact.Status}}</span>
    <a class="button secondary" href="/projects/{{.Artifact.ProjectSlug}}">Back to project</a>
  </div>
</section>
{{if .IsHTML}}
<iframe srcdoc="{{.Content}}"></iframe>
<h2>Source</h2>
{{else if .Rendered}}
<div class="panel artifact-preview">{{.Rendered}}</div>
<h2>Source</h2>
{{end}}
<pre>{{.Content}}</pre>
{{end}}`

const runTemplate = `{{define "content"}}
<section class="hero">
  <div class="hero-copy">
    <div class="eyebrow">Run Monitor</div>
    <h1>{{.IssueID}}</h1>
    <p class="muted">Attempt {{.Attempt}} · {{.Status}}{{if .AutoRefresh}} · auto-refreshing{{end}}</p>
  </div>
  <div class="actions"><span class="pill {{.Status}}">{{.Status}}</span><a class="button secondary" href="/issues/{{.IssueID}}">Issue details</a></div>
</section>
<section class="grid two">
  <div class="panel"><h2>Result</h2><pre>{{.Result}}</pre></div>
  <div class="panel"><h2>Events</h2><pre>{{.Events}}</pre></div>
</section>
<section class="section grid two">
  <div class="panel"><h2>Stdout</h2><pre>{{.Stdout}}</pre></div>
  <div class="panel"><h2>Stderr</h2><pre>{{.Stderr}}</pre></div>
</section>
{{end}}`

const issueTemplate = `{{define "content"}}
<section class="hero">
  <div class="hero-copy">
    <div class="eyebrow">Issue</div>
    <h1>{{.Issue.ID}}</h1>
    <p class="muted">{{.Issue.Title}}</p>
  </div>
  <div class="actions">
    <span class="pill {{.Issue.Status}}">{{.Issue.Status}}</span>
    <a class="button secondary" href="/projects/{{.Project.Slug}}">Back to project</a>
  </div>
</section>

<section class="grid two">
  <div class="panel">
    <h2>Specification</h2>
    <div class="muted">Priority P{{.Issue.Priority}} · {{.Issue.Mode}} · {{.Issue.Agent}}</div>
    <pre>{{.Issue.Body}}</pre>
    <div class="actions">
      <form class="inline" method="post" action="/issues/{{.Issue.ID}}/action"><input type="hidden" name="action" value="ready"><button class="secondary">Mark Ready</button></form>
      <form class="inline" method="post" action="/issues/{{.Issue.ID}}/action"><input type="hidden" name="action" value="run"><button>Run Agent</button></form>
      <form class="inline" method="post" action="/issues/{{.Issue.ID}}/action"><input type="hidden" name="action" value="qa"><button class="secondary">QA Review</button></form>
      <form class="inline" method="post" action="/issues/{{.Issue.ID}}/action"><input type="hidden" name="action" value="cancel"><button class="danger">Cancel Run</button></form>
    </div>
  </div>
  <div class="grid">
    <div class="panel">
      <h2>Context Pack</h2>
      {{if .ContextPath}}<p class="muted">{{.ContextPath}}</p><pre>{{.Context}}</pre>{{else}}<div class="empty">No context pack has been compiled yet. Run the issue to generate one.</div>{{end}}
    </div>
    <div class="panel">
      <h2>Run History</h2>
      {{if .Runs}}<div class="list">{{range .Runs}}<div class="row"><span class="pill {{.Status}}">{{.Status}}</span><div class="row-main"><a href="/runs/{{.IssueID}}">Attempt {{.Attempt}}</a><div class="muted">{{.Agent}}</div></div></div>{{end}}</div>{{else}}<div class="empty">No runs yet.</div>{{end}}
    </div>
  </div>
</section>
{{end}}`
