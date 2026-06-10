Yes. Below is a solid **PRD for your Go-based AI Product Development Orchestrator**.

# PRD: Local-First AI Product Development Orchestrator

## 1. Product Name

Working name: **AgentBoard**

Alternative names:

```text
Kargo AgentOps
BuildHarness
DevOrchestrator
SpecFlow
```

## 2. One-line Summary

AgentBoard is a **local-first AI product development harness** that converts rough PRDs, documents, PDFs, HTML/React mockups, and chat notes into structured assumptions, designs, phases, sprints, issues, and executable coding-agent tasks.

## 3. Problem

Most AI coding agents are too direct. They jump from a vague product idea or rough PRD straight into code.

This creates problems:

```text
- weak assumptions
- missing edge cases
- unclear acceptance criteria
- poor issue breakdown
- too much token usage
- agents reading too much irrelevant context
- no clear design acceptance before development
- no durable artifact history
- no structured handoff from product thinking to engineering work
```

Existing tools like coding agents, Cursor, Codex, Claude Code, and OpenCode are good at implementation, but they do not provide a full **product shaping → design → planning → development** workflow.

## 4. Goal

Build a local-first orchestration tool that helps a user move from rough product material to structured development work.

The system should support this workflow:

```text
PRD / PDF / Markdown / mockup / rough notes
   ↓
Product analysis
   ↓
Assumptions and clarification questions
   ↓
User-approved scope
   ↓
Designer agent generates HTML/React mockup
   ↓
User accepts or revises design
   ↓
Planner agent creates phases, sprints, and issues
   ↓
Developer agents execute issues
   ↓
QA/review agent checks output
   ↓
Human approves final result
```

## 5. Target Users

### Primary User

A founder, product owner, technical lead, or consultant who has rough project ideas and wants to convert them into executable software work.

Example users:

```text
- solo founder
- software consultant
- agency owner
- CTO
- product manager
- AI-assisted developer
```

### Secondary Users

```text
- designers
- developers
- QA reviewers
- product analysts
```

## 6. Key Use Cases

### Use Case 1: Convert PRD into structured project

User uploads or writes a rough PRD.

System outputs:

```text
- product brief
- assumptions
- clarification questions
- user roles
- user journeys
- feature list
- non-goals
- risks
```

### Use Case 2: Convert rough idea into phases and sprints

User provides a product idea or markdown document.

System outputs:

```text
- phase roadmap
- sprint plan
- issue backlog
- acceptance criteria
- dependencies
```

### Use Case 3: Generate design before development

User gives PRD and maybe a rough HTML/React mockup.

Designer agent produces:

```text
- static HTML mockup
- React/Tailwind mockup
- design notes
- acceptance checklist
```

User reviews the design before development starts.

### Use Case 4: Run coding agents on approved issues

Once issues are approved, the orchestrator creates isolated workspaces and runs Codex, Claude, OpenCode, or another agent.

Each issue gets:

```text
- focused context pack
- acceptance criteria
- relevant design
- test instructions
- development prompt
```

### Use Case 5: Keep token cost under control

Instead of sending all project documents to every agent, the system compiles small task-specific context packs.

Example:

```text
Developer for ISS-014 only receives:
- project summary
- relevant phase summary
- sprint goal
- issue spec
- accepted design summary
- acceptance criteria
```

## 7. Product Principles

```text
1. Local-first by default.
2. SQLite for state, files for human-readable artifacts.
3. Agents should make good assumptions before asking questions.
4. Ask only blocking or high-risk clarification questions.
5. Design should be accepted before development when UI is involved.
6. Development agents should work from focused issues, not full PRDs.
7. Artifacts should be versioned, scoped, and traceable.
8. Expensive analysis should be cached.
9. Human approval gates should exist before major transitions.
10. External trackers like Linear/GitHub/Jira should be optional later.
```

## 8. MVP Scope

The MVP should support:

```text
- Create project
- Import Markdown PRD
- Import PDF/doc later, but Markdown first is enough for MVP
- Generate product brief
- Generate assumptions
- Generate clarification questions
- User accepts/edits assumptions
- Generate simple HTML mockup
- User accepts/rejects design
- Generate phases, sprints, and issues
- Store state in SQLite
- Store artifacts in project folders
- Run one coding agent on one issue
- Create git worktree for issue
- Save prompt, logs, result, and events
- Move issue to review or failed
```

## 9. Non-goals for MVP

Do not include these in the first version:

