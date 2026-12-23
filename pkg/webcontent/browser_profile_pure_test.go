package webcontent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateProfileName(t *testing.T) {
	valid := []string{"work", "a1", "a.b-c_d", "x", "profile-123", "test.profile_name"}
	for _, name := range valid {
		assert.NoError(t, ValidateProfileName(name), "expected %q to be valid", name)
	}
	invalid := []string{
		"",           // empty
		".hidden",    // starts with a dot (hidden)
		"_under",     // starts with underscore
		"-dash",      // starts with a dash
		"with space", // spaces
		"../escape",  // path traversal
		"a/b",        // slashes
		"a\\b",       // backslashes
		"a b",        // space
		"emoji-🐻",    // non-ASCII
		"this-name-is-so-long-that-it-exceeds-sixty-three-characters-end-a", // too long
	}
	for _, name := range invalid {
		assert.Error(t, ValidateProfileName(name), "expected %q to be invalid", name)
	}
}

func TestNormalizeScopeEntry(t *testing.T) {
	// (a) plain domains normalize
	host, err := normalizeScopeEntry("Example.COM")
	require.NoError(t, err)
	assert.Equal(t, "example.com", host)

	// (b) subdomains are kept as scope entries
	host, err = normalizeScopeEntry("docs.example.com")
	require.NoError(t, err)
	assert.Equal(t, "docs.example.com", host)

	// (c) trailing slashes and spaces are tolerated
	host, err = normalizeScopeEntry("  docs.example.com/  ")
	require.NoError(t, err)
	assert.Equal(t, "docs.example.com", host)

	// (d) localhost and loopback IPs are accepted
	for _, host := range []string{"localhost", "127.0.0.1", "::1", "[::1]"} {
		_, err := normalizeScopeEntry(host)
		assert.NoError(t, err, "expected %q to be valid", host)
	}

	// (e) bracketed IPv6 normalizes to the bare literal
	host, err = normalizeScopeEntry("[::1]")
	require.NoError(t, err)
	assert.Equal(t, "::1", host)

	// (f) ports, schemes, paths and empty entries are rejected
	for _, raw := range []string{
		"",
		"http://example.com",
		"example.com:8080",
		"example.com/path",
		"user:pass@example.com",
		"999.999.999.x",
		"-not-valid.com",
		"not a domain",
	} {
		_, err := normalizeScopeEntry(raw)
		assert.Error(t, err, "expected %q to be rejected", raw)
	}
}

func TestNormalizeScopeDedupsAndValidates(t *testing.T) {
	scope, err := NormalizeScope([]string{"example.com", "EXAMPLE.com", "docs.example.com"})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com", "docs.example.com"}, scope)

	_, err = NormalizeScope([]string{})
	assert.Error(t, err, "empty scope must be rejected")

	_, err = NormalizeScope([]string{"example.com", "bogus!"})
	assert.Error(t, err, "any bad entry must fail the whole scope")
}

func TestSplitScopeInput(t *testing.T) {
	scope, err := SplitScopeInput(" github.com , docs.example.com ")
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com", "docs.example.com"}, scope)

	_, err = SplitScopeInput("")
	assert.Error(t, err)
}

func TestHostInScope(t *testing.T) {
	scope := []string{"example.com", "localhost"}

	assert.True(t, HostInScope("example.com", scope))
	assert.True(t, HostInScope("www.example.com", scope))
	assert.True(t, HostInScope("api.www.example.com", scope))
	assert.True(t, HostInScope("example.com:443", scope))
	assert.True(t, HostInScope("localhost", scope))
	assert.True(t, HostInScope("localhost:3000", scope))

	assert.False(t, HostInScope("evil.com", scope))
	assert.False(t, HostInScope("example.com.evil.com", scope))
	assert.False(t, HostInScope("example.co.uk", scope))
	assert.False(t, HostInScope("", scope))
}

func TestURLHost(t *testing.T) {
	tests := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"https://example.com/path?q=1", "example.com", true},
		{"http://www.example.com:8080/x", "www.example.com", true},
		{"https://github.com/login", "github.com", true},
		{"http://localhost:3000/dashboard", "localhost", true},
		{"https://[::1]:8080/x", "::1", true},
		{"not a url", "", false},
		{"file:///etc/passwd", "", false},
		{"ftp://example.com", "", false},
		{"https://", "", false},
	}
	for _, tc := range tests {
		host, err := URLHost(tc.raw)
		if !tc.ok {
			assert.Error(t, err, "expected %q to fail", tc.raw)
			continue
		}
		require.NoError(t, err, "expected %q to parse", tc.raw)
		assert.Equal(t, tc.want, host, "host for %q", tc.raw)
	}
}

func TestSameBrowseURL(t *testing.T) {
	same := [][2]string{
		{"https://example.com/a", "https://example.com/a"},
		{"https://example.com", "https://example.com/"},
		{"https://Example.COM/a", "https://example.com/a"},
		{"https://example.com:443/a", "https://example.com/a"},
		{"http://example.com:80/a", "http://example.com/a"},
		{"https://example.com/a?x=1", "https://example.com/a?x=1"},
		{"https://example.com/a?b=2&a=1", "https://example.com/a?a=1&b=2"},
		{"https://example.com/a%20b", "https://example.com/a b"},
		{"https://example.com/a#top", "https://example.com/a#top"},
		{" http://localhost:3000/dashboard ", "http://localhost:3000/dashboard"},
	}
	for _, pair := range same {
		assert.True(t, SameBrowseURL(pair[0], pair[1]), "expected %q and %q to match", pair[0], pair[1])
	}
	different := [][2]string{
		{"https://example.com/a", "https://example.com/b"},
		{"https://example.com/a?x=1", "https://example.com/a?x=2"},
		{"https://example.com/a#one", "https://example.com/a#two"},
		{"https://example.com/a", "http://example.com/a"},
		{"https://example.com/a", "https://other.example.com/a"},
		{"http://example.com:8080/a", "http://example.com/a"},
		{"https://example.com/a", "about:blank"},
		{"not a url", "https://example.com/a"},
	}
	for _, pair := range different {
		assert.False(t, SameBrowseURL(pair[0], pair[1]), "expected %q and %q to differ", pair[0], pair[1])
	}
}
