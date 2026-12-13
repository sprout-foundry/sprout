#!/bin/bash
# Nightly Windows E2E harness. Drives REAL sprout through three shells at once
# on a Windows-latest GitHub runner: PowerShell, cmd.exe and Git Bash. Each
# lane spawns its own native inner script, which:
#   1. git clones the example repo into an isolated dir
#   2. asks sprout to explore files and write SUMMARY.md (phase 1)
#   3. asks sprout to update SUMMARY.md with a follow-up section (phase 2)
# Each inner script exits 0 only when both phases ran AND both markers are
# present in SUMMARY.md. The driver runs all three concurrently and exits 1
# listing any lane that failed.
#
# Required env:
#   SPROUT_BIN        — path to the sprout executable (POSIX or Windows form)
#   DEEPINFRA_API_KEY — the DeepInfra API key (from CI secrets)
#   EXAMPLE_REPO      — https URL of the public example repo
# Optional env:
#   HARNESS_WORK_DIR  — explicit POSIX workdir (default: mktemp under TMPDIR)
#
# The native lanes (PowerShell, CMD) need Windows-native paths; the bash lane
# needs POSIX. The driver computes both forms and hands each lane what it
# understands.
set -u

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

: "${SPROUT_BIN:?SPROUT_BIN is required (path to the sprout executable)}"
: "${DEEPINFRA_API_KEY:?DEEPINFRA_API_KEY is required (DeepInfra key)}"
: "${EXAMPLE_REPO:?EXAMPLE_REPO is required (https URL of the example repo)}"

shells=(powershell cmd bash)

TMP_ROOT="${TMPDIR:-${TMP:-/tmp}}"
if [ -n "${HARNESS_WORK_DIR:-}" ]; then
  workdir_win="$(cygpath -w "$HARNESS_WORK_DIR" 2>/dev/null || echo "$HARNESS_WORK_DIR")"
else
  if [ -n "${RUNNER_TEMP:-}" ]; then
    workdir_win="$RUNNER_TEMP/windows-e2e"
  else
    workdir_win="$TMP_ROOT/sprout-windows-e2e.$$"
  fi
  mkdir -p "$workdir_win"
fi
HARNESS_WORK_DIR="$(cygpath -u "$workdir_win" 2>/dev/null || echo "$workdir_win")"
SPROUT_BIN_WIN="$(cygpath -w "$SPROUT_BIN" 2>/dev/null || echo "$SPROUT_BIN")"
export HARNESS_WORK_DIR HARNESS_WORK_DIR_WIN="$workdir_win" SPROUT_BIN SPROUT_BIN_WIN EXAMPLE_REPO

pids=()
for s in "${shells[@]}"; do
  case "$s" in
    powershell)
      # -File resolves the path literally — pass Windows form.
      ps_file="$(cygpath -w "$root/harness-inner-powershell.ps1" 2>/dev/null || echo "$root/harness-inner-powershell.ps1")"
      HARNESS_SHELL_NAME=powershell MSYS_NO_PATHCONV=1 \
        powershell.exe -NoProfile -NonInteractive -File "$ps_file" &
      ;;
    cmd)
      # MSYS mangles a Windows-style .cmd path as a spawn argument: it ends up
      # as a re-quoted token for cmd.exe ('"D:\...\file.cmd"'), which is then
      # "not recognized". Hand the path through the environment instead — env
      # vars pass to native Windows processes verbatim — and let cmd.exe expand
      # it inside the spawned command. Same mechanism the PowerShell lane uses
      # for its paths.
      cmd_file="$(cygpath -w "$root/harness-inner-cmd.cmd" 2>/dev/null || echo "$root/harness-inner-cmd.cmd")"
      HARNESS_SHELL_NAME=cmd MSYS_NO_PATHCONV=1 HARNESS_CMD_FILE="$cmd_file" \
        cmd.exe /c "call \"%HARNESS_CMD_FILE%\"" &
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
    echo "=== $s: FAILED (exit $code) — see logs-$s"
    fail=1
  fi
done

echo
echo "workdir: $workdir_win"
if [ "$fail" -eq 0 ]; then
  echo "ALL THREE LANES PASSED"
else
  echo "HARNESS FAILED"
fi
exit "$fail"