```text
- Linear integration
- Jira integration
- GitHub Issues sync
- multi-user SaaS
- cloud-hosted orchestration
- advanced permissions
- billing
- complex team management
- full Figma integration
- fully automated production deployment
```

## 10. Core Workflow

### Step 1: Project Creation

User creates a project.

```bash
agentboard project create "RFQ Platform"
```

System creates:

```text
.agentboard/
  agent.db
  projects/
    rfq-platform/
      sources/
      product/
      phases/
      chats/
      runs/
      context/
```

### Step 2: Add Source Material

User adds:

```text
- prd.md
- notes.md
- mockup.html
- screenshots
- later: pdf/docx
```

Example:

```bash
agentboard source add ./prd.md --project rfq-platform
```

### Step 3: Product Analysis

Product Analyst Agent generates:

```text
product/brief/v001.md
product/assumptions/v001.md
product/questions/v001.md
product/risks/v001.md
product/user-roles/v001.md
product/user-journeys/v001.md
```

### Step 4: Clarification

System separates questions into:

```text
safe assumptions
important assumptions
blocking questions
edge cases
```

Example:

```markdown
## Safe Assumption

The MVP will use email/password authentication.

## Important Assumption

Admin users can manage all RFQs.

## Blocking Question

Should customers have portal login, or should they only receive email updates?
```

User can accept defaults or answer questions.

### Step 5: Accepted Scope

After clarification, system generates:

```text
product/accepted-scope/v001.md
```

This becomes the product truth.

### Step 6: Design Generation

Designer Agent generates:

```text
phases/phase-001-foundation/design/v001/index.html
phases/phase-001-foundation/design/v001/design-notes.md
phases/phase-001-foundation/design/v001/acceptance-checklist.md
```

User accepts or requests revision.

### Step 7: Planning

Planner Agent generates:

```text
phases.yaml
sprints.yaml
issues.yaml
```

Or file-based structure:

```text
phases/
  phase-001-foundation/
    phase.md
    sprints/
      sprint-001/
        sprint.md
        issues/
          ISS-0001/
            issue.md
          ISS-0002/
            issue.md
```

### Step 8: Development Execution

For each approved issue:

```text
Go orchestrator
   ↓
creates git worktree
   ↓
compiles focused context pack
   ↓
starts Codex/Claude/OpenCode
   ↓
monitors run
   ↓
saves logs and result
   ↓
moves issue to review/failed
```

## 11. Artifact Model

Artifacts must not be flat.

The system should support scoped and versioned artifacts.

### Artifact scopes

```text
project
phase
sprint
issue
run
chat
```

### Artifact kinds

```text
source_prd
extracted_prd
product_brief
assumptions
clarifications
accepted_scope
ux_mockup
design_notes
phase_plan
sprint_plan
issue_spec
implementation_plan
qa_result
run_prompt
run_result
```

### Folder structure

```text
.agentboard/
  projects/
    rfq-platform/
      sources/
        prd.md
        original-mockup.html

      product/
        brief/
          artifact.yaml
          v001.md
          v002.md

        assumptions/
          artifact.yaml
          v001.md

        accepted-scope/
          artifact.yaml
          v001.md

      phases/
        phase-001-foundation/
          phase.md

          design/
            dashboard/
              artifact.yaml
              v001.html
              v002.html
              acceptance.md

          sprints/
            sprint-001/
              sprint.md
              issues/
                ISS-0001/
                  issue.md
                  plan.md
                  result.md

      chats/
        chat-001/
          transcript.md
          decisions.md
          change-requests.md

      runs/
        ISS-0001/
          attempt-001/
            prompt.md
            stdout.log
            stderr.log
            events.jsonl
            result.md

      context/
        project-summary.md
        phase-001-context.md
        issue-ISS-0001-dev-context.md
```

## 12. SQLite Data Model

SQLite is the source of truth for state, relationships, runs, approvals, and UI.

Files are the human-readable artifacts.

### Main tables

```sql
CREATE TABLE projects (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
```

```sql
CREATE TABLE artifacts (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  scope_type TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  current_version_id TEXT,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
```

```sql
CREATE TABLE artifact_versions (
  id TEXT PRIMARY KEY,
  artifact_id TEXT NOT NULL,
  version_number INTEGER NOT NULL,
  file_path TEXT NOT NULL,
  content_hash TEXT,
  status TEXT NOT NULL,
  created_by TEXT NOT NULL,
  created_by_agent TEXT,
  parent_version_id TEXT,
  summary TEXT,
  created_at TEXT NOT NULL
);
```

