package platformauth

// The git credential helper: `sprout login --git` mints a git-scoped token on
// the platform and keeps it beside the sign-in, and `sprout
// git-credential-helper` answers git's credential request for the platform's
// git host with that token — so a clone or push over the platform's git
// endpoint asks for no password.
//
// The helper is git's credential protocol (gitcredentials(7)): a request on
// stdin (protocol, host, path, username, …) and an answer on stdout
// (username, password). It answers only for the platform's git host and only
// when the machine is signed in with git access; anything else gets an empty
// answer, so git falls back to its own prompt.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// gitCredentialKey names the git token in sprout's credential store.
const gitCredentialKey = "sprout-platform-git" //nolint:gosec // G101: a credential-store entry *name*, not a credential value

// GitCredential is the git sign-in kept on this machine: the platform's git
// host, the username git sends (the account's handle) and the token.
type GitCredential struct {
	Host     string `json:"host"`
	Username string `json:"username"`
}

// ErrGitNotEnabled is the platform's answer when the deployment serves no git
// host.
var ErrGitNotEnabled = errors.New("this platform does not serve a git host")

// GitToken asks the platform for a git-scoped token for the signed-in account
// and keeps it with the sign-in. It answers the host and username the helper
// sends.
func GitToken(ctx context.Context, platform, token string) (*GitCredential, error) {
	status, data, err := NewClient(platform, token).doRaw(ctx, http.MethodPost, "/cli/git-token", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Username    string `json:"username"`
		Host        string `json:"host"`
		Error       string `json:"error"`
		Code        string `json:"code"`
	}
	_ = json.Unmarshal(data, &out)
	switch {
	case status == http.StatusConflict && out.Code == "git_not_available":
		return nil, ErrGitNotEnabled
	case status != http.StatusCreated:
		if out.Error != "" {
			return nil, errors.New(out.Error)
		}
		return nil, fmt.Errorf("git sign-in: platform returned %d", status)
	}
	if out.AccessToken == "" || out.Host == "" {
		return nil, errors.New("git sign-in: the platform answered no token")
	}
	if err := storeSecret(gitCredentialKey, out.AccessToken); err != nil {
		return nil, fmt.Errorf("storing the git token: %w", err)
	}
	cred := &GitCredential{Host: out.Host, Username: out.Username}
	if err := saveGitCredential(cred); err != nil {
		return nil, err
	}
	return cred, nil
}

// LoadGitCredential reads the git sign-in kept on this machine.
func LoadGitCredential() (*GitCredential, string, bool) {
	path, err := gitCredentialPath()
	if err != nil {
		return nil, "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", false
	}
	var c GitCredential
	if json.Unmarshal(data, &c) != nil || c.Host == "" {
		return nil, "", false
	}
	token, err := loadSecret(gitCredentialKey)
	if err != nil || token == "" {
		return nil, "", false
	}
	return &c, token, true
}

// ForgetGitCredential removes the git sign-in and its token.
func ForgetGitCredential() {
	if path, err := gitCredentialPath(); err == nil {
		_ = os.Remove(path)
	}
	_ = storeSecret(gitCredentialKey, "")
	if !activeBackendIsKeyring() {
		if dir, err := signInDir(); err == nil {
			_ = credentials.AtomicModifyForDir(dir, func(s credentials.Store) error {
				delete(s, gitCredentialKey)
				return nil
			})
		}
	}
}

func gitCredentialPath() (string, error) {
	base, err := configuration.GlobalConfigDir()
	if err != nil {
		return "", fmt.Errorf("locating config dir: %w", err)
	}
	return filepath.Join(base, "platform", "git-credential.json"), nil
}

func saveGitCredential(c *GitCredential) error {
	path, err := gitCredentialPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating platform dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// CredentialRequest is git's credential request: the fields it sends on stdin.
type CredentialRequest map[string]string

// ParseCredentialRequest reads git's request (key=value lines, blank line
// ends it).
func ParseCredentialRequest(r io.Reader) CredentialRequest {
	req := CredentialRequest{}
	data, _ := io.ReadAll(io.LimitReader(r, 64<<10))
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			req[k] = v
		}
	}
	return req
}

// AnswerGitCredential answers git's request: the username and password for the
// platform's git host, or nothing when the request is for another host or the
// machine has no git sign-in.
func AnswerGitCredential(req CredentialRequest) (username, password string, ok bool) {
	if req["protocol"] != "https" {
		return "", "", false
	}
	cred, token, found := LoadGitCredential()
	if !found {
		return "", "", false
	}
	if !strings.EqualFold(req["host"], cred.Host) {
		return "", "", false
	}
	username = cred.Username
	if u := req["username"]; u != "" && !strings.EqualFold(u, username) {
		// git asked for a specific account this machine is not signed in as.
		return "", "", false
	}
	if username == "" {
		username = "git"
	}
	return username, token, true
}

// WriteCredentialAnswer writes the answer in git's format.
func WriteCredentialAnswer(w io.Writer, username, password string) {
	_, _ = fmt.Fprintf(w, "username=%s\npassword=%s\n", username, password)
}

// InstallGitCredentialHelper points git's global credential.helper at sprout
// for the platform's git host, and only that host: a scoped helper entry
// (credential.<url>.helper) leaves every other host's credentials to whatever
// the person already uses. It answers the file it changed.
func InstallGitCredentialHelper(host, sproutPath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, ".gitconfig")
	data, _ := os.ReadFile(path)
	text := string(data)
	key := "credential.https://" + host + ".helper"
	line := "\t" + key + " = !" + shellQuote(sproutPath) + " git-credential-helper"
	if hasGitConfigKey(text, key) {
		text = replaceGitConfigKey(text, key, line)
	} else {
		text = appendToGitConfig(text, line)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}
	return path, nil
}

// RemoveGitCredentialHelper drops sprout's helper entry for the host.
func RemoveGitCredentialHelper(host string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	path := filepath.Join(home, ".gitconfig")
	data, err := os.ReadFile(path)
	if err != nil {
		return path, false
	}
	key := "credential.https://" + host + ".helper"
	if !hasGitConfigKey(string(data), key) {
		return path, false
	}
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.TrimSpace(strings.SplitN(strings.TrimSpace(l), "=", 2)[0]) == key {
			continue
		}
		out = append(out, l)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return path, false
	}
	return path, true
}

// shellQuote quotes a path for git's `!` command form (sh).
func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func hasGitConfigKey(text, key string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(strings.SplitN(strings.TrimSpace(l), "=", 2)[0]) == key {
			return true
		}
	}
	return false
}

func replaceGitConfigKey(text, key, line string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimSpace(strings.SplitN(strings.TrimSpace(l), "=", 2)[0]) == key {
			lines[i] = line
		}
	}
	return strings.Join(lines, "\n")
}

// appendToGitConfig adds the line under [credential] (creating the section
// when it is absent).
func appendToGitConfig(text, line string) string {
	if !strings.HasSuffix(text, "\n") && text != "" {
		text += "\n"
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "[credential]" {
			out := append([]string{}, lines[:i+1]...)
			out = append(out, line)
			out = append(out, lines[i+1:]...)
			return strings.Join(out, "\n")
		}
	}
	return text + "[credential]\n" + line + "\n"
}
