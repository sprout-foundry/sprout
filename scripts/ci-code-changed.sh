#!/usr/bin/env bash
# Prints code=true or code=false for GitHub Actions: false only when every file
# the push or pull request changes is documentation, so the build and test jobs
# can skip it. Documentation is the docs site (not the generated docs/api), the
# roadmap, and the repository's top-level Markdown files. Markdown elsewhere is
# not counted: prompts and skills are embedded .md files the tests read.
# Anything it cannot decide (a scheduled or manual run, a missing base, a diff
# that fails) counts as code, so the checks run.
#
# Usage: ci-code-changed.sh <event> <base> <head>
set -u

event="${1:-}" base="${2:-}" head="${3:-}"

code() { echo "code=true"; exit 0; }

case "$event" in
  pull_request|push) ;;
  *) code ;;
esac
if [ -z "$base" ] || [ -z "$head" ] || [ -z "${base//0/}" ]; then
  code
fi
range="$base...$head"
[ "$event" = push ] && range="$base..$head"
files=$(git diff --name-only "$range" 2>/dev/null) || code
[ -n "$files" ] || code

while IFS= read -r f; do
  case "$f" in
    docs/api/*) code ;;
    docs/*|roadmap/*) ;;
    */*) code ;;
    *.md) ;;
    *) code ;;
  esac
done <<< "$files"
echo "code=false"
