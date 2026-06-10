#!/usr/bin/env bash
set -euo pipefail

prompt_path="${AGENTBOARD_STAGE_PROMPT:-}"
if [[ -z "$prompt_path" || ! -f "$prompt_path" ]]; then
  echo "AGENTBOARD_STAGE_PROMPT must point to a readable prompt file." >&2
  exit 2
fi

if ! command -v opencode >/dev/null 2>&1; then
  echo "opencode CLI not found in PATH." >&2
  exit 127
fi

exec opencode run "$(cat "$prompt_path")"
