#!/usr/bin/env bash
# Cross-agent PostToolUse / CLI format-and-lint hook.
# Supports:
#   - Antigravity PostToolUse hooks (stdin JSON: .toolCall.args.Path / .TargetFile)
#   - Claude Code PostToolUse hooks (stdin JSON: .tool_input.file_path / .tool_response.filePath)
#   - Direct CLI invocation: .agents/scripts/format_and_lint.sh <file_path>

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

hook_mode=false
file_path=""
tool_error=""
project_dir="${CLAUDE_PROJECT_DIR:-$DEFAULT_PROJECT_DIR}"

if [[ $# -gt 0 ]]; then
  file_path="$1"
elif [[ ! -t 0 ]]; then
  hook_mode=true
  payload="$(cat)"
  if [[ -n "$payload" ]]; then
    if command -v jq >/dev/null 2>&1; then
      tool_error="$(printf '%s' "$payload" | jq -r '.error // empty' 2>/dev/null || true)"
      file_path="$(printf '%s' "$payload" | jq -r '
        .tool_input.file_path
        // .tool_response.filePath
        // .toolCall.args.Path
        // .toolCall.args.TargetFile
        // .toolCall.args.path
        // .toolCall.args.file_path
        // empty
      ' 2>/dev/null || true)"
    elif command -v node >/dev/null 2>&1; then
      parsed="$(printf '%s' "$payload" | node -e '
        const fs = require("fs");
        try {
          const d = JSON.parse(fs.readFileSync(0, "utf8"));
          const err = d.error || "";
          const fp =
            d.tool_input?.file_path ||
            d.tool_response?.filePath ||
            d.toolCall?.args?.Path ||
            d.toolCall?.args?.TargetFile ||
            d.toolCall?.args?.path ||
            d.toolCall?.args?.file_path ||
            "";
          process.stdout.write(err + "\n" + fp);
        } catch {}
      ' 2>/dev/null || true)"
      tool_error="$(printf '%s\n' "$parsed" | sed -n '1p')"
      file_path="$(printf '%s\n' "$parsed" | sed -n '2p')"
    fi
  fi
fi

finish() {
  if [[ "$hook_mode" == true ]]; then
    printf '{}\n'
  fi
  exit 0
}

if [[ -n "$tool_error" || -z "$file_path" || "$file_path" == "null" ]]; then
  finish
fi

if [[ "$file_path" != /* ]]; then
  file_path="$project_dir/$file_path"
fi

if [[ ! -f "$file_path" || "$file_path" != "$project_dir/"* ]]; then
  finish
fi

# Never rewrite generated outputs.
case "$file_path" in
  */_generated/*|*/.generated/*|*.generated.ts|*/dist/*|*/node_modules/*|*/coverage/*)
    finish
    ;;
esac

cd "$project_dir"

run_cmd() {
  if [[ "$hook_mode" == true ]]; then
    "$@" >&2
  else
    "$@"
  fi
}

case "$file_path" in
  *.go)
    if command -v gofmt >/dev/null 2>&1; then
      run_cmd gofmt -w "$file_path" || true
    fi
    ;;
  *.ts|*.tsx|*.mts|*.cts|*.js|*.jsx|*.mjs|*.cjs|*.json|*.jsonc|*.css|*.md|*.mdx|*.yaml|*.yml)
    if [[ -x "$project_dir/node_modules/.bin/oxfmt" ]]; then
      run_cmd "$project_dir/node_modules/.bin/oxfmt" --no-error-on-unmatched-pattern "$file_path" || true
    elif [[ -x "$project_dir/web/node_modules/.bin/prettier" ]]; then
      run_cmd "$project_dir/web/node_modules/.bin/prettier" --write --log-level warn "$file_path" || true
    elif [[ -x "$project_dir/node_modules/.bin/prettier" ]]; then
      run_cmd "$project_dir/node_modules/.bin/prettier" --write --log-level warn "$file_path" || true
    elif [[ -x "$project_dir/../linear-bits/node_modules/.bin/oxfmt" ]]; then
      run_cmd "$project_dir/../linear-bits/node_modules/.bin/oxfmt" --no-error-on-unmatched-pattern "$file_path" || true
    elif [[ -x "$project_dir/../linear-bits/web/node_modules/.bin/prettier" ]]; then
      run_cmd "$project_dir/../linear-bits/web/node_modules/.bin/prettier" --write --log-level warn "$file_path" || true
    fi
    ;;
esac

# Targeted fast lint on JS/TS files when oxlint is installed locally or in the host repo.
case "$file_path" in
  *.ts|*.tsx|*.js|*.jsx|*.mjs|*.mts)
    if [[ -x "$project_dir/node_modules/.bin/oxlint" ]]; then
      run_cmd "$project_dir/node_modules/.bin/oxlint" --quiet "$file_path" || true
    elif [[ -x "$project_dir/../linear-bits/node_modules/.bin/oxlint" ]]; then
      run_cmd "$project_dir/../linear-bits/node_modules/.bin/oxlint" --quiet "$file_path" || true
    fi
    ;;
esac

finish
