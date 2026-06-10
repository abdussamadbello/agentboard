package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "agentboard: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printHelp()
		return nil
	}

	a, err := openApp(".")
	if err != nil {
		return err
	}
	defer a.db.Close()

	switch args[0] {
	case "init":
		return cmdInit(a)
	case "project":
		return cmdProject(a, args[1:])
	case "source":
		return cmdSource(a, args[1:])
	case "analyze":
		return cmdAnalyze(a, args[1:])
	case "clarify":
		return cmdClarify(a, args[1:])
	case "design":
		return cmdDesign(a, args[1:])
	case "plan":
		return cmdPlan(a, args[1:])
	case "issue":
		return cmdIssue(a, args[1:])
	case "run":
		return cmdRun(a, args[1:])
	case "orchestrate":
		return cmdOrchestrate(a, args[1:])
	case "serve":
		return cmdServe(a, args[1:])
	case "preview":
		return cmdPreview(a, args[1:])
	case "artifact":
		return cmdArtifact(a, args[1:])
	case "approval":
		return cmdApproval(a, args[1:])
	case "change":
		return cmdChange(a, args[1:])
	case "github":
		return cmdGitHub(a, args[1:])
	case "qa":
		return cmdQA(a, args[1:])
	case "config":
		return cmdConfig(a, args[1:])
	case "status":
		return cmdStatus(a)
	case "logs":
		return cmdLogs(a, args[1:])
	case "retry":
		return cmdRetry(a, args[1:])
	case "help", "--help", "-h":
		printHelp()
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printHelp() {
	fmt.Println(`AgentBoard local-first product development orchestrator

Commands:
  agentboard init
  agentboard project create "RFQ Platform"
  agentboard source add ./prd.md --project rfq-platform
  agentboard analyze rfq-platform
  agentboard clarify rfq-platform
  agentboard design rfq-platform
  agentboard plan rfq-platform
  agentboard issue list [--project rfq-platform]
  agentboard issue ready ISS-0001
  agentboard issue depend ISS-0002 ISS-0001
  agentboard run --issue ISS-0001 [--agent-cmd "codex exec ..."]
  agentboard run --issue ISS-0001 --agent codex --timeout 30m --retries 1
  agentboard run cancel ISS-0001
  agentboard orchestrate --project rfq-platform --concurrency 3
  agentboard preview --project rfq-platform --addr 127.0.0.1:0
  agentboard qa review ISS-0001
  agentboard config show
  agentboard config set-runner codex "codex exec --dangerously-bypass-approvals-and-sandbox"
  agentboard config set-ai openai gpt-5.4-mini
  agentboard config set-stage-provider cli
  agentboard config set-stage-agent product "codex exec"
  agentboard artifact list --project rfq-platform
  agentboard artifact show <artifact-id|version-id>
  agentboard approval list --project rfq-platform
  agentboard approval approve <artifact-id|version-id> --type design_acceptance
  agentboard change create --project rfq-platform --summary "Make dashboard simpler" --affects ISS-0003,ISS-0004
  agentboard change list --project rfq-platform
  agentboard change regenerate CR-0001
  agentboard github export --project rfq-platform
  agentboard serve --addr :8787
  agentboard status
  agentboard logs ISS-0001
  agentboard retry ISS-0001`)
}
