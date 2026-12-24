#!/bin/bash
# Two-process agentic benchmark for the in-process local provider (sinter).
#
#   scripts/bench-local-agent.sh <sprout-binary> <label> [model]
#
# A: fresh process, empty prefix cache — find and fix a failing Go test.
# B: fresh process, --last-session — a second user turn.
# Each process runs with --no-daemon so model load, warmup and the prompt
# cache start cold; results land in /private/tmp/sprout-local-bench/<label>
# (summary.txt has the per-call prefill/decode breakdown).
set -u
BIN=$1
LABEL=$2
MODEL=${3:-qwen3.6-35b-a3b-4bit}
HERE=$(cd "$(dirname "$0")" && pwd)
# /private/tmp, not /tmp: the session lookup resolves symlinks.
OUT=/private/tmp/sprout-local-bench/$LABEL
rm -rf "$OUT" && mkdir -p "$OUT/proj/stats"
W=$OUT/proj

cat >"$W/go.mod" <<'GO'
module example.com/statsdemo

go 1.22
GO
cat >"$W/stats/stats.go" <<'GO'
// Package stats provides small descriptive-statistics helpers.
package stats

import (
	"errors"
	"sort"
)

// ErrEmpty is returned when a function needs at least one value.
var ErrEmpty = errors.New("stats: empty input")

// Mean returns the arithmetic mean of xs.
func Mean(xs []float64) (float64, error) {
	if len(xs) == 0 {
		return 0, ErrEmpty
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs)), nil
}

// Median returns the middle value of xs, averaging the two middle values
// when len(xs) is even. xs is not modified.
func Median(xs []float64) (float64, error) {
	if len(xs) == 0 {
		return 0, ErrEmpty
	}
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[mid] + sorted[mid+1]) / 2, nil
	}
	return sorted[mid], nil
}
GO
cat >"$W/stats/stats_test.go" <<'GO'
package stats

import "testing"

func TestMean(t *testing.T) {
	got, err := Mean([]float64{1, 2, 3, 4})
	if err != nil || got != 2.5 {
		t.Fatalf("Mean = %v, %v; want 2.5", got, err)
	}
}

func TestMedianOdd(t *testing.T) {
	got, err := Median([]float64{5, 1, 3})
	if err != nil || got != 3 {
		t.Fatalf("Median = %v, %v; want 3", got, err)
	}
}

func TestMedianEven(t *testing.T) {
	got, err := Median([]float64{4, 1, 3, 2})
	if err != nil || got != 2.5 {
		t.Fatalf("Median = %v, %v; want 2.5", got, err)
	}
}
GO
(cd "$W" && git init -q && git add -A && git -c user.email=bench@example.com -c user.name=bench commit -qm init)

export SPROUT_CONFIG_DIR=$OUT/cfg XDG_CONFIG_HOME=$OUT/xdg SPROUT_STATE_DIR=$OUT/state
export SINTER_CACHE_DIR=$OUT/sinter-cache SPROUT_DUMP_PROMPT_DIR=$OUT/prompts
export SPROUT_NO_UPDATE_CHECK=1 SINTER_LOCAL_DEBUG=1 SPROUT_LOCAL_DEBUG=1
mkdir -p "$SPROUT_CONFIG_DIR" "$XDG_CONFIG_HOME" "$SPROUT_STATE_DIR" "$SPROUT_DUMP_PROMPT_DIR"

run() {
  local name=$1
  shift
  local t0 t1 rc
  t0=$(python3 -c 'import time; print(time.time())')
  (cd "$W" && "$BIN" agent --no-daemon --no-web-ui -p sprout-local -m "$MODEL" "$@") >"$OUT/$name.log" 2>&1
  rc=$?
  t1=$(python3 -c 'import time; print(time.time())')
  python3 -c "print('$name wall=%.1fs rc=$rc' % ($t1 - $t0))" | tee -a "$OUT/summary.txt"
}

run A "Run the Go tests in this repo. One fails; find the bug, fix it, and re-run the tests to confirm they pass."
run B --last-session "Now add a test for Median with a single value and run the tests again."
(cd "$W" && go test ./... >"$OUT/final-test.txt" 2>&1; echo "final go test rc=$?" | tee -a "$OUT/summary.txt")
python3 "$HERE/bench-local-agent-report.py" "$OUT" | tee -a "$OUT/summary.txt"
