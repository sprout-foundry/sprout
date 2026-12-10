#!/bin/bash
# Nightly Windows E2E harness. Drives REAL sprout (via the thin CLI) through
# three shells at once on a Windows-latest GitHub runner: PowerShell, cmd.exe
# and Git Bash. Each shell independently:
#   1. git clones the example repo (an isolated copy per shell)
#   2. asks sprout to explore files and write SUMMARY.md (phase 1)
#   3. asks sprout to update SUMMARY.md with a follow-up section (phase 2)
# Each inner process exits 0 only when both phases ran AND both markers are
# present in SUMMARY.md. The driver runs all three concurrently and exits 1
# listing any shell that failed (with a tail of its log).
#
# Required env:
#   SPROUT_BIN        — path to the sprout executable
#   DEEPINFRA_API_KEY — the DeepInfra API key (from CI secrets)
#   EXAMPLE_REPO      — https URL of the public example repo (e.g.
#                       https://github.com/sprout-foundry/sprout-example.git)
# Optional env:
#   HARNESS_WORK_DIR  — base temp dir (default: mktemp under TMPDIR/TMP)
set -u

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
inner="$root/harness-inner.sh"

: "${SPROUT_BIN:?SPROUT_BIN is required (path to the sprout executable)}"
: "${DEEPINFRA_API_KEY:?DEEPINFRA_API_KEY is required (DeepInfra key)}"
: "${EXAMPLE_REPO:?EXAMPLE_REPO is required (https URL of the example repo)}"

TMP_ROOT="${TMPDIR:-${TMP:-/tmp}}"
workdir="${HARNESS_WORK_DIR:-$(mktemp -d "$TMP_ROOT/sprout-windows-e2e.XXXXXX")}"
mkdir -p "$workdir"

shells=(powershell cmd bash)
export HARNESS_WORK_DIR="$workdir"
export SPROUT_BIN EXAMPLE_REPO

# Only one thing to spawn: the inner script, invoked by each of the three
# outer shells. Each inner process receives its own shell name.
pids=()
for s in "${shells[@]}"; do
  case "$s" in
    powershell)
      powershell.exe -NoProfile -NonInteractive -Command "bash '$inner' powershell" &
      ;;
    cmd)
      cmd.exe /c "bash '$inner' cmd" &
      ;;
    bash)
      bash "$inner" bash &
      ;;
  esac
  pids+=("$!")
done

fail=0
for i in "${!shells[@]}"; do
  s="${shells[$i]}"
  if wait "${pids[$i]}"; then
    echo "=== $s: exit 0"
  else
    code=$?
    echo "=== $s: FAILED (exit $code) — see $workdir/logs-$s"
    fail=1
  fi
done

echo
echo "workdir: $workdir"
if [ "$fail" -eq 0 ]; then
  echo "ALL THREE SHELLS PASSED"
else
  echo "HARNESS FAILED"
fi
exit "$fail"
