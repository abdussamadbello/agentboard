package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (a *app) writeArtifact(p project, scopeType, scopeID, kind, name, relDir, ext, content, status, createdBy, summary string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	artifactID := ""
	err := a.db.QueryRow(`SELECT id FROM artifacts WHERE project_id = ? AND scope_type = ? AND scope_id = ? AND kind = ? AND name = ?`,
		p.ID, scopeType, scopeID, kind, name).Scan(&artifactID)
	if errors.Is(err, sql.ErrNoRows) {
		artifactID = newID("art")
		if _, err := a.db.Exec(`INSERT INTO artifacts (id, project_id, scope_type, scope_id, kind, name, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			artifactID, p.ID, scopeType, scopeID, kind, name, status, now, now); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	var versionNumber int
	if err := a.db.QueryRow(`SELECT COALESCE(MAX(version_number), 0) + 1 FROM artifact_versions WHERE artifact_id = ?`, artifactID).Scan(&versionNumber); err != nil {
		return "", err
	}
	fileName := fmt.Sprintf("%s-v%03d%s", slugify(name), versionNumber, ext)
	relPath := filepath.Join(appDir, "projects", p.Slug, relDir, fileName)
	absPath := filepath.Join(a.root, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	metaPath := filepath.Join(filepath.Dir(absPath), "artifact.yaml")
	meta := fmt.Sprintf("id: %s\nkind: %s\nname: %s\nscope_type: %s\nscope_id: %s\ncurrent_version: %s\nstatus: %s\nupdated_at: %s\n",
		artifactID, kind, name, scopeType, scopeID, fileName, status, now)
	if err := os.WriteFile(metaPath, []byte(meta), 0o644); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(content))
	versionID := newID("ver")
	if _, err := a.db.Exec(`INSERT INTO artifact_versions (id, artifact_id, version_number, file_path, content_hash, status, created_by, created_by_agent, summary, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		versionID, artifactID, versionNumber, relPath, hex.EncodeToString(sum[:]), status, createdBy, createdBy, summary, now); err != nil {
		return "", err
	}
	if _, err := a.db.Exec(`UPDATE artifacts SET current_version_id = ?, status = ?, updated_at = ? WHERE id = ?`,
		versionID, status, now, artifactID); err != nil {
		return "", err
	}
	return versionID, nil
}

func (a *app) latestArtifactContent(projectID, kind, name string) (string, error) {
	var path string
	err := a.db.QueryRow(`SELECT av.file_path
		FROM artifact_versions av
		JOIN artifacts a ON a.current_version_id = av.id
		WHERE a.project_id = ? AND a.kind = ? AND a.name = ?`, projectID, kind, name).Scan(&path)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(a.root, path))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (a *app) combinedSource(p project) (string, error) {
	sourceDir := a.projectPath(p.Slug, "sources")
	files, err := collectMarkdownFiles(sourceDir)
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return "", fmt.Errorf("no extracted or Markdown sources found for %s; run source add first", p.Slug)
	}
	var b strings.Builder
	for _, rel := range files {
		content, err := os.ReadFile(filepath.Join(sourceDir, rel))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n\n# Source: %s\n\n%s\n", rel, string(content))
	}
	return b.String(), nil
}

func collectMarkdownFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(d.Name())) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, rel)
		return nil
	})
	return files, err
}

func (a *app) ensurePhase(p project, id, name, desc string, order int) (string, error) {
	var existing string
	err := a.db.QueryRow(`SELECT id FROM phases WHERE id = ? AND project_id = ?`, id, p.ID).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	_, err = a.db.Exec(`INSERT INTO phases (id, project_id, name, description, order_index, status) VALUES (?, ?, ?, ?, ?, ?)`,
		id, p.ID, name, desc, order, "planned")
	return id, err
}

