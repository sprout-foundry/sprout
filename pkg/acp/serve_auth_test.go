package acp

// Tests for terminal-auth capability detection.

import (
	"testing"
)

func TestClientSupportsTerminalAuth(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{``, false},
		{`{}`, false},
		{`{"auth":{"terminal":true}}`, true},
		{`{"auth":{"terminal":false}}`, false},
		{`{"auth":null}`, false},
		{`{"auth":{"terminal":true,"other":1}}`, true},
		{`"not-an-object"`, false},
		// Registry auth-check client shape: terminal-auth advertised via _meta.
		{`{"_meta":{"terminal-auth":true}}`, true},
		{`{"_meta":{"terminal-auth":"true"}}`, true},
		{`{"_meta":{"terminal-auth":false}}`, false},
		{`{"_meta":{"terminal-auth":"false"}}`, false},
		{`{"_meta":{"unrelated":true}}`, false},
		{`{"auth":{"terminal":true},"_meta":{"terminal-auth":false}}`, true},
	}
	for _, tc := range cases {
		if got := clientSupportsTerminalAuth([]byte(tc.raw)); got != tc.want {
			t.Errorf("clientSupportsTerminalAuth(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
