package main

import (
	"database/sql"
	"time"
)

type app struct {
	root string
	db   *sql.DB
}

type appConfig struct {
	DefaultAgent  string
	Timeout       time.Duration
	Retries       int
	Runners       map[string]string
	AIProvider    string
	OpenAIModel   string
	StageProvider string
	StageAgents   map[string]string
}

type project struct {
	ID     string
	Name   string
	Slug   string
	Status string
}

type issue struct {
	ID            string
	ProjectID     string
	PhaseID       sql.NullString
	SprintID      sql.NullString
	Title         string
	Body          string
	Status        string
	Priority      int
	Mode          string
	Agent         string
	BranchName    sql.NullString
	WorkspacePath sql.NullString
}

type issueSpec struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Priority int    `json:"priority"`
	Body     string `json:"body"`
}

type artifactRow struct {
	ID            string
	VersionID     string
	ProjectSlug   string
	ScopeType     string
	ScopeID       string
	Kind          string
	Name          string
	VersionNumber int
	FilePath      string
	Status        string
	UpdatedAt     string
}

type runRow struct {
	IssueID    string
	Attempt    int
	Status     string
	Agent      string
	StartedAt  sql.NullString
	EndedAt    sql.NullString
	ResultPath sql.NullString
}

type orchestratorOptions struct {
	ProjectSlug    string
	Concurrency    int
	MinConcurrency int
	Adaptive       bool
	PollInterval   time.Duration
	Once           bool
	QA             bool
	AgentName      string
	AgentCmd       string
	Timeout        time.Duration
	Retries        int
}

type orchestratorWave struct {
	Started  int
	Failures int
	Capacity int
}

type orchestratorSummary struct {
	Started   int
	Done      int
	Blocked   int
	Failed    int
	Remaining int
}

type runEnvironment struct {
	ProjectSlug string
	IssueID     string
	Workspace   string
	PreviewHost string
	PreviewPort int
	PreviewURL  string
}

type changeRequest struct {
	ID          string
	ProjectID   string
	ProjectSlug string
	Source      string
	Summary     string
	Affects     string
	Status      string
	CreatedAt   string
	UpdatedAt   string
}
