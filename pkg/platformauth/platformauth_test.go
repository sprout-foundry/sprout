package platformauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/sprout-foundry/sprout/pkg/mcp"
	"github.com/sprout-foundry/sprout/pkg/runner"
)

// fakePlatform answers the CLI endpoints for one token.
func fakePlatform(t *testing.T, token string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authed := r.Header.Get("Authorization") == "Bearer "+token
		switch r.URL.Path {
		case "/cli/device":
			_, _ = w.Write([]byte(`{"device_code":"d","user_code":"CDFG-HJKM","verification_uri":"https://x/cli/link","interval":5,"expires_in":600}`))
		case "/runners/device/poll":
			_, _ = w.Write([]byte(`{"access_token":"` + token + `","account_email":"me@example.com"}`))
		case "/cli/whoami":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"user_id":"u1","email":"me@example.com","plan":"pro","mcp_allowed":true}`))
		case "/cli/logout":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"status":"revoked"}`))
		case "/cli/runners", "/cli/gpus":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var req LinkRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Name == "taken" {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"You already have a runner named \"taken\".","code":"runner_name_taken"}`))
				return
			}
			_, _ = w.Write([]byte(`{"runner_id":"r1","link_id":"l1","api_key":"key","account_email":"me@example.com"}`))
		case "/cli/credits":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"ledger":"v2","plan":"pro","allowance_granted":750,"allowance_remaining":500.25,"welcome_granted":100,"welcome_remaining":90,"welcome_expires_at":"2026-12-10T00:00:00Z","pack_remaining":42,"total_remaining":632.25,"refreshes_at":"2027-01-01T00:00:00Z","account_kind":"personal"}`))
		case "/internal/llm/v1/models":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"managed"},{"id":"managed-large"},{"id":""}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLoginFlowAndLinking(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	ctx := context.Background()
	anon := NewClient(srv.URL, "")
	start, err := anon.StartLogin(ctx, "mac", "darwin", "arm64")
	if err != nil || start.UserCode != "CDFG-HJKM" {
		t.Fatalf("start = %+v, %v", start, err)
	}
	granted, err := anon.PollLogin(ctx, start.DeviceCode)
	if err != nil || granted.AccessToken != "spt_tok" || granted.AccountEmail != "me@example.com" {
		t.Fatalf("granted = %+v, %v", granted, err)
	}

	signed := NewClient(srv.URL, granted.AccessToken)
	account, err := signed.WhoAmI(ctx)
	if err != nil || account.Email != "me@example.com" || account.Plan != "pro" || !account.MCPAllowed {
		t.Fatalf("whoami = %+v, %v", account, err)
	}
	if err := signed.Logout(ctx); err != nil {
		t.Fatalf("logout = %v", err)
	}
	if err := anon.Logout(ctx); err != nil {
		t.Fatalf("logout of a token the platform no longer accepts = %v, want nil", err)
	}
	if _, err := anon.WhoAmI(ctx); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("whoami without a token = %v, want ErrNotSignedIn", err)
	}
	linked, err := signed.LinkRunner(ctx, LinkRequest{Name: "mac"})
	if err != nil || linked.RunnerID != "r1" || linked.APIKey != "key" || linked.AccountEmail != "me@example.com" {
		t.Fatalf("link runner = %+v, %v", linked, err)
	}
	if _, err := signed.LinkGPU(ctx, LinkRequest{Name: "taken"}); err == nil || err.Error() != `You already have a runner named "taken".` {
		t.Fatalf("a refusal carries the platform's message; got %v", err)
	}
}

func TestPollLoginOutcomes(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusPreconditionRequired: runner.ErrAuthorizationPending,
		http.StatusTooManyRequests:      runner.ErrSlowDown,
		http.StatusForbidden:            runner.ErrAccessDenied,
		http.StatusGone:                 runner.ErrExpiredToken,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := NewClient(srv.URL, "").PollLogin(context.Background(), "d")
		srv.Close()
		if !errors.Is(err, want) {
			t.Errorf("%d: %v, want %v", status, err, want)
		}
	}
}

