#!/usr/bin/env bash
# for-each-module.sh — Run a Go command in every workspace module directory.
#
# Usage (from backend/):
#   bash scripts/for-each-module.sh <go-command> [args...]
#
# Examples:
#   bash scripts/for-each-module.sh go build ./...
#   bash scripts/for-each-module.sh go vet ./...
#   bash scripts/for-each-module.sh go test ./... -short -count=1
#   bash scripts/for-each-module.sh golangci-lint run --config .golangci.yml ./...
#
# Exit codes:
#   0  — all modules passed
#   1  — one or more modules failed (failures are reported inline)
#
# The script runs the command from the BACKEND ROOT for the root module,
# then cd's into each nested feature module directory listed in go.work.

set -eo pipefail

BACKEND_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$BACKEND_ROOT"

if [ $# -eq 0 ]; then
    echo "Usage: $0 <command> [args...]" >&2
    exit 1
fi

# Separate leading KEY=VALUE env var assignments from the actual command.
# e.g. "GOTOOLCHAIN=go1.26.4 go test ./..." → env vars + command.
ENV_PREFIX=()
CMD=()
for arg in "$@"; do
    if [ ${#CMD[@]} -eq 0 ] && [[ "$arg" =~ ^[A-Za-z_][A-Za-z0-9_]*= ]]; then
        ENV_PREFIX+=("$arg")
    else
        CMD+=("$arg")
    fi
done

if [ ${#CMD[@]} -eq 0 ]; then
    echo "ERROR: a command is required after environment assignments" >&2
    exit 1
fi

GOWORK_FILE="$BACKEND_ROOT/go.work"

if [ ! -f "$GOWORK_FILE" ]; then
    echo "ERROR: go.work not found at $GOWORK_FILE" >&2
    exit 1
fi

# Capture enumeration synchronously so process substitution cannot hide failures.
if ! workspace_json=$(env "${ENV_PREFIX[@]}" GOWORK="$GOWORK_FILE" go work edit -json); then
    echo "ERROR: failed to enumerate workspace modules" >&2
    exit 1
fi
if ! module_paths=$(printf '%s' "$workspace_json" | python3 -c '
import json, sys
entries = json.load(sys.stdin).get("Use")
if not isinstance(entries, list) or not entries:
    sys.exit("ERROR: workspace module inventory is empty")
for entry in entries:
    path = entry.get("DiskPath")
    if not isinstance(path, str) or not path.strip() or "\n" in path or "\r" in path:
        sys.exit("ERROR: invalid workspace module path")
    print(path)
'); then
    echo "ERROR: invalid workspace module inventory" >&2
    exit 1
fi

MODULES=()
while IFS= read -r path; do
    MODULES+=("$path")
done <<< "$module_paths"

for diskpath in "${MODULES[@]}"; do
    case "$diskpath" in
        /*) dir="$diskpath" ;;
        *) dir="$BACKEND_ROOT/$diskpath" ;;
    esac
    if [[ ! -d "$dir" || ! -f "$dir/go.mod" ]]; then
        echo "ERROR: workspace module directory or go.mod not found: $dir" >&2
        exit 1
    fi
done

failed=0
failed_modules=()

for diskpath in "${MODULES[@]}"; do
    if [ "$diskpath" = "." ]; then
        label="(root)"
        dir="$BACKEND_ROOT"
    else
        label="$diskpath"
        case "$diskpath" in
            /*) dir="$diskpath" ;;
            *) dir="$BACKEND_ROOT/$diskpath" ;;
        esac
    fi

    # Temporarily disable errexit: `result=$(...)` is a simple command whose
    # exit status is checked by `set -e`, so without this a single failing
    # module would abort the whole loop instead of being recorded below and
    # letting the remaining modules run.
    set +e
    if [ ${#ENV_PREFIX[@]} -gt 0 ]; then
        result=$(cd "$dir" && env "${ENV_PREFIX[@]}" "${CMD[@]}" 2>&1)
    else
        result=$(cd "$dir" && "${CMD[@]}" 2>&1)
    fi
    code=$?
    set -e
    if [ $code -ne 0 ]; then
        echo "FAIL [$label]:"
        echo "$result" | sed 's/^/  /'
        failed=$((failed+1))
        failed_modules+=("$label")
    else
        echo "PASS [$label]"
    fi
done

if [ $failed -gt 0 ]; then
    echo ""
    echo "FAILED modules ($failed): ${failed_modules[*]:-}"
    exit 1
fi

echo "PASSED modules (${#MODULES[@]})"
