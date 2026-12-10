package platformauth

import (
	"path/filepath"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// storedCredentialStore reads the global file store — the scope the
// sign-in MCP token lives in.
func storedCredentialStore(t *testing.T) (credentials.Store, error) {
	t.Helper()
	dir, err := configuration.GlobalConfigDir()
	if err != nil {
		return nil, err
	}
	return credentials.LoadStoreFromDir(dir)
}

// isolate points the config dir and the credential store at a temp dir.
func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SPROUT_CONFIG", filepath.Join(home, ".sprout"))
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	// The global config dir also honors XDG_CONFIG_HOME / SPROUT_CONFIG_DIR;
	// clear both so a developer shell (or a CI runner with XDG_CONFIG_HOME
	// set) cannot leak the real global store into the sign-in tests.
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	credentials.ResetStorageBackend()
	t.Cleanup(credentials.ResetStorageBackend)
}

func TestConfigureMCP_AddsThePlatformServerWithTheTokenInTheStore(t *testing.T) {
	isolate(t)
	// An auto-discovered server is not written to the file by the sign-in.
	t.Setenv("GITHUB_PERSONAL_ACCESS_TOKEN", "ghp_test")
	if err := ConfigureMCP("https://app.example.com/", "spt_first"); err != nil {
		t.Fatal(err)
	}
	// Signing in again rotates the token in place.
	if err := ConfigureMCP("https://app.example.com", "spt_second"); err != nil {
		t.Fatal(err)
	}
	cfg, err := mcp.LoadGlobalMCPConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("the file holds servers the person did not add: %v", cfg.Servers)
	}
	server, ok := cfg.Servers[MCPServerName]
	if !ok {
		t.Fatalf("no %q server in %v", MCPServerName, cfg.Servers)
	}
	if server.Type != "http" || server.URL != "https://app.example.com/mcp" || !server.AutoStart || !cfg.Enabled {
		t.Fatalf("server = %+v, enabled = %v", server, cfg.Enabled)
	}
	header := server.Headers["Authorization"]
	if !mcp.IsSecretRef(header) {
		t.Fatalf("the config holds the token itself: %q", header)
	}
	globalStore, err := storedCredentialStore(t)
	if err != nil {
		t.Fatal(err)
	}
	stored := globalStore[mcp.HeaderCredentialKey(MCPServerName, "Authorization")]
	if stored != "Bearer spt_second" {
		t.Fatalf("stored = %q", stored)
	}

	removed, err := RemoveMCP()
	if err != nil || !removed {
		t.Fatalf("RemoveMCP = %v, %v", removed, err)
	}
	cfg, _ = mcp.LoadGlobalMCPConfigFile()
	if _, ok := cfg.Servers[MCPServerName]; ok {
		t.Fatal("the server is still configured after RemoveMCP")
	}
	globalStore, err = storedCredentialStore(t)
	if err != nil {
		t.Fatal(err)
	}
	if stored := globalStore[mcp.HeaderCredentialKey(MCPServerName, "Authorization")]; stored != "" {
		t.Fatalf("the credential survived RemoveMCP: %q", stored)
	}
	if removed, err := RemoveMCP(); err != nil || removed {
		t.Fatalf("second RemoveMCP = %v, %v", removed, err)
	}
}
