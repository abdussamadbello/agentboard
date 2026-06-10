# AgentBoard

AgentBoard is a local-first AI product development orchestrator MVP. It turns Markdown source material into structured product artifacts, planning artifacts, issue records, context packs, and traceable agent runs.

## Build

```bash
go build ./cmd/agentboard
```

## Example

```bash
./agentboard init
./agentboard project create "RFQ Platform"
./agentboard source add ./doc.md --project rfq-platform
./agentboard analyze rfq-platform
./agentboard clarify rfq-platform
./agentboard design rfq-platform
./agentboard plan rfq-platform
./agentboard issue list --project rfq-platform
./agentboard issue ready ISS-0001
./agentboard run --issue ISS-0001 --agent noop --timeout 30m --retries 1
./agentboard qa review ISS-0001
./agentboard logs ISS-0001
```

## Source Import

Supported source types:

- Markdown and text: imported directly.
- HTML: copied and converted to extracted Markdown text.
- DOCX: copied and converted from `word/document.xml`.
- PDF: copied; text extraction uses `pdftotext` when installed.
- Images/screenshots: copied for traceability without OCR.

Extracted text is written under `sources/extracted/` as an `extracted_prd` artifact so analysis can use it alongside Markdown sources.

## Dashboard

```bash
./agentboard serve --addr 127.0.0.1:8787
```

Open `http://127.0.0.1:8787` to view projects, issue counts, artifacts, runs, and change requests.

![AgentBoard project dashboard](screenshots/agentboard-project-desktop.png)

The dashboard also exposes browser actions for:

- Analyze, clarify, design, and plan.
- Marking issues ready.
- Running issues with the configured default runner.
- QA review.
- Artifact approve/reject actions.
- GitHub Notes export for issue-board handoff.

## GitHub Notes Export

AgentBoard can export the local issue board into GitHub-ready Markdown notes without requiring GitHub credentials or network access.

```bash
./agentboard github export --project rfq-platform
```

The export writes one Markdown file per issue under:

```text
.agentboard/projects/<project-slug>/github/issues/
```

Each note includes front matter with a title and labels, issue metadata, and the AgentBoard issue body. Use these files to create or update GitHub issues manually, or as input to a later sync script.

## Runner Config

AgentBoard writes `.agentboard/config.yaml` on `init`.

```bash
./agentboard config show
./agentboard config set-default codex
./agentboard config set-timeout 30m
./agentboard config set-retries 1
./agentboard config set-runner codex "codex exec"
./agentboard config set-runner claude "claude"
./agentboard config set-runner opencode "opencode run"
```

`run` resolves the configured runner unless `--agent-cmd` is provided directly.

Run controls:

```bash
./agentboard run --issue ISS-0001 --agent codex --timeout 30m --retries 1
./agentboard run cancel ISS-0001
./agentboard retry ISS-0001
```

The run page in the dashboard auto-refreshes while a run is active and shows events, stdout, stderr, and the result summary.

Multiple repositories or projects can run at the same time without sharing one dashboard port:

```bash
./agentboard serve --addr 127.0.0.1:0
```

When port `0` is used, AgentBoard asks the OS for a free port and prints the real URL.

Agent runs also receive a unique preview-port contract for temporary prototype servers:

```text
AGENTBOARD_PREVIEW_HOST=127.0.0.1
AGENTBOARD_PREVIEW_PORT=<free-port>
AGENTBOARD_PREVIEW_URL=http://127.0.0.1:<free-port>
```

The generated developer prompt tells the agent to bind HTML/app previews to that URL instead of hard-coding common ports like `3000`, `5173`, or `8787`.

During spec, design, and plan generation, stage agents receive the same preview variables. That lets a Codex/Claude/OpenCode stage agent spin up a temporary HTML prototype server while it is producing options for a product decision.

To review generated HTML prototype artifacts:

```bash
./agentboard preview --project rfq-platform
./agentboard preview --project rfq-platform --artifact <artifact-id>
./agentboard preview --project rfq-platform --addr 127.0.0.1:0
```

The preview server lists HTML artifacts such as generated UX mockups and serves each artifact as a standalone page.

## Board Orchestrator

AgentBoard can run the issue board as a local DAG. The orchestrator finds runnable issues, respects explicit or inferred dependencies, dispatches independent work in parallel, runs each configured agent, and optionally sends successful runs through QA.

```bash
./agentboard issue depend ISS-0002 ISS-0001
./agentboard orchestrate --project rfq-platform --concurrency 3
```

Dependency rules:

- Explicit dependencies come from `issue depend <child> <parent>`.
- Inferred dependencies come from issue text sections like `## Dependencies` or lines containing `depends on`, `blocked by`, or `after ISS-0001`.
- With QA enabled, a dependency is complete only when the parent issue is `done`.
- With `--qa=false`, a dependency is complete when the parent is `review` or `done`.

Useful options:

```bash
./agentboard orchestrate --project rfq-platform --concurrency 4 --poll 2s
./agentboard orchestrate --project rfq-platform --min-concurrency 1 --concurrency 6
./agentboard orchestrate --project rfq-platform --adaptive=false --concurrency 3
./agentboard orchestrate --project rfq-platform --agent codex --timeout 45m --retries 1
./agentboard orchestrate --project rfq-platform --once
./agentboard orchestrate --project rfq-platform --qa=false
```

Adaptive concurrency is enabled by default. `--concurrency` is the maximum worker window, `--min-concurrency` is the lower bound, and the harness adjusts between them during the run. Clean saturated waves increase concurrency by one; failed waves cut concurrency down before the next dispatch.