// writeLegacySignIn writes a sign-in the way a directory-scoped sprout
// would: marker and token both under the directory isolated-config mode
// points at.
func writeLegacySignIn(t *testing.T, legacyDir string, email string) {
	t.Helper()
	legacyPath := filepath.Join(legacyDir, "platform", "login.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(Login{PlatformURL: "https://app.example.com", Email: email}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := credentials.SetForDir(legacyDir, credentialKey, "spt_legacy"); err != nil {
		t.Fatalf("seeding legacy token: %v", err)
	}
	if err := credentials.SetForDir(legacyDir, mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader), "Bearer spt_legacy"); err != nil {
		t.Fatalf("seeding legacy MCP token: %v", err)
	}
}

// TestAdoptedLegacySignIn_LoadsGlobally pins the migration: a sign-in
// stored under the project-folder directory (the directory-scoped layout
// before the sign-in moved to the user-scoped global config dir) is read
// through Load() and lands in the global scope — marker, sign-in token and
// the MCP token the sign-in also saved.
func TestAdoptedLegacySignIn_LoadsGlobally(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	repo := t.TempDir()
	legacyDir := filepath.Join(repo, ".sprout")
	globalDir := filepath.Join(home, ".config", "sprout")
	t.Setenv("SPROUT_CONFIG", legacyDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	// GlobalConfigDir reads SPROUT_CONFIG_DIR before HOME; a developer
	// shell with it set must not leak into the test.
	t.Setenv("SPROUT_CONFIG_DIR", "")
	credentials.ResetStorageBackend()
	t.Cleanup(credentials.ResetStorageBackend)

	writeLegacySignIn(t, legacyDir, "me@example.com")

	// A signed-in CLI must read the sign-in from the global scope.
	l, token, ok := Load()
	if !ok {
		t.Fatalf("Load() = ok=false, wants the adopted sign-in")
	}
	if token != "spt_legacy" || l.Email != "me@example.com" || l.PlatformURL != "https://app.example.com" {
		t.Fatalf("Load() = %+v token=%q", l, token)
	}

	// The marker now lives in the global config dir, not the project folder.
	if _, err := os.Stat(filepath.Join(globalDir, "platform", "login.json")); err != nil {
		t.Errorf("global marker missing: %v", err)
	}

	// The tokens moved out of the project folder's store and into the global one.
	if _, err := os.Stat(filepath.Join(legacyDir, "platform", "login.json")); !os.IsNotExist(err) {
		t.Errorf("legacy marker survived adoption (err=%v)", err)
	}
	legacyStore, err := credentials.LoadStoreFromDir(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if legacyStore[credentialKey] != "" || legacyStore[mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader)] != "" {
		t.Errorf("legacy store still holds tokens: %v", legacyStore)
	}
	globalStore, err := credentials.LoadStoreFromDir(globalDir)
	if err != nil {
		t.Fatal(err)
	}
	if globalStore[credentialKey] != "spt_legacy" {
		t.Errorf("global sign-in token = %q, want spt_legacy", globalStore[credentialKey])
	}
	if globalStore[mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader)] != "Bearer spt_legacy" {
		t.Errorf("global MCP token = %q, want Bearer spt_legacy", globalStore[mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader)])
	}
}

