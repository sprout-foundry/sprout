package starters

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/startermanifest"
	"github.com/sprout-foundry/sprout/pkg/starterstore"
)

// staticSiteVersion is the version the static-site tree declares; the
// assertions below must agree with
// pkg/starters/data/static-site/starter.json.
const staticSiteVersion = "1.2.1"

// staticSiteProjectFiles are the project files (relative to the
// destination) a static-site instantiation must produce: the Astro source
// tree, the quality config, the README, the pinned lockfile. The exact count is not pinned (the tree grows),
// but every file the item names is asserted present.
var staticSiteProjectFiles = []string{
	"package.json",
	"package-lock.json",
	"astro.config.mjs",
	"tsconfig.json",
	"eslint.config.mjs",
	".prettierrc.json",
	".gitignore",
	".gitattributes",
	"README.md",
	"AGENTS.md",
	filepath.Join("public", "favicon.svg"),
	filepath.Join("public", "404.html"),
	filepath.Join("src", "config.ts"),
	filepath.Join("src", "layouts", "BaseLayout.astro"),
	filepath.Join("src", "components", "ContactForm.astro"),
	filepath.Join("src", "pages", "index.astro"),
	filepath.Join("src", "pages", "about.astro"),
	filepath.Join("src", "styles", "global.css"),
	filepath.Join("test", "home.test.ts"),
}

// TestInstantiateStaticSiteIntoEmptyDirectory proves the static-site
// starter instantiates into an empty directory: every project file the
// item names lands on disk byte-for-byte from the embedded tree, the
// descriptor is not copied verbatim, and the manifest loads back through
// the store with the declared commands, port, routes, build output and
// deploy target. It runs no npm step: the tree is validated as data.
func TestInstantiateStaticSiteIntoEmptyDirectory(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "site")

	require.NoError(t, Instantiate("static-site", dest))

	for _, rel := range staticSiteProjectFiles {
		data, err := os.ReadFile(filepath.Join(dest, rel))
		require.NoErrorf(t, err, "missing %s in the instantiated project", rel)
		want, err := fs.ReadFile(dataFS, dataRoot+"/static-site/"+filepath.ToSlash(rel))
		require.NoError(t, err)
		assert.Equal(t, want, data, "copied content must match the embedded tree (%s)", rel)
	}

	// The descriptor is never copied verbatim: its validated form becomes
	// .sprout/starter.json instead.
	_, err := os.Stat(filepath.Join(dest, DescriptorName))
	assert.True(t, os.IsNotExist(err), "the top-level descriptor must not be copied into the project")

	m, err := starterstore.LoadStarterManifest(dest)
	require.NoError(t, err, "the written manifest must load through pkg/starterstore")
	assert.Equal(t, "static-site", m.Starter.ID)
	assert.Equal(t, staticSiteVersion, m.Starter.Version)
	assert.Equal(t, "npm run build", m.Build)
	assert.Equal(t, "npm test", m.Test)
	assert.Equal(t, "npm run dev", m.Dev)
	assert.Equal(t, 4321, m.DevPort)
	assert.Contains(t, m.Routes, "/")
	assert.Contains(t, m.Routes, "/about/")
	assert.Equal(t, "dist", m.BuildOutput)
	assert.Equal(t, startermanifest.DeployTargetPages, m.DeployTarget)

}

// TestStaticSiteManifestValidates pins the embedded descriptor against the
// manifest schema directly (validation runs on the written
// .sprout/starter.json through the store in the instantiation test above).
func TestStaticSiteManifestValidates(t *testing.T) {
	raw, err := fs.ReadFile(dataFS, dataRoot+"/static-site/"+DescriptorName)
	require.NoError(t, err)

	m, err := startermanifest.ValidateJSON(raw)
	require.NoError(t, err, "the static-site descriptor must satisfy the manifest schema")
	assert.Equal(t, "static-site", m.Starter.ID)
	assert.Equal(t, staticSiteVersion, m.Starter.Version)
	assert.Equal(t, "dist", m.BuildOutput)
	assert.Equal(t, startermanifest.DeployTargetPages, m.DeployTarget)
	assert.NotEmpty(t, m.Routes)
}

