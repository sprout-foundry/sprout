#!/bin/bash
# Per-shell inner harness for the Git Bash lane. Invoked by the driver via a
# plain bash invocation. Reads the same env vars as the other per-shell
# lanes: HARNESS_WORK_DIR, SPROUT_BIN, EXAMPLE_REPO, HARNESS_SHELL_NAME.
#
# Each shell gets an isolated clone ($HARNESS_WORK_DIR/clone-<shell>), its own
# SPROUT_CONFIG dir and its own logs ($HARNESS_WORK_DIR/logs-<shell>).
# Nothing is written outside $HARNESS_WORK_DIR.
#
# Env (required):
#   HARNESS_WORK_DIR  — base temp dir for this run (already created)
#   SPROUT_BIN        — path to the sprout executable
#   EXAMPLE_REPO      — https URL of the public example repo
#   HARNESS_SHELL_NAME — shell name (bash in this lane)
#   DEEPINFRA_API_KEY — the DeepInfra key (inherited from CI)
# Per-shell exits:
#   0 — phase 1 wrote SUMMARY.md and phase 2 updated it (asserted markers present)
#   1 — any failure (clone, sprout invocation, marker check)
set -u
set -o pipefail

shell="${HARNESS_SHELL_NAME:?HARNESS_SHELL_NAME is required}"
work="${HARNESS_WORK_DIR:?HARNESS_WORK_DIR is required}"
bin="${SPROUT_BIN:?}"
repo="${EXAMPLE_REPO:?}"

clone_dir="$work/clone-$shell"
config_dir="$work/config-$shell"
data_dir="$work/data-$shell"
log_dir="$work/logs-$shell"
mkdir -p "$log_dir"
cd "$work" || { echo "cannot cd $work" >&2; exit 1; }

clone_ok=1
git clone --depth 1 "$repo" "$clone_dir" > "$log_dir/clone.log" 2>&1 || clone_ok=0
if [ "$clone_ok" -ne 1 ]; then
	echo "[$shell] clone failed: $(tail -5 "$log_dir/clone.log")" >&2
	exit 1
fi
cd "$clone_dir" || { echo "cannot cd $clone_dir" >&2; exit 1; }

# Isolate sprout's config/state per shell.
export SPROUT_CONFIG_DIR="$config_dir"
export SPROUT_CONFIG="$config_dir"
export SPROUT_DATA_DIR="$data_dir"
export SPROUT_STATE_DIR="$work/state-$shell"
export SPROUT_CACHE_DIR="$work/cache-$shell"
export SPROUT_DAEMON="0"
export EXAMPLE_REPO="$repo"

model="deepinfra:deepseek-ai/DeepSeek-V4.1-Flash-1017"

phase1="Explore the repository at the current directory: read README.md and a couple of source files, then write a file called SUMMARY.md at the repository root. The summary should say what this repository is about and which files you read. Include the literal string HARNESS-PHASE-1 somewhere in SUMMARY.md."
phase2="Read SUMMARY.md at the repository root. Add a new section at the very end headed exactly '## Follow-up', describing what changed in one or two sentences. Include the literal string HARNESS-PHASE-2 somewhere in the file."

run_step() {
	local phase="$1" prompt="$2"
	local out="$log_dir/$phase.log"
	"$bin" agent --skip-prompt --no-daemon --model "$model" "$prompt" > "$out" 2>&1
	echo $?
}

code1="$(run_step phase1 "$phase1")"
if [ "$code1" != "0" ]; then
	echo "[$shell] phase 1 failed with exit code $code1" >&2
	tail -30 "$log_dir/phase1.log" >&2
	exit 1
fi

if [ ! -f SUMMARY.md ] || ! grep -q "HARNESS-PHASE-1" SUMMARY.md; then
	echo "[$shell] phase 1 did not write SUMMARY.md with HARNESS-PHASE-1" >&2
	tail -30 "$log_dir/phase1.log" >&2
	exit 1
fi

code2="$(run_step phase2 "$phase2")"
if [ "$code2" != "0" ]; then
	echo "[$shell] phase 2 failed with exit code $code2" >&2
	tail -30 "$log_dir/phase2.log" >&2
	exit 1
fi

if ! grep -q "HARNESS-PHASE-1" SUMMARY.md || ! grep -q "HARNESS-PHASE-2" SUMMARY.md; then
	echo "[$shell] phase 2 did not produce SUMMARY.md with both markers (HARNESS-PHASE-1 and HARNESS-PHASE-2)" >&2
	tail -30 "$log_dir/phase2.log" >&2
	exit 1
fi

echo "[$shell] PASS"
exit 0
