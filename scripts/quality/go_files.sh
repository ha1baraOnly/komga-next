#!/usr/bin/env bash

set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
cd "$REPO_ROOT"

# Optional extra excludes (newline-separated regex).
# Example:
#   export QUALITY_GO_FILE_EXCLUDE_REGEX=$'^temp/\\n^third_party/'
EXTRA_EXCLUDE_REGEX="${QUALITY_GO_FILE_EXCLUDE_REGEX:-}"

collect_candidates() {
  git ls-files '*.go'
  git ls-files --others --exclude-standard '*.go'
}

should_exclude() {
  local file="$1"

  case "$file" in
    */node_modules/*) return 0 ;;
    */vendor/*) return 0 ;;
    */.venv/*) return 0 ;;
  esac

  if [[ -n "$EXTRA_EXCLUDE_REGEX" ]] && printf '%s\n' "$file" | grep -Eq "$EXTRA_EXCLUDE_REGEX"; then
    return 0
  fi

  return 1
}

collect_candidates \
  | awk 'NF > 0' \
  | sort -u \
  | while IFS= read -r file; do
      [[ -z "$file" ]] && continue
      if should_exclude "$file"; then
        continue
      fi
      printf '%s\n' "$file"
    done