// TestStaticSiteLockfileMatchesPackageJSON pins the committed lockfile: it
// is valid npm lockfile JSON whose root package entry names the same
// pinned direct dependencies as package.json, so `npm ci` installs exactly
// what the starter declares. The check is pure data — it runs no npm step.
func TestStaticSiteLockfileMatchesPackageJSON(t *testing.T) {
	pkgRaw, err := fs.ReadFile(dataFS, dataRoot+"/static-site/package.json")
	require.NoError(t, err)
	lockRaw, err := fs.ReadFile(dataFS, dataRoot+"/static-site/package-lock.json")
	require.NoError(t, err)

	type depMap = map[string]string
	type packageJSON struct {
		Dependencies    depMap `json:"dependencies"`
		DevDependencies depMap `json:"devDependencies"`
	}
	type lockEntry struct {
		Version         string `json:"version"`
		Dependencies    depMap `json:"dependencies"`
		DevDependencies depMap `json:"devDependencies"`
	}
	var pkg packageJSON
	require.NoError(t, json.Unmarshal(pkgRaw, &pkg), "package.json must be valid JSON")

	var lock struct {
		LockfileVersion int                  `json:"lockfileVersion"`
		Packages        map[string]lockEntry `json:"packages"`
	}
	require.NoError(t, json.Unmarshal(lockRaw, &lock), "package-lock.json must be valid JSON")
	require.GreaterOrEqual(t, lock.LockfileVersion, 2, "a committed npm lockfile must be lockfileVersion 2 or newer (lockfileVersion 1 has no packages map)")

	root, ok := lock.Packages[""]
	require.True(t, ok, "the lockfile must carry a root package entry (\"\")")
	assert.Equal(t, pkg.Dependencies, root.Dependencies, "lockfile root dependencies must match package.json")
	assert.Equal(t, pkg.DevDependencies, root.DevDependencies, "lockfile root devDependencies must match package.json")

	// Every direct dependency must resolve to its pinned version in the
	// lockfile tree, so the pins are real and not just declared.
	for name, version := range pkg.Dependencies {
		entry, ok := lock.Packages["node_modules/"+name]
		require.Truef(t, ok, "dependency %s must have a lockfile entry", name)
		assert.Equal(t, version, entry.Version, "dependency %s must resolve to its pinned version", name)
	}
	for name, version := range pkg.DevDependencies {
		entry, ok := lock.Packages["node_modules/"+name]
		require.Truef(t, ok, "devDependency %s must have a lockfile entry", name)
		assert.Equal(t, version, entry.Version, "devDependency %s must resolve to its pinned version", name)
	}

	// postcss-selector-parser is transitive (not a direct dependency); the
	// package.json overrides floor must hold for every resolved entry,
	// top-level and nested alike.
	foundSelectorParser := false
	for path, entry := range lock.Packages {
		if !isPostcssSelectorParserEntry(path) {
			continue
		}
		foundSelectorParser = true
		assert.GreaterOrEqualf(t, compareSemver(entry.Version, "7.1.8"), 0,
			"postcss-selector-parser at %s must be >= 7.1.8, got %s", path, entry.Version)
	}
	require.True(t, foundSelectorParser, "lockfile must resolve postcss-selector-parser")

	// minimatch is transitive (via @eslint/config-array); the overrides
	// floor must hold for every resolved entry, top-level and nested alike.
	foundMinimatch := false
	for path, entry := range lock.Packages {
		if !isMinimatchEntry(path) {
			continue
		}
		foundMinimatch = true
		assert.GreaterOrEqualf(t, compareSemver(entry.Version, "11.0.25"), 0,
			"minimatch at %s must be >= 11.0.25, got %s", path, entry.Version)
	}
	require.True(t, foundMinimatch, "lockfile must resolve minimatch")
}

// isMinimatchEntry reports whether a lockfile packages path is a minimatch
// entry (top-level or nested under node_modules).
func isMinimatchEntry(path string) bool {
	const name = "node_modules/minimatch"
	return path == name || filepath.Base(path) == name
}

// isPostcssSelectorParserEntry reports whether a lockfile packages path is a
// postcss-selector-parser entry (top-level or nested under node_modules).
func isPostcssSelectorParserEntry(path string) bool {
	const name = "node_modules/postcss-selector-parser"
	return path == name || filepath.Base(path) == name
}

// compareSemver compares dotted numeric versions, returning -1, 0 or 1.
func compareSemver(a, b string) int {
	pa, pb := splitSemver(a), splitSemver(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var av, bv int
		if i < len(pa) {
			av = pa[i]
		}
		if i < len(pb) {
			bv = pb[i]
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

func splitSemver(v string) []int {
	var out []int
	for _, part := range splitOnDot(v) {
		n := 0
		for _, c := range part {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}

func splitOnDot(s string) []string {
	var parts []string
	start := 0
	for i, c := range s {
		if c == '.' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// TestStaticSiteIsUserFacing pins the catalogue split: the static-site
// starter is user-facing (present in ListForUsers), while the test-only
// fixture stays withheld.
func TestStaticSiteIsUserFacing(t *testing.T) {
	visible, err := ListForUsers()
	require.NoError(t, err)

	byID := make(map[string]Starter, len(visible))
	for _, s := range visible {
		byID[s.ID] = s
	}
	s, ok := byID["static-site"]
	require.True(t, ok, "static-site must be a user-facing starter")
	assert.Equal(t, staticSiteVersion, s.Version)
	assert.NotContains(t, byID, "fixture", "the test-only fixture must stay withheld from the chooser")

	v, err := Version("static-site")
	require.NoError(t, err)
	assert.Equal(t, staticSiteVersion, v)
}
