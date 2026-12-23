package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitDiffSections_MnemonicPrefix(t *testing.T) {
	raw := strings.Join([]string{
		"diff --git c/main.go i/main.go",
		"index 111..222 100644",
		"--- c/main.go",
		"+++ i/main.go",
		"@@ -1,2 +1,2 @@",
		"-old",
		"+new",
		"diff --git c/deleted.txt i/deleted.txt",
		"deleted file mode 100644",
		"--- c/deleted.txt",
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-gone",
	}, "\n")

	sections := splitDiffSections(raw)
	if len(sections) != 2 {
		t.Fatalf("expected 2 sections, got %d: %v", len(sections), keysOf(sections))
	}
	if !strings.Contains(sections["main.go"], "+new") {
		t.Errorf("main.go section missing content: %q", sections["main.go"])
	}
	if !strings.Contains(sections["deleted.txt"], "-gone") {
		t.Errorf("deleted.txt section missing content: %q", sections["deleted.txt"])
	}
}

func TestSplitDiffSections_Noprefix(t *testing.T) {
	raw := "diff --git main.go main.go\n--- main.go\n+++ main.go\n@@ -1 +1 @@\n-old\n+new\n"
	if _, ok := splitDiffSections(raw)["main.go"]; !ok {
		t.Fatalf("expected noprefix path, got %v", keysOf(splitDiffSections(raw)))
	}
}

func TestPrepareBudgetedDiff_MnemonicPrefix(t *testing.T) {
	raw := "diff --git c/main.go i/main.go\n--- c/main.go\n+++ i/main.go\n@@ -1 +1 @@\n-old\n+new\n"
	out, _ := prepareBudgetedDiff([]CommitFileChange{{Status: "M", Path: "main.go"}}, raw, 0)
	if !strings.Contains(out, "→ main.go (modified, source): +1 -1") {
		t.Errorf("expected context header for mnemonic-prefix diff, got:\n%s", out)
	}
	if !strings.Contains(out, "+new") {
		t.Errorf("expected diff content, got:\n%s", out)
	}
}

func TestPrepareBudgetedDiff_FallbackWhenUnparsable(t *testing.T) {
	raw := "not a git diff at all\n+added line\n-removed line\n"
	out, _ := prepareBudgetedDiff(nil, raw, 0)
	if !strings.Contains(out, "+added line") {
		t.Errorf("expected raw fallback, got:\n%s", out)
	}
}

func TestStableDiffArgs(t *testing.T) {
	got := StableDiffArgs([]string{"diff", "--cached"})
	if len(got) != 6 || got[0] != "diff" || got[1] != "--src-prefix=a/" || got[5] != "--cached" {
		t.Fatalf("unexpected args: %v", got)
	}
	if got := StableDiffArgs([]string{"status"}); len(got) != 1 {
		t.Fatalf("non-diff should be unchanged: %v", got)
	}
}

func TestGetStagedDiff_MnemonicPrefixConfig(t *testing.T) {
	dir := newTestGitRepo(t)
	run := func(args ...string) {
		cmd := exec.Command("git", args...) // #nosec G204 -- test helper: fixed git binary, arguments come from the test
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("config", "diff.mnemonicPrefix", "true")
	run("config", "diff.noprefix", "false")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "f.txt")
	diff, err := GetStagedDiff(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "diff --git a/f.txt b/f.txt") {
		t.Errorf("expected a/ b/ prefixes, got:\n%s", diff)
	}
}
