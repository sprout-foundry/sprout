//go:build !js

package webcontent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testManager(t *testing.T) (*ProfileManager, string) {
	t.Helper()
	root := t.TempDir()
	return NewProfileManager(filepath.Join(root, "browser-profiles")), root
}

func TestProfileManagerCreate(t *testing.T) {
	mgr, root := testManager(t)
	info, err := mgr.Create("work", []string{"example.com", "docs.example.com"})
	require.NoError(t, err)
	assert.Equal(t, "work", info.Name)
	assert.Equal(t, []string{"example.com", "docs.example.com"}, info.Scope)
	assert.False(t, info.Running)

	// metadata file written with 0600 perms; directory with 0700
	configPath := filepath.Join(root, "browser-profiles", "work", "sprout-profile.json")
	fi, err := os.Stat(configPath)
	require.NoError(t, err)
	assert.Equal(t, 0o600, int(fi.Mode().Perm()))

	dir, err := os.Stat(filepath.Join(root, "browser-profiles", "work"))
	require.NoError(t, err)
	assert.Equal(t, 0o700, int(dir.Mode().Perm()))
}

func TestProfileManagerCreateInvalidName(t *testing.T) {
	mgr, _ := testManager(t)
	_, err := mgr.Create("../escape", []string{"example.com"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")
}

func TestProfileManagerCreateInvalidScope(t *testing.T) {
	mgr, _ := testManager(t)
	_, err := mgr.Create("work", []string{"http://example.com"})
	assert.Error(t, err)

	_, err = mgr.Create("work", []string{})
	assert.Error(t, err)
}

func TestProfileManagerCreateDuplicate(t *testing.T) {
	mgr, _ := testManager(t)
	_, err := mgr.Create("work", []string{"example.com"})
	require.NoError(t, err)
	_, err = mgr.Create("work", []string{"example.com"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestProfileManagerList(t *testing.T) {
	mgr, _ := testManager(t)
	_, err := mgr.Create("work", []string{"example.com"})
	require.NoError(t, err)
	_, err = mgr.Create("personal", []string{"negative.com"})
	require.NoError(t, err)

	infos := mgr.List()
	names := []string{}
	for _, info := range infos {
		names = append(names, info.Name)
		assert.False(t, info.Running)
	}
	assert.ElementsMatch(t, []string{"work", "personal"}, names)
	for _, info := range infos {
		if info.Name == "work" {
			assert.Equal(t, []string{"example.com"}, info.Scope)
		}
	}
}

func TestProfileManagerCloseIdempotent(t *testing.T) {
	mgr, _ := testManager(t)
	// unknown / never-opened profiles close without error (idempotent)
	assert.NoError(t, mgr.Close("nonexistent"))

	_, err := mgr.Create("work", []string{"example.com"})
	require.NoError(t, err)
	// created but never opened: still closes without error
	assert.NoError(t, mgr.Close("work"))
}

func TestProfileManagerConfigParse(t *testing.T) {
	mgr, root := testManager(t)
	_, err := mgr.Create("work", []string{"example.com"})
	require.NoError(t, err)

	// a deliberately corrupted metadata file is reported, not trusted
	configPath := filepath.Join(root, "browser-profiles", "work", "sprout-profile.json")
	require.NoError(t, os.WriteFile(configPath, []byte("not json"), 0o600))
	_, err = mgr.readConfig("work")
	assert.Error(t, err)
}

// Environment sanity: the temp dir root is inside the test sandbox.
func TestProfilesStayOutsideRepo(t *testing.T) {
	_, root := testManager(t)
	assert.NotContains(t, root, ".sprout")
	assert.False(t, strings.HasSuffix(root, "pkg/webcontent"))
}

func TestProfileManagerCloseWithLivePidIsBounded(t *testing.T) {
	// A live instance with an unknown/dead pid (e.g. a process we lost) must
	// not stall Close: the bounded wait must return, not hang.
	mgr, _ := testManager(t)
	mgr.mu.Lock()
	mgr.instances["work"] = &ProfileInstance{Name: "work", Dir: t.TempDir(), pid: 0}
	mgr.mu.Unlock()
	assert.NoError(t, mgr.Close("work"))
}
