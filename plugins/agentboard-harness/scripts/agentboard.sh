#!/usr/bin/env bash
set -euo pipefail

if [[ -n "${AGENTBOARD_BIN:-}" ]]; then
  exec "$AGENTBOARD_BIN" "$@"
fi

if [[ -x "./agentboard" ]]; then
  exec ./agentboard "$@"
fi

if [[ -f "./cmd/agentboard/main.go" ]]; then
  exec go run ./cmd/agentboard "$@"
fi

echo "agentboard binary not found. Set AGENTBOARD_BIN or run from the AgentBoard repo root." >&2
exit 127
