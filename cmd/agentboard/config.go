package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (a *app) projectBySlug(slug string) (project, error) {
	var p project
	err := a.db.QueryRow(`SELECT id, name, slug, status FROM projects WHERE slug = ?`, slug).
		Scan(&p.ID, &p.Name, &p.Slug, &p.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return p, fmt.Errorf("project %q not found", slug)
		}
		return p, err
	}
	return p, nil
}

func (a *app) projectForIssue(issueID string) (project, error) {
	var slug string
	err := a.db.QueryRow(`SELECT p.slug FROM projects p JOIN issues i ON i.project_id = p.id WHERE i.id = ?`, issueID).Scan(&slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return project{}, fmt.Errorf("issue %q not found", issueID)
		}
		return project{}, err
	}
	return a.projectBySlug(slug)
}

func ensureProjectDirs(root, slug string) error {
	dirs := []string{"sources", "product", "phases", "chats", "runs", "context"}
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, appDir, "projects", slug, dir), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) projectPath(slug string, parts ...string) string {
	all := append([]string{a.root, appDir, "projects", slug}, parts...)
	return filepath.Join(all...)
}

func (a *app) configPath() string {
	return filepath.Join(a.root, appDir, "config.yaml")
}

func defaultConfig() appConfig {
	return appConfig{
		DefaultAgent:  "noop",
		Timeout:       30 * time.Minute,
		Retries:       0,
		AIProvider:    "auto",
		OpenAIModel:   "gpt-5.4-mini",
		StageProvider: "cli",
		Runners: map[string]string{
			"noop":     "",
			"codex":    "codex exec",
			"claude":   "claude",
			"opencode": "opencode run",
		},
		StageAgents: map[string]string{
			"product": "",
			"clarify": "",
			"design":  "",
			"planner": "",
			"qa":      "",
			"change":  "",
		},
	}
}

func (a *app) ensureDefaultConfig() error {
	if _, err := os.Stat(a.configPath()); err == nil {
		return nil
	}
	return a.saveConfig(defaultConfig())
}

func (a *app) loadConfig() (appConfig, error) {
	cfg := defaultConfig()
	if err := a.ensureDefaultConfig(); err != nil {
		return cfg, err
	}
	b, err := os.ReadFile(a.configPath())
	if err != nil {
		return cfg, err
	}
	lines := strings.Split(string(b), "\n")
	inRunners := false
	inStageAgents := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if strings.HasPrefix(line, "default_agent:") {
			cfg.DefaultAgent = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "default_agent:")), `"`)
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.HasPrefix(line, "timeout:") {
			raw := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "timeout:")), `"`)
			if d, err := time.ParseDuration(raw); err == nil {
				cfg.Timeout = d
			}
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.HasPrefix(line, "retries:") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, "retries:"))
			var retries int
			if _, err := fmt.Sscanf(raw, "%d", &retries); err == nil && retries >= 0 {
				cfg.Retries = retries
			}
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.HasPrefix(line, "ai_provider:") {
			cfg.AIProvider = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "ai_provider:")), `"`)
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.HasPrefix(line, "openai_model:") {
			cfg.OpenAIModel = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "openai_model:")), `"`)
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.HasPrefix(line, "stage_provider:") {
			cfg.StageProvider = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "stage_provider:")), `"`)
			inRunners = false
			inStageAgents = false
			continue
		}
		if strings.TrimSpace(line) == "runners:" {
			inRunners = true
			inStageAgents = false
			continue
		}
		if strings.TrimSpace(line) == "stage_agents:" {
			inRunners = false
			inStageAgents = true
			continue
		}
		if inRunners && strings.HasPrefix(line, "  ") {
			key, val, ok := strings.Cut(strings.TrimSpace(line), ":")
			if ok {
				cfg.Runners[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"`)
			}
		}
		if inStageAgents && strings.HasPrefix(line, "  ") {
			key, val, ok := strings.Cut(strings.TrimSpace(line), ":")
			if ok {
				cfg.StageAgents[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"`)
			}
		}
	}
	return cfg, nil
}

func (a *app) saveConfig(cfg appConfig) error {
	if err := os.MkdirAll(filepath.Dir(a.configPath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.configPath(), []byte(cfg.String()), 0o644)
}

func (cfg appConfig) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "default_agent: %s\n", cfg.DefaultAgent)
	fmt.Fprintf(&b, "timeout: %s\n", cfg.Timeout)
	fmt.Fprintf(&b, "retries: %d\n", cfg.Retries)
	fmt.Fprintf(&b, "ai_provider: %s\n", cfg.AIProvider)
	fmt.Fprintf(&b, "openai_model: %s\n", cfg.OpenAIModel)
	fmt.Fprintf(&b, "stage_provider: %s\n", cfg.StageProvider)
	fmt.Fprintln(&b, "runners:")
	keys := make([]string, 0, len(cfg.Runners))
	for key := range cfg.Runners {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(&b, "  %s: %q\n", key, cfg.Runners[key])
	}
	fmt.Fprintln(&b, "stage_agents:")
	stageKeys := make([]string, 0, len(cfg.StageAgents))
	for key := range cfg.StageAgents {
		stageKeys = append(stageKeys, key)
	}
	sort.Strings(stageKeys)
	for _, key := range stageKeys {
		fmt.Fprintf(&b, "  %s: %q\n", key, cfg.StageAgents[key])
	}
	return b.String()
}

func (cfg appConfig) shouldUseOpenAI() bool {
	if cfg.AIProvider == "template" {
		return false
	}
	if cfg.AIProvider == "openai" {
		return true
	}
	return os.Getenv("OPENAI_API_KEY") != ""
}

func validStage(stage string) bool {
	switch stage {
	case "product", "clarify", "design", "planner", "qa", "change":
		return true
	default:
		return false
	}
}