```sql
CREATE TABLE artifact_edges (
  id TEXT PRIMARY KEY,
  from_artifact_version_id TEXT NOT NULL,
  to_artifact_version_id TEXT NOT NULL,
  relation TEXT NOT NULL,
  created_at TEXT NOT NULL
);
```

```sql
CREATE TABLE phases (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  name TEXT NOT NULL,
  description TEXT,
  order_index INTEGER NOT NULL,
  status TEXT NOT NULL
);
```

```sql
CREATE TABLE sprints (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  phase_id TEXT NOT NULL,
  name TEXT NOT NULL,
  goal TEXT,
  order_index INTEGER NOT NULL,
  status TEXT NOT NULL
);
```

```sql
CREATE TABLE issues (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  phase_id TEXT,
  sprint_id TEXT,
  title TEXT NOT NULL,
  body TEXT,
  status TEXT NOT NULL,
  priority INTEGER DEFAULT 3,
  mode TEXT DEFAULT 'standard',
  agent TEXT DEFAULT 'codex',
  branch_name TEXT,
  workspace_path TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
```

```sql
CREATE TABLE runs (
  id TEXT PRIMARY KEY,
  issue_id TEXT NOT NULL,
  attempt INTEGER NOT NULL,
  status TEXT NOT NULL,
  agent TEXT NOT NULL,
  pid INTEGER,
  started_at TEXT,
  ended_at TEXT,
  error TEXT,
  prompt_path TEXT,
  stdout_path TEXT,
  stderr_path TEXT,
  result_path TEXT
);
```

```sql
CREATE TABLE approvals (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  artifact_version_id TEXT NOT NULL,
  approval_type TEXT NOT NULL,
  status TEXT NOT NULL,
  approved_at TEXT,
  created_at TEXT NOT NULL
);
```

```sql
CREATE TABLE context_packs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  scope_type TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  purpose TEXT NOT NULL,
  file_path TEXT NOT NULL,
  token_estimate INTEGER,
  content_hash TEXT,
  created_at TEXT NOT NULL
);
```

## 13. Workflow Modes

The system should not force a heavy process for every task.

### Quick Mode

For small tasks.

```text
issue → short plan → implementation → test → result
```

### Standard Mode

For normal feature work.

```text
issue → acceptance criteria → plan → implementation → tests → review
```

### Spec Mode

For unclear tasks.

```text
rough requirement → assumptions → questions → spec → plan → issues
```

### Design Mode

For UI-heavy work.

```text
accepted scope → mockup → user acceptance → issues
```

### Iterative Mode

For large projects.

```text
requirements → roadmap → walking skeleton → iteration log → audited progress
```

## 14. Agent Types

### Product Analyst Agent

Responsibilities:

```text
- read source documents
- extract product brief
- identify users
- identify features
- identify non-goals
- identify risks
- generate assumptions
- generate clarification questions
```

### Clarification Agent

Responsibilities:

```text
- classify assumptions
- ask only useful questions
- separate blocking questions from edge cases
- produce accepted scope after user answers
```

### Designer Agent

Responsibilities:

```text
- generate HTML or React mockup
- generate design notes
- generate acceptance checklist
- revise mockup after feedback
```

### Planner Agent

Responsibilities:

```text
- convert accepted scope into phases
- break phases into sprints
- break sprints into issues
- add dependencies
- add acceptance criteria
```

### Developer Agent

Responsibilities:

```text
- work on one issue at a time
- read focused context pack
- create implementation plan
- edit code
- run tests
- write result summary
```

### QA/Reviewer Agent

Responsibilities:

```text
- check implementation against acceptance criteria
- inspect tests
- inspect diff
- flag missing requirements
- recommend approve/rework
```

## 15. Context Compiler

The Context Compiler is a core component.

Its job is to prevent excessive token usage.

Instead of feeding all artifacts into every agent, it prepares small context packs.

Example:

```text
issue-ISS-0004-dev-context.md
```

Contains:

```text
- project summary
- relevant accepted scope
- relevant phase summary
- sprint goal
- issue details
- acceptance criteria
- relevant design summary
- coding rules
```

### Token budgets

```text
quick mode:      2k–5k tokens
standard mode:   5k–12k tokens
design mode:     8k–20k tokens
planning mode:   15k–40k tokens
full analysis:   30k–100k tokens, but only when needed
```

## 16. Approval Gates

The system should support explicit gates.

```text
Clarification Gate
Design Acceptance Gate
Plan Acceptance Gate
Development Review Gate
```

### Clarification Gate

User approves assumptions and answers blocking questions.

### Design Acceptance Gate