func (a *app) ensureSprint(p project, phaseID, id, name, goal string, order int) (string, error) {
	var existing string
	err := a.db.QueryRow(`SELECT id FROM sprints WHERE id = ? AND project_id = ?`, id, p.ID).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	_, err = a.db.Exec(`INSERT INTO sprints (id, project_id, phase_id, name, goal, order_index, status) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, p.ID, phaseID, name, goal, order, "planned")
	return id, err
}

func (a *app) issueCount(projectID string) (int, error) {
	var count int
	err := a.db.QueryRow(`SELECT COUNT(*) FROM issues WHERE project_id = ?`, projectID).Scan(&count)
	return count, err
}

func (a *app) listIssues(projectSlug string) error {
	query := `SELECT i.id, p.slug, i.status, i.priority, i.title FROM issues i JOIN projects p ON p.id = i.project_id`
	var rows *sql.Rows
	var err error
	if projectSlug != "" {
		query += ` WHERE p.slug = ?`
		rows, err = a.db.Query(query+` ORDER BY i.id`, projectSlug)
	} else {
		rows, err = a.db.Query(query + ` ORDER BY p.slug, i.id`)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug, status, title string
		var priority int
		if err := rows.Scan(&id, &slug, &status, &priority, &title); err != nil {
			return err
		}
		fmt.Printf("%-8s %-16s %-8s P%d %s\n", id, slug, status, priority, title)
	}
	return rows.Err()
}

func (a *app) listArtifacts(projectSlug string) ([]artifactRow, error) {
	query := `SELECT a.id, av.id, p.slug, a.scope_type, a.scope_id, a.kind, a.name, av.version_number, av.file_path, av.status, a.updated_at
		FROM artifacts a
		JOIN artifact_versions av ON av.id = a.current_version_id
		JOIN projects p ON p.id = a.project_id`
	var rows *sql.Rows
	var err error
	if projectSlug != "" {
		rows, err = a.db.Query(query+` WHERE p.slug = ? ORDER BY a.updated_at DESC, a.kind, a.name`, projectSlug)
	} else {
		rows, err = a.db.Query(query + ` ORDER BY p.slug, a.updated_at DESC, a.kind, a.name`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []artifactRow
	for rows.Next() {
		var r artifactRow
		if err := rows.Scan(&r.ID, &r.VersionID, &r.ProjectSlug, &r.ScopeType, &r.ScopeID, &r.Kind, &r.Name, &r.VersionNumber, &r.FilePath, &r.Status, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *app) listHTMLArtifacts(projectSlug string) ([]artifactRow, error) {
	query := `SELECT a.id, av.id, p.slug, a.scope_type, a.scope_id, a.kind, a.name, av.version_number, av.file_path, av.status, a.updated_at
		FROM artifacts a
		JOIN artifact_versions av ON av.id = a.current_version_id
		JOIN projects p ON p.id = a.project_id
		WHERE lower(av.file_path) LIKE '%.html'`
	var rows *sql.Rows
	var err error
	if projectSlug != "" {
		rows, err = a.db.Query(query+` AND p.slug = ? ORDER BY a.updated_at DESC, a.kind, a.name`, projectSlug)
	} else {
		rows, err = a.db.Query(query + ` ORDER BY p.slug, a.updated_at DESC, a.kind, a.name`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []artifactRow
	for rows.Next() {
		var r artifactRow
		if err := rows.Scan(&r.ID, &r.VersionID, &r.ProjectSlug, &r.ScopeType, &r.ScopeID, &r.Kind, &r.Name, &r.VersionNumber, &r.FilePath, &r.Status, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *app) artifactContent(id string) (artifactRow, string, error) {
	row, err := a.artifactRowByID(id)
	if err != nil {
		return artifactRow{}, "", err
	}
	content, err := os.ReadFile(filepath.Join(a.root, row.FilePath))
	if err != nil {
		return artifactRow{}, "", err
	}
	return row, string(content), nil
}

func (a *app) artifactRowByID(id string) (artifactRow, error) {
	var r artifactRow
	err := a.db.QueryRow(`SELECT a.id, av.id, p.slug, a.scope_type, a.scope_id, a.kind, a.name, av.version_number, av.file_path, av.status, a.updated_at
		FROM artifacts a
		JOIN artifact_versions av ON av.id = a.current_version_id
		JOIN projects p ON p.id = a.project_id
		WHERE a.id = ? OR av.id = ?
		ORDER BY av.version_number DESC
		LIMIT 1`, id, id).Scan(&r.ID, &r.VersionID, &r.ProjectSlug, &r.ScopeType, &r.ScopeID, &r.Kind, &r.Name, &r.VersionNumber, &r.FilePath, &r.Status, &r.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return r, fmt.Errorf("artifact or version %q not found", id)
		}
		return r, err
	}
	return r, nil
}

func (a *app) resolveArtifactVersion(id string) (versionID, projectID string, err error) {
	err = a.db.QueryRow(`SELECT av.id, ar.project_id
		FROM artifact_versions av
		JOIN artifacts ar ON ar.id = av.artifact_id
		WHERE av.id = ? OR ar.id = ?
		ORDER BY av.version_number DESC
		LIMIT 1`, id, id).Scan(&versionID, &projectID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", fmt.Errorf("artifact or version %q not found", id)
		}
		return "", "", err
	}
	return versionID, projectID, nil
}

func (a *app) listApprovals(projectSlug string) error {
	query := `SELECT ap.id, p.slug, ar.kind, ar.name, av.version_number, ap.approval_type, ap.status, COALESCE(ap.approved_at, ''), ap.created_at
		FROM approvals ap
		JOIN projects p ON p.id = ap.project_id
		JOIN artifact_versions av ON av.id = ap.artifact_version_id
		JOIN artifacts ar ON ar.id = av.artifact_id`
	var rows *sql.Rows
	var err error
	if projectSlug != "" {
		rows, err = a.db.Query(query+` WHERE p.slug = ? ORDER BY ap.created_at DESC`, projectSlug)
	} else {
		rows, err = a.db.Query(query + ` ORDER BY p.slug, ap.created_at DESC`)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug, kind, name, typ, status, approvedAt, createdAt string
		var version int
		if err := rows.Scan(&id, &slug, &kind, &name, &version, &typ, &status, &approvedAt, &createdAt); err != nil {
			return err
		}
		fmt.Printf("%-14s %-14s %-22s v%03d %-20s %-9s %s\n", id, slug, kind+"/"+name, version, typ, status, createdAt)
	}
	return rows.Err()
}

func (a *app) createChangeRequest(p project, source, summary, affects string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	id, err := a.nextChangeID()
	if err != nil {
		return "", err
	}
	if _, err := a.db.Exec(`INSERT INTO change_requests (id, project_id, source, summary, affects, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, p.ID, source, summary, affects, "open", now, now); err != nil {
		return "", err
	}
	for _, target := range splitCSV(affects) {
		targetType := "artifact"
		if strings.HasPrefix(strings.ToUpper(target), "ISS-") {
			targetType = "issue"
			_, _ = a.db.Exec(`UPDATE issues SET status = CASE WHEN status IN ('done', 'review') THEN 'blocked' ELSE status END, updated_at = ? WHERE id = ? AND project_id = ?`,
				now, target, p.ID)
		} else {
			_, _ = a.db.Exec(`UPDATE artifacts SET status = ?, updated_at = ? WHERE id = ? AND project_id = ?`, "stale", now, target, p.ID)
		}
		_, _ = a.db.Exec(`INSERT INTO stale_marks (id, project_id, change_request_id, target_type, target_id, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			newID("stale"), p.ID, id, targetType, target, summary, now)
	}
	dir := filepath.Join("chats", id)
	body := fmt.Sprintf(`# Change Request %s

Project: %s
Source: %s
Status: open

## Summary

%s

## Affects

%s
`, id, p.Name, source, summary, bulletList(splitCSV(affects)))
	_, err = a.writeArtifact(p, "chat", id, "change_request", id, dir, ".md", body, "open", "change-agent", "Created change request")
	return id, err
}

func (a *app) nextChangeID() (string, error) {
	var count int
	if err := a.db.QueryRow(`SELECT COUNT(*) + 1 FROM change_requests`).Scan(&count); err != nil {
		return "", err
	}
	return fmt.Sprintf("CR-%04d", count), nil
}

func (a *app) listChangeRequests(projectSlug string) error {
	query := `SELECT cr.id, p.slug, cr.status, cr.summary, COALESCE(cr.affects, ''), cr.created_at
		FROM change_requests cr
		JOIN projects p ON p.id = cr.project_id`
	var rows *sql.Rows
	var err error
	if projectSlug != "" {
		rows, err = a.db.Query(query+` WHERE p.slug = ? ORDER BY cr.created_at DESC`, projectSlug)
	} else {
		rows, err = a.db.Query(query + ` ORDER BY p.slug, cr.created_at DESC`)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, slug, status, summary, affects, createdAt string
		if err := rows.Scan(&id, &slug, &status, &summary, &affects, &createdAt); err != nil {
			return err
		}
		fmt.Printf("%-8s %-14s %-8s %-50s %s\n", id, slug, status, truncate(summary, 50), affects)
	}
	return rows.Err()
}

func (a *app) changeRequestByID(id string) (changeRequest, error) {
	var cr changeRequest
	err := a.db.QueryRow(`SELECT cr.id, cr.project_id, p.slug, COALESCE(cr.source, ''), cr.summary, COALESCE(cr.affects, ''), cr.status, cr.created_at, cr.updated_at
		FROM change_requests cr
		JOIN projects p ON p.id = cr.project_id
		WHERE cr.id = ?`, id).Scan(&cr.ID, &cr.ProjectID, &cr.ProjectSlug, &cr.Source, &cr.Summary, &cr.Affects, &cr.Status, &cr.CreatedAt, &cr.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return cr, fmt.Errorf("change request %q not found", id)
		}
		return cr, err
	}
	return cr, nil
}

func (a *app) currentArtifactVersion(artifactID string) (string, error) {
	var versionID string
	err := a.db.QueryRow(`SELECT current_version_id FROM artifacts WHERE id = ?`, artifactID).Scan(&versionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("artifact %q not found", artifactID)
		}
		return "", err
	}
	return versionID, nil
}

func (a *app) addArtifactEdge(fromVersionID, toVersionID, relation string) error {
	if fromVersionID == "" || toVersionID == "" {
		return nil
	}
	_, err := a.db.Exec(`INSERT INTO artifact_edges (id, from_artifact_version_id, to_artifact_version_id, relation, created_at) VALUES (?, ?, ?, ?, ?)`,
		newID("edge"), fromVersionID, toVersionID, relation, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (a *app) regenerateChangeRequest(id string) (int, error) {
	cr, err := a.changeRequestByID(id)
	if err != nil {
		return 0, err
	}
	p, err := a.projectBySlug(cr.ProjectSlug)
	if err != nil {
		return 0, err
	}
	targets := splitCSV(cr.Affects)
	if len(targets) == 0 {
		return 0, errors.New("change request has no affected targets")
	}
	count := 0
	for _, target := range targets {
		if strings.HasPrefix(strings.ToUpper(target), "ISS-") {
			n, err := a.regenerateIssueForChange(p, cr, target)
			if err != nil {
				return count, err
			}
			count += n
			continue
		}
		n, err := a.regenerateArtifactForChange(p, cr, target)
		if err != nil {
			return count, err
		}
		count += n
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`UPDATE change_requests SET status = ?, updated_at = ? WHERE id = ?`, "regenerated", now, cr.ID); err != nil {
		return count, err
	}
	return count, nil
}

func (a *app) regenerateIssueForChange(p project, cr changeRequest, issueID string) (int, error) {
	iss, err := a.getIssue(issueID)
	if err != nil {
		return 0, err
	}
	oldVersion, _ := a.currentIssueArtifactVersion(issueID)
	body := regenerateIssueBody(iss, cr)
	if aiBody, used, err := a.generateIssueRegeneration(p, iss, cr, body); err != nil {
		return 0, err
	} else if used && strings.TrimSpace(aiBody) != "" {
		body = aiBody
	}
	dir := filepath.Join("phases", "phase-001-foundation", "sprints", "sprint-001", "issues", issueID)
	newVersion, err := a.writeArtifact(p, "issue", issueID, "issue_spec", "issue", dir, ".md", body, "draft", "planner-agent", "Regenerated from "+cr.ID)
	if err != nil {
		return 0, err
	}
	if err := a.addArtifactEdge(oldVersion, newVersion, "regenerated_by:"+cr.ID); err != nil {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`UPDATE issues SET body = ?, status = CASE WHEN status = 'blocked' THEN 'backlog' ELSE status END, updated_at = ? WHERE id = ?`,
		body, now, issueID); err != nil {
		return 0, err
	}
	return 1, nil
}

func (a *app) currentIssueArtifactVersion(issueID string) (string, error) {
	var versionID string
	err := a.db.QueryRow(`SELECT av.id
		FROM artifacts ar
		JOIN artifact_versions av ON av.id = ar.current_version_id
		WHERE ar.scope_type = 'issue' AND ar.scope_id = ? AND ar.kind = 'issue_spec'`, issueID).Scan(&versionID)
	if err != nil {
		return "", err
	}
	return versionID, nil
}

func (a *app) regenerateArtifactForChange(p project, cr changeRequest, artifactID string) (int, error) {
	row, content, err := a.artifactContent(artifactID)
	if err != nil {
		return 0, err
	}
	oldVersion := row.VersionID
	newContent := regenerateArtifactContent(row, content, cr)
	if aiContent, used, err := a.generateArtifactRegeneration(p, row, content, cr, newContent); err != nil {
		return 0, err
	} else if used && strings.TrimSpace(aiContent) != "" {
		newContent = aiContent
	}
	ext := filepath.Ext(row.FilePath)
	if ext == "" {
		ext = ".md"
	}
	relDir := strings.TrimPrefix(filepath.Dir(row.FilePath), filepath.Join(appDir, "projects", p.Slug)+string(filepath.Separator))
	newVersion, err := a.writeArtifact(p, row.ScopeType, row.ScopeID, row.Kind, row.Name, relDir, ext, newContent, "draft", "change-agent", "Regenerated from "+cr.ID)
	if err != nil {
		return 0, err
	}
	if err := a.addArtifactEdge(oldVersion, newVersion, "regenerated_by:"+cr.ID); err != nil {
		return 0, err
	}
	return 1, nil
}

func regenerateArtifactContent(row artifactRow, content string, cr changeRequest) string {
	return fmt.Sprintf(`# Regenerated From Change Request

Change request: %s
Summary: %s
Original artifact: %s/%s

## Regeneration Notes

This version was regenerated because the change request affects this artifact. Review and edit as needed.

## Previous Content

%s
`, cr.ID, cr.Summary, row.Kind, row.Name, content)
}

func regenerateIssueBody(iss issue, cr changeRequest) string {
	return fmt.Sprintf(`# %s

## Change Request

%s: %s

## Updated Issue Spec

%s

## Regeneration Note

Review this issue against the change request before marking it ready.
`, iss.Title, cr.ID, cr.Summary, iss.Body)
}

func (a *app) setIssueStatus(issueID, status string) error {
	if err := a.setIssueStatusQuiet(issueID, status); err != nil {
		return err
	}
	fmt.Printf("%s -> %s\n", issueID, status)
	return nil
}

func (a *app) setIssueStatusQuiet(issueID, status string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.Exec(`UPDATE issues SET status = ?, updated_at = ? WHERE id = ?`, status, now, issueID)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("issue %q not found", issueID)
	}
	return nil
}

func (a *app) addIssueDependency(issueID, dependsOnIssueID string) error {
	if issueID == dependsOnIssueID {
		return errors.New("an issue cannot depend on itself")
	}
	if _, err := a.getIssue(issueID); err != nil {
		return err
	}
	if _, err := a.getIssue(dependsOnIssueID); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO issue_dependencies (issue_id, depends_on_issue_id, created_at) VALUES (?, ?, ?)`, issueID, dependsOnIssueID, now); err != nil {
		return err
	}
	fmt.Printf("%s depends on %s\n", issueID, dependsOnIssueID)
	return nil
}

func (a *app) issueStatusCounts(projectID string) (map[string]int, error) {
	counts := map[string]int{}
	rows, err := a.db.Query(`SELECT status, COUNT(*) FROM issues WHERE project_id = ? GROUP BY status`, projectID)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return counts, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

func (a *app) issueRows(projectID string) ([]issue, error) {
	rows, err := a.db.Query(`SELECT id, project_id, phase_id, sprint_id, title, body, status, priority, mode, agent, branch_name, workspace_path
		FROM issues WHERE project_id = ? ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []issue
	for rows.Next() {
		var iss issue
		if err := rows.Scan(&iss.ID, &iss.ProjectID, &iss.PhaseID, &iss.SprintID, &iss.Title, &iss.Body, &iss.Status, &iss.Priority, &iss.Mode, &iss.Agent, &iss.BranchName, &iss.WorkspacePath); err != nil {
			return nil, err
		}
		out = append(out, iss)
	}
	return out, rows.Err()
}

func (a *app) runRows(projectID string) ([]runRow, error) {
	rows, err := a.db.Query(`SELECT i.id, r.attempt, r.status, r.agent, r.started_at, r.ended_at, r.result_path
		FROM runs r
		JOIN issues i ON i.id = r.issue_id
		WHERE i.project_id = ?
		ORDER BY r.started_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []runRow
	for rows.Next() {
		var r runRow
		if err := rows.Scan(&r.IssueID, &r.Attempt, &r.Status, &r.Agent, &r.StartedAt, &r.EndedAt, &r.ResultPath); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *app) issueRunRows(issueID string) ([]runRow, error) {
	rows, err := a.db.Query(`SELECT issue_id, attempt, status, agent, started_at, ended_at, result_path
		FROM runs
		WHERE issue_id = ?
		ORDER BY attempt DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []runRow
	for rows.Next() {
		var r runRow
		if err := rows.Scan(&r.IssueID, &r.Attempt, &r.Status, &r.Agent, &r.StartedAt, &r.EndedAt, &r.ResultPath); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *app) latestContextPack(issueID string) (string, string) {
	var path string
	err := a.db.QueryRow(`SELECT file_path FROM context_packs WHERE scope_type = 'issue' AND scope_id = ? ORDER BY created_at DESC LIMIT 1`, issueID).Scan(&path)
	if err != nil || path == "" {
		return "", ""
	}
	b, err := os.ReadFile(filepath.Join(a.root, path))
	if err != nil {
		return path, ""
	}
	return path, string(b)
}

func (a *app) changeRows(projectID string) ([]map[string]string, error) {
	rows, err := a.db.Query(`SELECT id, status, summary, COALESCE(affects, ''), created_at FROM change_requests WHERE project_id = ? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var id, status, summary, affects, createdAt string
		if err := rows.Scan(&id, &status, &summary, &affects, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]string{"ID": id, "Status": status, "Summary": summary, "Affects": affects, "CreatedAt": createdAt})
	}
	return out, rows.Err()
}

func (a *app) getIssue(issueID string) (issue, error) {
	var iss issue
	err := a.db.QueryRow(`SELECT id, project_id, phase_id, sprint_id, title, body, status, priority, mode, agent, branch_name, workspace_path FROM issues WHERE id = ?`, issueID).
		Scan(&iss.ID, &iss.ProjectID, &iss.PhaseID, &iss.SprintID, &iss.Title, &iss.Body, &iss.Status, &iss.Priority, &iss.Mode, &iss.Agent, &iss.BranchName, &iss.WorkspacePath)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iss, fmt.Errorf("issue %q not found", issueID)
		}
		return iss, err
	}
	return iss, nil
}