// TestSave_LandsInGlobalDirOutsideTheProjectFolder pins the re-registration
// half of the fix: with an isolated project-folder config, Save() writes the
// marker and token to the user's global config dir and leaves the project
// folder's store empty.
func TestSave_LandsInGlobalDirOutsideTheProjectFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	repo := t.TempDir()
	legacyDir := filepath.Join(repo, ".sprout")
	globalDir := filepath.Join(home, ".config", "sprout")
	t.Setenv("SPROUT_CONFIG", legacyDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	// GlobalConfigDir reads SPROUT_CONFIG_DIR before HOME; a developer
	// shell with it set must not leak into the test.
	t.Setenv("SPROUT_CONFIG_DIR", "")
	credentials.ResetStorageBackend()
	t.Cleanup(credentials.ResetStorageBackend)

	if _, err := Save(&Login{PlatformURL: "https://app.example.com", Email: "me@example.com"}, "spt_new"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(globalDir, "platform", "login.json")); err != nil {
		t.Errorf("global marker missing: %v", err)
	}
	globalStore, err := credentials.LoadStoreFromDir(globalDir)
	if err != nil {
		t.Fatal(err)
	}
	if globalStore[credentialKey] != "spt_new" {
		t.Errorf("global token = %q, want spt_new", globalStore[credentialKey])
	}
	legacyStore, err := credentials.LoadStoreFromDir(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if legacyStore[credentialKey] != "" {
		t.Errorf("project folder store holds the token: %v", legacyStore[credentialKey])
	}

	// And Load() sees it, through the same user-scoped read path.
	l, token, ok := Load()
	if !ok || token != "spt_new" || l.Email != "me@example.com" {
		t.Fatalf("Load() = %+v token=%q ok=%v", l, token, ok)
	}
}

func TestSaveLoadRemove(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	if _, _, ok := Load(); ok {
		t.Fatal("signed in before login")
	}
	if _, err := Save(&Login{PlatformURL: "https://app.example.com/", Email: "me@example.com"}, "spt_tok"); err != nil {
		t.Fatal(err)
	}
	l, token, ok := SignedInTo("https://app.example.com")
	if !ok || token != "spt_tok" || l.Email != "me@example.com" {
		t.Fatalf("loaded = %+v %q %v", l, token, ok)
	}
	if _, _, ok := SignedInTo("https://other.example.com"); ok {
		t.Fatal("a sign-in to one platform must not apply to another")
	}
	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := Load(); ok {
		t.Fatal("still signed in after Remove")
	}
}

// TestCreditsReturnsParsedAllocation pins the account's credit position
// read back from the platform's /cli/credits endpoint.
func TestCreditsReturnsParsedAllocation(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	c := NewClient(srv.URL, "spt_tok")
	credits, err := c.Credits(context.Background())
	if err != nil {
		t.Fatalf("Credits: %v", err)
	}
	if credits.Plan != "pro" || credits.Ledger != "v2" {
		t.Errorf("plan=%q ledger=%q, want pro/v2", credits.Plan, credits.Ledger)
	}
	if credits.AllowanceRemaining != 500.25 || credits.WelcomeRemaining != 90 || credits.PackRemaining != 42 {
		t.Errorf("allowance=%v welcome=%v pack=%v", credits.AllowanceRemaining, credits.WelcomeRemaining, credits.PackRemaining)
	}
	if credits.TotalRemaining != 632.25 {
		t.Errorf("total=%v, want 632.25", credits.TotalRemaining)
	}
	if credits.WelcomeExpiresAt == nil || *credits.WelcomeExpiresAt != "2026-12-10T00:00:00Z" {
		t.Errorf("welcome_expires_at=%v, want the stamp", credits.WelcomeExpiresAt)
	}
	if credits.RefreshesAt == nil || *credits.RefreshesAt != "2027-01-01T00:00:00Z" {
		t.Errorf("refreshes_at=%v, want the stamp", credits.RefreshesAt)
	}
	if credits.AccountKind != "personal" {
		t.Errorf("account_kind=%q, want personal", credits.AccountKind)
	}
}

// TestCreditsUnauthorized pins the 401 path: a refused token is ErrNotSignedIn
// (the CLI then prompts for a re-login instead of a generic parse error).
func TestCreditsUnauthorized(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	c := NewClient(srv.URL, "spt_wrong")
	_, err := c.Credits(context.Background())
	if !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Credits error = %v, want ErrNotSignedIn", err)
	}
}

// TestCreditsGenericError pins that a non-200, non-401 status surfaces a
// message rather than a nil-value render.
func TestCreditsGenericError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	_, err := NewClient(srv.URL, "spt_tok").Credits(context.Background())
	if err == nil || errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Credits error = %v, want a generic 500 error", err)
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %q, want it to name the status", err.Error())
	}
}