User approves HTML/React mockup before UI development.

### Plan Acceptance Gate

User approves generated phases, sprints, and issues.

### Development Review Gate

User reviews completed issue before marking done.

## 17. Orchestrator Behavior

The Go orchestrator should:

```text
- load project config
- check ready issues
- claim one or more issues
- create git worktree
- compile context pack
- generate agent prompt
- run agent subprocess
- stream stdout/stderr
- detect failure or timeout
- write events
- update SQLite state
- move issue to review or failed
```

### Example state flow

```text
backlog
  ↓
ready
  ↓
running
  ├─ review
  ├─ failed
  ├─ blocked
  └─ retry
```

## 18. CLI Requirements

MVP CLI commands:

```bash
agentboard init
agentboard project create "RFQ Platform"
agentboard source add ./prd.md --project rfq-platform
agentboard analyze rfq-platform
agentboard clarify rfq-platform
agentboard design rfq-platform
agentboard plan rfq-platform
agentboard issue list
agentboard issue ready ISS-0001
agentboard run --issue ISS-0001
agentboard status
agentboard logs ISS-0001
agentboard retry ISS-0001
```

## 19. UI Requirements

The UI should show a project-first workflow, not just an issue board.

Main sections:

```text
Documents
Assumptions
Questions
Design
Plan
Issues
Runs
Review
```

### Project dashboard

Show:

```text
- project status
- current gate
- accepted scope status
- design approval status
- number of phases
- number of sprints
- number of issues
- running agents
- failed runs
```

### Issue board

Columns:

```text
Backlog | Ready | Running | Review | Done | Failed | Blocked
```

### Artifact viewer

Should support:

```text
- Markdown preview
- HTML mockup preview
- artifact version history
- approval status
- stale artifact warning
```

## 20. Change Request Handling

When the user changes something after approval, the system should not silently overwrite everything.

It should create a change request.

Example:

```text
User: Make the dashboard simpler.
```

System creates:

```text
CR-0007
source: chat-001
affects:
  - dashboard design v002
  - phase-001 plan v001
  - ISS-0003
  - ISS-0004
```

Then:

```text
- mark affected artifacts as stale
- propose regenerated versions
- ask user to approve regeneration
```

## 21. Success Metrics

MVP success means:

```text
- User can import a rough PRD
- System can generate useful product brief
- System can generate assumptions and questions
- User can approve accepted scope
- System can generate a useful mockup
- System can generate phases, sprints, and issues
- System can run one coding agent on one issue
- Logs and results are saved
- Issue moves to review after completion
```

Longer-term success:

```text
- reduced time from idea to backlog
- reduced token waste
- better issue quality
- fewer failed agent runs
- more useful design-before-code workflow
- better traceability from PRD to code
```

## 22. MVP Build Plan

### Phase 1: Core Local App

```text
- Go CLI
- SQLite setup
- project creation
- artifact folder structure
- Markdown source import
```

### Phase 2: Product Shaping

```text
- Product Analyst Agent
- assumptions generation
- questions generation
- accepted scope artifact
```

### Phase 3: Planning

```text
- phase generation
- sprint generation
- issue generation
- issue board in SQLite
```

### Phase 4: Agent Execution

```text
- git worktree creation
- context pack compiler
- Codex/Claude subprocess runner
- logs and run result
```

### Phase 5: UI

```text
- local web dashboard
- project workflow view
- artifact viewer
- issue board
- run logs
```

## 23. Technical Architecture

```text
Go CLI / Go Server
   │
   ├─ SQLite
   │   ├─ projects
   │   ├─ artifacts
   │   ├─ artifact_versions
   │   ├─ phases
   │   ├─ sprints
   │   ├─ issues
   │   ├─ runs
   │   └─ approvals
   │
   ├─ Artifact Store
   │   └─ local filesystem
   │
   ├─ Context Compiler
   │   └─ creates focused prompt packs
   │
   ├─ Agent Runner
   │   ├─ Codex
   │   ├─ Claude
   │   └─ OpenCode
   │
   ├─ Workspace Manager
   │   └─ git worktrees
   │
   └─ UI
       └─ local web app
```

## 24. Final MVP Definition

The first useful version should do this:

```text
1. User creates project.
2. User imports PRD markdown.
3. Agent generates product brief, assumptions, and questions.
4. User approves assumptions.
5. Agent generates phases, sprints, and issues.
6. User selects one issue.
7. System creates worktree.
8. System runs coding agent.
9. System saves logs and result.
10. Issue moves to review.
```

That is the smallest version that proves the product.
