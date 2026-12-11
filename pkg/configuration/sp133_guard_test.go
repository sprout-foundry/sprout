package configuration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestNoLegacyHomeDotSprout is a CI guard: no non-test Go file should
// construct a path via filepath.Join(home..., ".sprout") for user-level
// state/cache/data. Project-folder-level .sprout paths are fine.
//
// This catches regressions where a new file resolves a user-level path
// to the old ~/.sprout location instead of the SP-133 category roots.
func TestNoLegacyHomeDotSprout(t *testing.T) {
	// Anchor to the repo root. Go runs tests with the working directory set to
	// the package directory, so walking a bare "pkg" here would target
	// pkg/configuration/pkg — which does not exist. filepath.Walk hands that
	// error to the walk func, the walk func returns nil, and the whole guard
	// passes vacuously no matter how many violations exist.
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	for _, sentinel := range []string{"go.mod", "pkg", "cmd"} {
		if _, err := os.Stat(filepath.Join(repoRoot, sentinel)); err != nil {
			t.Fatalf("repo root %q does not look like the sprout root (missing %s): %v", repoRoot, sentinel, err)
		}
	}

	// state/data/cache artifacts must not be resolved off the CONFIG root.
	// The legacy-.sprout check above misses this entirely — a path built from
	// configDir looks modern but still lands in the wrong category root, so a
	// writer and a reader can silently diverge on where an artifact lives.
	misrouted := map[string]string{
		"sessions":  "envutil.StateDir()",
		"logs":      "envutil.StateDir()",
		"changes":   "the project folder",
		"revisions": "the project folder",
		"runlogs":   "the project folder",
	}

	type finding struct {
		path string
		line int
		msg  string
	}

	// scan one directory; the second return value is the count of .go files
	// actually inspected, so a vacuous clean pass cannot hide a broken walk.
	scanDir := func(dir string) (scanned int, violations []finding, err error) {
		root := filepath.Join(repoRoot, dir)
		err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			if strings.Contains(path, "vendor") {
				return nil
			}

			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++

			// Skip comments about the .sprout dir (documentation) — we're
			// looking for code patterns, not comments.
			for i, line := range strings.Split(string(data), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
					continue
				}
				// Flag: filepath.Join(home..., ".sprout") for user-level paths.
				if strings.Contains(line, "filepath.Join(") &&
					strings.Contains(line, `".sprout"`) &&
					(strings.Contains(line, "home") || strings.Contains(line, "HOME") || strings.Contains(line, "homeDir")) {
					// Allow project-folder-level paths (relative ".sprout" under cwd/workspace).
					if strings.Contains(line, `cwd`) || strings.Contains(line, `projectFolder`) || strings.Contains(line, `rootDir`) || strings.Contains(line, `projectRoot`) || strings.Contains(line, `gitRoot`) || strings.Contains(line, `baseDir`) {
						continue
					}
					violations = append(violations, finding{path, i + 1,
						fmt.Sprintf("user-level filepath.Join(home..., \".sprout\") — use envutil.StateDir()/CacheDir()/ConfigDir() instead: %s", trimmed)})
				}
				// Flag: state/data/cache artifacts resolved off the CONFIG root.
				if strings.Contains(line, "filepath.Join(") && strings.Contains(line, "onfigDir") {
					for name, want := range misrouted {
						if strings.Contains(line, `"`+name+`"`) {
							violations = append(violations, finding{path, i + 1,
								fmt.Sprintf("%q resolved off the config root — use %s instead: %s", name, want, trimmed)})
						}
					}
				}
			}
			return nil
		})
		return scanned, violations, err
	}

	// The tree is churned by live processes (edits, builds, CI checkouts in
	// the same repo), so a transient file-not-found or a partially written
	// file must not fail the guard. Retry the scan a bounded number of times;
	// only a walk that still fails after the retry budget is reported — and
	// violations found in an otherwise successful scan are reported once,
	// never repeated by a retried attempt.
	const maxScanAttempts = 3
	var scanned int
	for _, dir := range []string{"pkg", "cmd"} {
		var violations []finding
		lastErr := error(nil)
		for attempt := 0; attempt < maxScanAttempts; attempt++ {
			s, v, err := scanDir(dir)
			if err == nil {
				scanned += s
				violations = v
				lastErr = nil
				break
			}
			lastErr = err
			time.Sleep(25 * time.Millisecond)
		}
		if lastErr != nil {
			t.Fatalf("walk %s: %v", dir, lastErr)
		}
		for _, v := range violations {
			t.Errorf("%s:%d: %s", v.path, v.line, v.msg)
		}
	}

	// Fail loudly if the walk found nothing — that means the guard is not
	// actually inspecting the tree and would pass regardless of violations.
	if scanned < 100 {
		t.Fatalf("guard only scanned %d files; it is not covering the tree", scanned)
	}
}
