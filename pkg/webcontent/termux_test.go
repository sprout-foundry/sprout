//go:build !js

package webcontent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsTermux_EnvVarSet(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "0.118.0")
	t.Setenv("PREFIX", "")
	assert.True(t, isTermux())
}

func TestIsTermux_TermuxPrefixSet(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "")
	t.Setenv("PREFIX", "/data/data/com.termux/files/usr")
	assert.True(t, isTermux())
}

func TestIsTermux_SecondaryUserPrefixSet(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "")
	t.Setenv("PREFIX", "/data/user/10/com.termux/files/usr")
	assert.True(t, isTermux())
}

func TestIsTermux_NotTermux(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "")
	t.Setenv("PREFIX", "/usr/local")
	assert.False(t, isTermux())
}

func TestTermuxBrowserBins_DerivedFromPrefix(t *testing.T) {
	t.Setenv("PREFIX", "/data/user/10/com.termux/files/usr")
	assert.Equal(t, []string{
		"/data/user/10/com.termux/files/usr/bin/chromium-browser",
		"/data/user/10/com.termux/files/usr/bin/chromium",
	}, termuxBrowserBins())
}

func TestTermuxBrowserBins_DefaultPrefix(t *testing.T) {
	t.Setenv("PREFIX", "")
	assert.Equal(t, []string{
		"/data/data/com.termux/files/usr/bin/chromium-browser",
		"/data/data/com.termux/files/usr/bin/chromium",
	}, termuxBrowserBins())
}

func TestSystemBrowserPaths_TermuxFirst(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "0.118.0")
	t.Setenv("PREFIX", "/data/data/com.termux/files/usr")
	paths := systemBrowserPaths()
	assert.Equal(t, "/data/data/com.termux/files/usr/bin/chromium-browser", paths[0])
	assert.Equal(t, "/data/data/com.termux/files/usr/bin/chromium", paths[1])
	// Playwright binaries (glibc builds) follow Termux ones — never first.
	for i, p := range paths {
		if i < 2 {
			continue
		}
		assert.NotContains(t, p, "/com.termux/")
	}
}

func TestSystemBrowserPaths_NonTermuxUnchanged(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "")
	t.Setenv("PREFIX", "/usr/local")
	paths := systemBrowserPaths()
	assert.Contains(t, paths, "/usr/bin/chromium")
	assert.NotContains(t, paths[0], "/com.termux/")
}

func TestIsTermux_SubstringFalsePositiveRejected(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "")
	t.Setenv("PREFIX", "/opt/x/com.termux/files/docs")
	assert.False(t, isTermux())
}
