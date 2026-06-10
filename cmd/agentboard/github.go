package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type githubExportRow struct {
	IssueID string
	Title   string
	Path    string
}

func cmdGitHub(a *app, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: agentboard github export --project rfq-platform")
	}
	switch args[0] {
	case "export", "note", "notes":
		fs := flag.NewFlagSet("github "+args[0], flag.ContinueOnError)
		projectSlug := fs.String("project", "", "project slug")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *projectSlug == "" {
			return errors.New("usage: agentboard github export --project rfq-platform")
		}
		rows, err := a.exportGitHubIssueNotes(*projectSlug)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			fmt.Printf("no issues to export for %s\n", *projectSlug)
			return nil
		}
		for _, row := range rows {
			fmt.Printf("%-8s %s\n", row.IssueID, row.Path)
		}
		return nil
	default:
		return errors.New("usage: agentboard github export --project rfq-platform")
	}
}

func (a *app) exportGitHubIssueNotes(projectSlug string) ([]githubExportRow, error) {
	p, err := a.projectBySlug(projectSlug)
	if err != nil {
		return nil, err
	}
	issues, err := a.issueRows(p.ID)
	if err != nil {
		return nil, err
	}
	outDir := a.projectPath(p.Slug, "github", "issues")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	rows := make([]githubExportRow, 0, len(issues))
	for _, iss := range issues {
		name := fmt.Sprintf("%s-%s.md", strings.ToLower(iss.ID), slugify(iss.Title))
		if strings.TrimSuffix(name, ".md") == strings.ToLower(iss.ID)+"-" {
			name = strings.ToLower(iss.ID) + ".md"
		}
		absPath := filepath.Join(outDir, name)
		content := renderGitHubIssueNote(p, iss)
		if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
			return nil, err
		}
		relPath, err := filepath.Rel(a.root, absPath)
		if err != nil {
			relPath = absPath
		}
		rows = append(rows, githubExportRow{IssueID: iss.ID, Title: iss.Title, Path: relPath})
	}
	return rows, nil
}

func renderGitHubIssueNote(p project, iss issue) string {
	var b strings.Builder
	title := fmt.Sprintf("%s: %s", iss.ID, iss.Title)
	fmt.Fprintf(&b, "---\ntitle: %q\nlabels:\n", title)
	for _, label := range []string{
		"agentboard",
		"project:" + p.Slug,
		"status:" + iss.Status,
		fmt.Sprintf("priority:P%d", iss.Priority),
		"agent:" + iss.Agent,
	} {
		fmt.Fprintf(&b, "  - %q\n", label)
	}
	fmt.Fprintf(&b, "---\n\n# %s\n\n", title)
	fmt.Fprintf(&b, "| Field | Value |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Project | %s |\n", p.Name)
	fmt.Fprintf(&b, "| Project slug | `%s` |\n", p.Slug)
	fmt.Fprintf(&b, "| Status | `%s` |\n", iss.Status)
	fmt.Fprintf(&b, "| Priority | P%d |\n", iss.Priority)
	fmt.Fprintf(&b, "| Mode | `%s` |\n", iss.Mode)
	fmt.Fprintf(&b, "| Agent | `%s` |\n", iss.Agent)
	if iss.BranchName.Valid && iss.BranchName.String != "" {
		fmt.Fprintf(&b, "| Branch | `%s` |\n", iss.BranchName.String)
	}
	if iss.WorkspacePath.Valid && iss.WorkspacePath.String != "" {
		fmt.Fprintf(&b, "| Workspace | `%s` |\n", iss.WorkspacePath.String)
	}
	fmt.Fprintf(&b, "\n## AgentBoard Issue\n\n%s", strings.TrimSpace(iss.Body))
	b.WriteString("\n")
	return b.String()
}
