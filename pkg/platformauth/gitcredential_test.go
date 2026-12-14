package platformauth

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGitPlatform answers /cli/git-token for one cli token.
func fakeGitPlatform(t *testing.T, token string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cli/git-token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		switch status {
		case http.StatusCreated:
			_, _ = w.Write([]byte(`{"access_token":"spt_git","username":"ada-a1b2c3","host":"git.example.com"}`))
		case http.StatusConflict:
			_, _ = w.Write([]byte(`{"error":"this deployment does not serve a git host","code":"git_not_available"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGitTokenStoresTheCredential(t *testing.T) {
	isolate(t)
	srv := fakeGitPlatform(t, "spt_cli", http.StatusCreated)
	cred, err := GitToken(context.Background(), srv.URL, "spt_cli")
	if err != nil {
		t.Fatalf("GitToken = %v", err)
	}
	if cred.Host != "git.example.com" || cred.Username != "ada-a1b2c3" {
		t.Fatalf("credential = %+v", cred)
	}
	loaded, token, ok := LoadGitCredential()
	if !ok || token != "spt_git" || loaded.Host != "git.example.com" {
		t.Fatalf("stored credential = %+v %q %v", loaded, token, ok)
	}
}

func TestGitTokenReportsADeploymentWithoutGit(t *testing.T) {
	isolate(t)
	srv := fakeGitPlatform(t, "spt_cli", http.StatusConflict)
	if _, err := GitToken(context.Background(), srv.URL, "spt_cli"); err != ErrGitNotEnabled {
		t.Fatalf("GitToken = %v, want ErrGitNotEnabled", err)
	}
}

func TestAnswerGitCredentialAnswersOnlyTheSignedInHost(t *testing.T) {
	isolate(t)
	if err := saveGitCredential(&GitCredential{Host: "git.example.com", Username: "ada"}); err != nil {
		t.Fatal(err)
	}
	if err := storeSecret(gitCredentialKey, "spt_git"); err != nil {
		t.Fatal(err)
	}

	req := ParseCredentialRequest(strings.NewReader("protocol=https\nhost=git.example.com\npath=ada/proj.git\n\n"))
	user, pass, ok := AnswerGitCredential(req)
	if !ok || user != "ada" || pass != "spt_git" {
		t.Fatalf("answer = %q %q %v", user, pass, ok)
	}

	if _, _, ok := AnswerGitCredential(ParseCredentialRequest(strings.NewReader("protocol=https\nhost=github.com\n\n"))); ok {
		t.Error("answered for another host")
	}
	if _, _, ok := AnswerGitCredential(ParseCredentialRequest(strings.NewReader("protocol=ssh\nhost=git.example.com\n\n"))); ok {
		t.Error("answered for ssh")
	}
	if _, _, ok := AnswerGitCredential(ParseCredentialRequest(strings.NewReader("protocol=https\nhost=git.example.com\nusername=someone-else\n\n"))); ok {
		t.Error("answered for a username this machine is not signed in as")
	}
}

func TestAnswerGitCredentialWithoutASignIn(t *testing.T) {
	isolate(t)
	req := ParseCredentialRequest(strings.NewReader("protocol=https\nhost=git.example.com\n\n"))
	if _, _, ok := AnswerGitCredential(req); ok {
		t.Error("answered without a git sign-in")
	}
}

func TestWriteCredentialAnswer(t *testing.T) {
	var out bytes.Buffer
	WriteCredentialAnswer(&out, "ada", "spt_git")
	if got := out.String(); got != "username=ada\npassword=spt_git\n" {
		t.Fatalf("answer = %q", got)
	}
}

func TestInstallGitCredentialHelperScopesToTheHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(path, []byte("[credential]\n\thelper = osxkeychain\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	written, err := InstallGitCredentialHelper("git.example.com", "/usr/local/bin/sprout")
	if err != nil {
		t.Fatalf("install = %v", err)
	}
	data, _ := os.ReadFile(written)
	text := string(data)
	if !strings.Contains(text, `[credential "https://git.example.com"]`) {
		t.Fatalf("host section missing:\n%s", text)
	}
	if !strings.Contains(text, "helper = !'/usr/local/bin/sprout' git-credential-helper") {
		t.Fatalf("helper entry missing:\n%s", text)
	}
	if !strings.Contains(text, "helper = osxkeychain") {
		t.Fatalf("the person's other helper was dropped:\n%s", text)
	}

	// Installing again replaces the entry rather than adding a second.
	if _, err := InstallGitCredentialHelper("git.example.com", "/opt/sprout"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(written)
	if n := strings.Count(string(data), `[credential "https://git.example.com"]`); n != 1 {
		t.Fatalf("host section appears %d times:\n%s", n, data)
	}
	if n := strings.Count(string(data), "git-credential-helper"); n != 1 {
		t.Fatalf("helper entry appears %d times:\n%s", n, data)
	}

	if _, removed := RemoveGitCredentialHelper("git.example.com"); !removed {
		t.Fatal("uninstall reported nothing removed")
	}
	data, _ = os.ReadFile(written)
	if strings.Contains(string(data), "git-credential-helper") {
		t.Fatalf("entry still present:\n%s", data)
	}
	if !strings.Contains(string(data), "helper = osxkeychain") {
		t.Fatalf("the person's other helper was dropped:\n%s", data)
	}
}

func TestInstallGitCredentialHelperCreatesTheSection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := InstallGitCredentialHelper("git.example.com", "/usr/local/bin/sprout")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "[credential \"https://git.example.com\"]\n\thelper = !") {
		t.Fatalf("section not created:\n%s", data)
	}
}

func TestAnswerGitCredentialUsesGitsUsernameWhenThePlatformNamesNone(t *testing.T) {
	isolate(t)
	if err := saveGitCredential(&GitCredential{Host: "git.example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := storeSecret(gitCredentialKey, "spt_git"); err != nil {
		t.Fatal(err)
	}
	user, pass, ok := AnswerGitCredential(ParseCredentialRequest(strings.NewReader("protocol=https\nhost=git.example.com\nusername=ada\n\n")))
	if !ok || user != "ada" || pass != "spt_git" {
		t.Fatalf("answer = %q %q %v", user, pass, ok)
	}
	user, _, ok = AnswerGitCredential(ParseCredentialRequest(strings.NewReader("protocol=https\nhost=git.example.com\n\n")))
	if !ok || user != "git" {
		t.Fatalf("answer without a username = %q %v", user, ok)
	}
}

func TestForgetGitCredentialLeavesNoStoreBehind(t *testing.T) {
	isolate(t)
	ForgetGitCredential()
	if _, _, ok := LoadGitCredential(); ok {
		t.Fatal("credential still loads after forgetting")
	}
}

func TestRemoveGitCredentialHelperReportsNothingWhenNoHelperLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(path, []byte("[credential \"https://git.example.com\"]\n\tuseHttpPath = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, removed := RemoveGitCredentialHelper("git.example.com"); removed {
		t.Fatal("reported a removal with no helper line")
	}
}