This is the local AgentBoard equivalent of a Symphony-style scheduler: the board becomes the work source, the orchestrator owns dispatch order and parallelism, and the agent runner still executes inside per-issue workspaces.

## AI Agent Generation

AgentBoard can run Codex, Claude, OpenCode, or custom CLI commands for every product stage. This is the recommended harness mode.

```bash
./agentboard config set-stage-provider cli
./agentboard config set-stage-agent product "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
./agentboard config set-stage-agent clarify "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
./agentboard config set-stage-agent design "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
./agentboard config set-stage-agent planner "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
./agentboard config set-stage-agent qa "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
./agentboard config set-stage-agent change "plugins/agentboard-harness/scripts/codex-stage-agent.sh"
```

Each stage command receives:

```text
AGENTBOARD_STAGE=<stage>
AGENTBOARD_STAGE_PROMPT=<path-to-generated-prompt.md>
```

The stage command should write the generated artifact content to stdout.
The plugin also includes `claude-stage-agent.sh` and `opencode-stage-agent.sh` if you want those CLIs to generate stage artifacts instead of Codex.

## Codex Harness Plugin

This repo includes a local Codex plugin at `plugins/agentboard-harness`.
The repo-level marketplace file is `.agents/plugins/marketplace.json`, which points Codex at that plugin through `./plugins/agentboard-harness`.
It exposes an `agentboard-harness` skill that maps slash-style requests to real CLI commands:

```text
/agentboard:init
/agentboard:create "RFQ Platform"
/agentboard:source ./doc.md --project rfq-platform
/agentboard:analyze rfq-platform
/agentboard:clarify rfq-platform
/agentboard:design rfq-platform
/agentboard:plan rfq-platform
/agentboard:run ISS-0001
/agentboard:qa ISS-0001
/agentboard:change rfq-platform "Update the dashboard"
/agentboard:regenerate CR-0001
```

Those are skill-level command conventions, not a separate server API. The Codex harness reads the skill, calls the local `agentboard` CLI, and keeps the workflow state in `.agentboard/`.

The plugin scripts are:

- `scripts/agentboard.sh`: resolves `AGENTBOARD_BIN`, `./agentboard`, or `go run ./cmd/agentboard`.
- `scripts/codex-stage-agent.sh`: feeds `AGENTBOARD_STAGE_PROMPT` into `codex exec` and prints the result to stdout.
- `scripts/claude-stage-agent.sh`: feeds the stage prompt into `claude`.
- `scripts/opencode-stage-agent.sh`: feeds the stage prompt into `opencode run`.

AgentBoard can also use OpenAI for the Product Analyst, Clarification, Designer, Planner, Change Request, and QA agents.

```bash
export OPENAI_API_KEY=...
./agentboard config set-ai openai gpt-5.4-mini
./agentboard analyze rfq-platform
./agentboard clarify rfq-platform
./agentboard design rfq-platform
./agentboard plan rfq-platform
./agentboard qa review ISS-0001
```

Provider modes:

- `cli`: use configured CLI stage agents, with local/API fallback depending on config.
- `template`: always use local deterministic templates.
- `api`: use the OpenAI API generation path.

OpenAI API modes:

- `auto`: use OpenAI when `OPENAI_API_KEY` exists, otherwise use local templates.
- `template`: always use local deterministic templates.
- `openai`: require `OPENAI_API_KEY` and fail if it is missing.

The OpenAI integration uses the Responses API. Generated design and planning outputs request JSON where the app needs to split one model response into multiple artifacts.

## Artifact And Approval Commands

```bash
./agentboard artifact list --project rfq-platform
./agentboard artifact show <artifact-id-or-version-id>
./agentboard approval list --project rfq-platform
./agentboard approval approve <artifact-id-or-version-id> --type design_acceptance
./agentboard approval reject <artifact-id-or-version-id> --type plan_acceptance
```

## Change Requests

```bash
./agentboard change create --project rfq-platform --summary "Make dashboard simpler" --affects ISS-0003,ISS-0004
./agentboard change list --project rfq-platform
./agentboard change regenerate CR-0001
./agentboard change close CR-0001
```

Change requests are stored in SQLite, written as artifacts under `chats/`, and mark affected issues/artifacts for follow-up.
Regeneration creates new artifact versions for affected artifacts/issues and links old-to-new versions through `artifact_edges` with a `regenerated_by:<CR-ID>` relation.

All state is stored under `.agentboard/`:

- `.agentboard/agent.db` for SQLite workflow state.
- `.agentboard/projects/<slug>/` for human-readable artifacts.
- `.agentboard/workspaces/` for issue workspaces or git worktrees when available.

Use `--agent-cmd` to execute a real coding agent command. The command receives the generated prompt path through `AGENTBOARD_PROMPT` and runs from the issue workspace.

## Implemented Scope

- Local-first Go CLI and SQLite schema.
- Markdown PRD import.
- Product analysis, assumptions, questions, risks, roles, journeys.
- Accepted scope and approval records.
- Static HTML design generation.
- Phase, sprint, and issue planning.
- Context pack compiler.
- Agent subprocess runner with prompt, stdout, stderr, events, and result files.
- QA review command that writes `qa_result` artifacts and moves approved work to `done`.
- Local web dashboard and artifact/run viewers.
- Change request records with affected target tracking.

Deferred areas remain real LLM extraction/generation, PDF/DOCX extraction, hosted multi-user SaaS, external tracker sync, and production deployment automation.
