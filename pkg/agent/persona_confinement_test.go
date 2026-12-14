package agent

import (
	"testing"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfinedPersonaBrowserProfileRefused(t *testing.T) {
	// The persona confinement rules apply to confined personas. Even if a
	// confined persona names browser_profile in allowed_tools, the browser_profile
	// branch must still refuse it — sign-in-capable profiles are never available.
	persona := &configuration.SubagentType{
		ID:         "stub-confined",
		WritePaths: []string{"."},
		AllowedTools: []string{
			"browser_profile",
			"read_file",
		},
	}
	err := confinementViolation(persona, t.TempDir(), "browser_profile", map[string]any{}, nil)
	require.Error(t, err)
	assert.True(t, agenterrors.IsPermission(err), "confined persona must be refused browser_profile even when allowed")
}
