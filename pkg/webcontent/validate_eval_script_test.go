package webcontent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateEvalScript(t *testing.T) {
	cases := []struct {
		name    string
		script  string
		wantErr bool
	}{
		{"bare return", "return", true},
		{"return with expression", "return document.title", true},
		{"return with semicolon", "return;", true},
		{"return multiline", "return document.title\ndocument.title", true},
		{"return uppercase", "RETURN document.title", true},
		{"plain expression", "document.title", false},
		{"statement", "document.getElementById('x').textContent", false},
		{"function expression", "() => document.title", false},
		{"IIFE", "(() => document.title)()", false},
		{"identifier starting with return", "returnDocumentation", false},
		{"expression containing return word", "document.title.includes('return')", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEvalScript(tc.script)
			if tc.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), "top-level return")
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
