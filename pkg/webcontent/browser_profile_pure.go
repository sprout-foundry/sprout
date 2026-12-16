// browser_profile_pure.go holds the pure, platform-independent parts of
// browser profiles: name validation, scope normalization and host matching.
// Kept untagged so the rules stay testable in every build.
package webcontent

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	// maxProfileNameLength bounds a profile name so it stays a sane
	// directory component. The regex below enforces it.
	maxProfileNameLength = 63
)

// profileNameRE is the allowed profile-name shape: starts alphanumeric,
// only letters, digits, '.', '_', '-' afterwards, up to 63 characters total.
// This keeps profiles usable as directory names with no path traversal or
// hidden-file tricks.
var profileNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// ValidateProfileName reports whether name is a legal profile name.
func ValidateProfileName(name string) error {
	if name == "" {
		return fmt.Errorf("profile name is required")
	}
	if !profileNameRE.MatchString(name) {
		return fmt.Errorf("profile name %q is invalid (use letters, digits, '.', '_' and '-', starting with a letter or digit, max %d characters)", name, maxProfileNameLength)
	}
	return nil
}

// scopeHostRE matches a scope entry: localhost, loopback IPv4, or a bare
// dotted-domain with labels of letters, digits and hyphens. A bare IPv6
// literal is handled separately (see normalizeScopeEntry). Port, scheme,
// path and user info are rejected outright — the scope is a host allowlist,
// not a URL.
var scopeHostRE = regexp.MustCompile(`^(?:localhost|127\.0\.0\.1|::1|\[::1\]|(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,})$`)

// normalizeScopeEntry normalizes one scope entry or rejects it. Returns the
// normalized (lower-cased, scheme/path-stripped) bare host.
func normalizeScopeEntry(s string) (string, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSuffix(s, "/")
	if s == "" {
		return "", fmt.Errorf("empty scope entry")
	}
	// Normalize a bracketed IPv6 literal so it can be compared to a bare
	// host later.
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = strings.TrimSuffix(s[1:len(s)-1], "/")
	}
	if strings.Contains(s, "://") || strings.Contains(s, "/") {
		return "", fmt.Errorf("scope entries are hostnames, not URLs: %q", s)
	}
	// A bare IPv6 literal is allowed as-is; nothing else may contain a
	// colon (no ports or userinfo).
	if net.ParseIP(s) != nil {
		return s, nil
	}
	if strings.Contains(s, ":") {
		return "", fmt.Errorf("scope entries are hostnames, not URLs: %q", s)
	}
	if !scopeHostRE.MatchString(s) {
		return "", fmt.Errorf("invalid scope host %q", s)
	}
	return s, nil
}

// NormalizeScope converts a list of scope entries into a de-duplicated,
// validated list. It errors on an empty list or any bad entry.
func NormalizeScope(entries []string) ([]string, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("scope is required: list the domains this profile may navigate to")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(entries))
	for _, raw := range entries {
		host, err := normalizeScopeEntry(raw)
		if err != nil {
			return nil, err
		}
		if !seen[host] {
			seen[host] = true
			out = append(out, host)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("scope is required: list the domains this profile may navigate to")
	}
	return out, nil
}

// SplitScopeInput parses a comma-separated scope string (tool-argument form).
func SplitScopeInput(s string) ([]string, error) {
	var entries []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			entries = append(entries, part)
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("scope is required: list the domains this profile may navigate to")
	}
	return NormalizeScope(entries)
}

// HostInScope reports whether host is one of scope's domains or a subdomain
// of one. An IPv6 literal or bracketed host is normalized first.
func HostInScope(host string, scope []string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if strings.HasPrefix(h, "[") {
		// bracketed IPv6 literal: take everything up to the closing bracket
		if i := strings.Index(h, "]"); i >= 0 {
			h = h[1:i]
		} else {
			return false
		}
	} else if strings.Count(h, ":") == 1 {
		// bare form with a single colon: host:port
		if i := strings.LastIndex(h, ":"); i >= 0 {
			if rest := h[i+1:]; rest != "" && isAllDigits(rest) {
				h = h[:i]
			}
		}
	}
	// bare IPv6 literals (more than one colon) and plain hosts are left as-is
	for _, domain := range scope {
		d := strings.ToLower(strings.TrimSpace(domain))
		if d == "" {
			continue
		}
		if h == d {
			return true
		}
		if strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// URLHost parses an absolute http(s) URL and returns its host with the port
// stripped. Non-http(s) URLs are rejected.
func URLHost(u string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(u))
	if err != nil {
		return "", fmt.Errorf("cannot parse URL %q: %w", u, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("only absolute http(s) URLs are allowed in a scoped browser (got %q)", u)
	}
	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("URL %q has no host", u)
	}
	return strings.ToLower(host), nil
}

// SameBrowseURL reports whether a and b address the same page: the same
// scheme, host and port (a scheme's default port matches no port), path (an
// empty path is "/"), query and fragment. A profile page is persistent, so a
// call for the URL the page is already on continues the live page instead of
// reloading it.
func SameBrowseURL(a, b string) bool {
	ua, err := url.Parse(strings.TrimSpace(a))
	if err != nil {
		return false
	}
	ub, err := url.Parse(strings.TrimSpace(b))
	if err != nil {
		return false
	}
	if !strings.EqualFold(ua.Scheme, ub.Scheme) {
		return false
	}
	if !strings.EqualFold(ua.Hostname(), ub.Hostname()) || effectiveURLPort(ua) != effectiveURLPort(ub) {
		return false
	}
	pa, pb := ua.Path, ub.Path
	if pa == "" {
		pa = "/"
	}
	if pb == "" {
		pb = "/"
	}
	return pa == pb && ua.Query().Encode() == ub.Query().Encode() && ua.Fragment == ub.Fragment
}

// effectiveURLPort returns the URL's explicit port, or its scheme's default
// port, so https://example.com:443/a and https://example.com/a compare equal.
func effectiveURLPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	}
	return ""
}
