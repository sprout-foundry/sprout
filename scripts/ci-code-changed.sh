#!/usr/bin/env bash
# Prints code=true or code=false for GitHub Actions: false only when every file
# the push or pull request changes is documentation, so the build and test jobs
# can skip it. Documentation is a Markdown file in the docs site (not the
# generated docs/api, not docs/__tests__), the roadmap, or the repository's top
# level, except the Markdown files a check reads: README.md and
# docs/CONSUMPTION_GUIDE.md (docs/__tests__/consumption-guide.test.js) and the
# generated docs/CLOUD_BACKEND_CONTRACT.md. Anything else is code, including
# Markdown elsewhere (prompts and skills are embedded .md files the tests read)
# and any non-Markdown file under docs/.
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
    README.md|docs/CONSUMPTION_GUIDE.md|docs/CLOUD_BACKEND_CONTRACT.md) code ;;
    docs/api/*|docs/__tests__/*) code ;;
    docs/*.md|roadmap/*.md) ;;
    */*) code ;;
    *.md) ;;
    *) code ;;
  esac
done <<< "$files"
echo "code=false"
