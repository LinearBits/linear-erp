#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
service_root="$(cd "$script_dir/.." && pwd)"
report_file="$(mktemp "${TMPDIR:-/tmp}/linear-erp-silent-returns.XXXXXX")"
trap 'rm -f "$report_file"' EXIT

cd "$service_root"

git ls-files -z -- '*.go' |
while IFS= read -r -d '' file; do
  case "$file" in
    *_test.go|*/vendor/*|*_generated.go) continue ;;
  esac

  awk -v file="$file" '
    function brace_delta(value, copy, opens, closes) {
      copy = value
      opens = gsub(/\{/, "", copy)
      copy = value
      closes = gsub(/\}/, "", copy)
      return opens - closes
    }

    function emit(kind, value) {
      sub(/^[[:space:]]+/, "", value)
      sub(/[[:space:]]+$/, "", value)
      printf "%s:%d:%s:%s\n", file, NR, kind, value
    }

    {
      line = $0
      code = line
      sub(/[[:space:]]*\/\/.*/, "", code)

      if (!in_error && code ~ /if[[:space:]].*err.*!=[[:space:]]*nil/) {
        in_error = 1
        origin = NR
        depth = brace_delta(code)
      } else if (in_error) {
        depth += brace_delta(code)
      }

      if (in_error && NR > origin) {
        zero_only_return = code ~ /^[[:space:]]*return[[:space:]]+(nil|false|0|"")([[:space:]]*,[[:space:]]*(nil|false|0|""))*[[:space:]]*$/
        if (zero_only_return) {
          emit("success-return-after-error", line)
        } else if (code ~ /^[[:space:]]*continue[[:space:]]*$/) {
          emit("continue-after-error", line)
        } else if (code ~ /^[[:space:]]*break[[:space:]]*$/) {
          emit("break-after-error", line)
        }
      }

      if (in_error && depth <= 0) {
        in_error = 0
      }
    }
  ' "$file"
done | LC_ALL=C sort > "$report_file"

candidate_count="$(wc -l < "$report_file" | tr -d '[:space:]')"
printf 'Silent-return candidates: %s\n' "$candidate_count"
if [[ "$candidate_count" != "0" ]]; then
  printf 'Review these advisory candidates; this inventory does not fail the logging gate:\n'
  sed 's/^/  /' "$report_file"
fi
