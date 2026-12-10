#!/bin/bash
# Nightly Windows E2E harness. Drives REAL sprout (via the thin CLI) through
# three shells at once on a Windows-latest GitHub runner: PowerShell, cmd.exe
# and Git Bash. Each lane spawns its own native inner script, which:
#   1. git clones the example repo into an isolated dir
#   2. asks sprout to explore files and write SUMMARY.md (phase 1)
#   3. asks sprout to update SUMMARY.md with a follow-up section (phase 2)
# Each inner script exits 0 only when both phases ran AND both markers are
# present in SUMMARY.md. The driver runs all three concurrently and exits 1
# listing any lane that failed.
#
# Required env:
#   SPROUT_BIN        — path to the sprout executable
#   DEEPINFRA_API_KEY — the DeepInfra API key (from CI secrets)
#   EXAMPLE_REPO      — https URL of the public example repo
# Optional env:
#   HARNESS_WORK_DIR  — base temp dir (default: mktemp under TMPDIR/TMP)
set -u

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

: "${SPROUT_BIN:?SPROUT_BIN is required (path to the sprout executable)}"
: "${DEEPINFRA_API_KEY:?DEEPINFRA_API_KEY is required (DeepInfra key)}"
: "${EXAMPLE_REPO:?EXAMPLE_REPO is required (https URL of the example repo)}"

TMP_ROOT="${TMPDIR:-${TMP:-/tmp}}"
workdir="${HARNESS_WORK_DIR:-$(mktemp -d "$TMP_ROOT/sprout-windows-e2e.XXXXXX")}"
mkdir -p "$workdir"

shells=(powershell cmd bash)
export HARNESS_WORK_DIR="$workdir" SPROUT_BIN EXAMPLE_REPO

pids=()
for s in "${shells[@]}"; do
  case "$s" in
    powershell)
      HARNESS_SHELL_NAME=powershell \
        powershell.exe -NoProfile -NonInteractive \
          -File "$root/harness-inner-powershell.ps1" &
      ;;
    cmd)
      HARNESS_SHELL_NAME=cmd \
        cmd.exe /c "call \"$root/harness-inner-cmd.cmd\"" &
      ;;
    bash)
      HARNESS_SHELL_NAME=bash bash "$root/harness-inner-bash.sh" &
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
  echo "ALL THREE LANES PASSED"
else
  echo "HARNESS FAILED"
fi
exit "$fail"
