//go:build !js

package cmd

// agent_login.go — the interactive login flow. This is the login-only entry
// point the ACP terminal-authentication flow invokes: it presents sprout's
// existing interactive provider selection and API-key setup and exits 0 on
// success. It never starts the ACP server, the REPL or the WebUI.
import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// runLoginFlow runs the interactive login flow and returns nil on success.
// It is the login step a terminal-authentication client launches: an
// interactive provider / API-key setup that ends by exiting 0. A
// non-interactive stdin is an error, not a silent no-op: the client relies on
// the exit status, so a flow that could not complete must fail loudly.
func runLoginFlow() error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("--login requires an interactive terminal (stdin is not a TTY)")
	}

	mgr, err := configuration.NewManagerSilent()
	if err != nil {
		return fmt.Errorf("failed to initialize configuration: %w", err)
	}

	clientType, err := mgr.SelectNewProvider()
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}

	displayName := configuration.GetProviderDisplayName(string(clientType))
	console.GlyphSuccess.Fprintln(os.Stdout, fmt.Sprintf("Logged in to %s", displayName))
	return nil
}
