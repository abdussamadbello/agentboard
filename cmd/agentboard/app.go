package main

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const appDir = ".agentboard"

func openApp(root string) (*app, error) {
	if err := os.MkdirAll(filepath.Join(root, appDir), 0o755); err != nil {
		return nil, err
	}
	dbPath, err := filepath.Abs(filepath.Join(root, appDir, "agent.db"))
	if err != nil {
		return nil, err
	}
	dsnURL := url.URL{Scheme: "file", Path: dbPath}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "journal_mode(WAL)")
	dsnURL.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", dsnURL.String())
	if err != nil {
		return nil, err
	}
	a := &app{root: root, db: db}
	if err := a.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}

func (a *app) migrate() error {
	stmts := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS artifacts (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			scope_type TEXT NOT NULL,
			scope_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			current_version_id TEXT,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(project_id, scope_type, scope_id, kind, name)
		)`,
		`CREATE TABLE IF NOT EXISTS artifact_versions (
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
			created_at TEXT NOT NULL,
			UNIQUE(artifact_id, version_number)
		)`,
		`CREATE TABLE IF NOT EXISTS artifact_edges (
			id TEXT PRIMARY KEY,
			from_artifact_version_id TEXT NOT NULL,
			to_artifact_version_id TEXT NOT NULL,
			relation TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS phases (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT,
			order_index INTEGER NOT NULL,
			status TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sprints (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			phase_id TEXT NOT NULL,
			name TEXT NOT NULL,
			goal TEXT,
			order_index INTEGER NOT NULL,
			status TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS issues (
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
		)`,
		`CREATE TABLE IF NOT EXISTS runs (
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
			result_path TEXT,
			UNIQUE(issue_id, attempt)
		)`,
		`CREATE TABLE IF NOT EXISTS issue_dependencies (
			issue_id TEXT NOT NULL,
			depends_on_issue_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(issue_id, depends_on_issue_id)
		)`,
		`CREATE TABLE IF NOT EXISTS approvals (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			artifact_version_id TEXT NOT NULL,
			approval_type TEXT NOT NULL,
			status TEXT NOT NULL,
			approved_at TEXT,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS context_packs (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			scope_type TEXT NOT NULL,
			scope_id TEXT NOT NULL,
			purpose TEXT NOT NULL,
			file_path TEXT NOT NULL,
			token_estimate INTEGER,
			content_hash TEXT,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS change_requests (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			source TEXT,
			summary TEXT NOT NULL,
			affects TEXT,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS stale_marks (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			change_request_id TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
			reason TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS qa_reviews (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL,
			status TEXT NOT NULL,
			findings TEXT,
			result_path TEXT,
			created_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := a.db.Exec(stmt); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`, 1, now); err != nil {
		return err
	}
	return nil
}