// TestModelsReturnsManagedModelIDs pins the models listing and its empty-id
// filtering (a blank entry is skipped, never rendered as a model).
func TestModelsReturnsManagedModelIDs(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	ids, err := NewClient(srv.URL, "spt_tok").Models(context.Background())
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(ids) != 2 || ids[0] != "managed" || ids[1] != "managed-large" {
		t.Errorf("ids = %v, want [managed managed-large]", ids)
	}
}

// TestModelsUnauthorized pins the 401 path.
func TestModelsUnauthorized(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	_, err := NewClient(srv.URL, "spt_wrong").Models(context.Background())
	if !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("Models error = %v, want ErrNotSignedIn", err)
	}
}

// TestLoadPlatformClientUnsigned pins that a CLI with no sign-in gets
// ErrNotSignedIn rather than a half-built client.
func TestLoadPlatformClientUnsigned(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	_, _, err := LoadPlatformClient()
	if !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("LoadPlatformClient error = %v, want ErrNotSignedIn", err)
	}
}

// TestLoadPlatformClientSignedIn pins that a saved sign-in resolves to a
// client bound to the saved URL and token.
func TestLoadPlatformClientSignedIn(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	srv := fakePlatform(t, "spt_tok")
	if _, err := Save(&Login{PlatformURL: srv.URL, Email: "me@example.com"}, "spt_tok"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	client, login, err := LoadPlatformClient()
	if err != nil {
		t.Fatalf("LoadPlatformClient: %v", err)
	}
	if login == nil || login.PlatformURL != srv.URL {
		t.Fatalf("login = %+v, want a login bound to %s", login, srv.URL)
	}
	if client == nil || client.Token != "spt_tok" {
		t.Fatalf("client = %+v, want the saved token", client)
	}
	credits, err := client.Credits(context.Background())
	if err != nil {
		t.Fatalf("Credits through the resolved client: %v", err)
	}
	if credits.Plan != "pro" {
		t.Errorf("plan = %q, want pro", credits.Plan)
	}
}

// TestAdoptLegacySignIn_GlobalMarkerPresent pins the marker-exists branch:
// when the marker already lives globally but a stale legacy marker and store
// remain in the project folder, Load() must drop the stale legacy marker and
// scrub the legacy copies of the sign-in/MCP tokens so a later Remove()
// cannot resurrect them.
func TestAdoptLegacySignIn_GlobalMarkerPresent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	repo := t.TempDir()
	legacyDir := filepath.Join(repo, ".sprout")
	globalDir := filepath.Join(home, ".config", "sprout")
	t.Setenv("SPROUT_CONFIG", legacyDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	credentials.ResetStorageBackend()
	t.Cleanup(credentials.ResetStorageBackend)

	// Global sign-in in place.
	if _, err := Save(&Login{PlatformURL: "https://app.example.com", Email: "me@example.com"}, "spt_global"); err != nil {
		t.Fatal(err)
	}
	// A stale legacy marker + store — as if the pre-fix login was written
	// after the global one.
	writeLegacySignIn(t, legacyDir, "me@example.com")

	l, token, ok := Load()
	if !ok {
		t.Fatalf("Load() = ok=false, want the adopted sign-in")
	}
	if l.Email != "me@example.com" || token != "spt_global" {
		t.Fatalf("Load() = %+v token=%q, want the global sign-in", l, token)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, "platform", "login.json")); !os.IsNotExist(err) {
		t.Errorf("legacy marker survived (err=%v)", err)
	}
	legacyStore, err := credentials.LoadStoreFromDir(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if legacyStore[credentialKey] != "" || legacyStore[mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader)] != "" {
		t.Errorf("legacy store still holds tokens: %v", legacyStore)
	}
	// The global scope still holds the fresh token and marker.
	if _, err := os.Stat(filepath.Join(globalDir, "platform", "login.json")); err != nil {
		t.Errorf("global marker missing: %v", err)
	}
	globalStore, err := credentials.LoadStoreFromDir(globalDir)
	if err != nil {
		t.Fatal(err)
	}
	if globalStore[credentialKey] != "spt_global" {
		t.Errorf("global sign-in token = %q, want spt_global", globalStore[credentialKey])
	}
}
