package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// git runs a credential helper with the operation as its argument; `get` is
// the one that needs an answer, and a machine with no git sign-in answers
// nothing so git falls back to its own prompt.
func TestGitCredentialHelperAnswersOnlyGet(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	cases := []struct{ op, want string }{
		{"get", ""},
		{"store", ""},
		{"erase", ""},
		{"", ""},
	}
	for _, c := range cases {
		cmd := &cobra.Command{}
		cmd.SetIn(strings.NewReader("protocol=https\nhost=git.example.com\n\n"))
		out := &bytes.Buffer{}
		cmd.SetOut(out)
		args := []string{}
		if c.op != "" {
			args = append(args, c.op)
		}
		if err := runGitCredentialHelper(cmd, args); err != nil {
			t.Fatalf("%q: %v", c.op, err)
		}
		if got := out.String(); got != c.want {
			t.Fatalf("%q answered %q, want %q", c.op, got, c.want)
		}
	}
}

// The installed entry is a section git accepts: `git config --get` reads the
// helper back for the host.
func TestInstalledEntryIsReadableByGitConfigShape(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := platformauth.InstallGitCredentialHelper("git.example.com", "/usr/local/bin/sprout")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// git reads a URL-scoped helper as `credential.https://<host>.helper`.
	if !strings.Contains(string(data), `[credential "https://git.example.com"]`) || !strings.Contains(string(data), "helper = !") {
		t.Fatalf("entry is not a URL-scoped helper:\n%s", data)
	}
}
