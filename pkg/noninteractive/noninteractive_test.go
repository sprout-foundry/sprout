package noninteractive

import (
	"errors"
	"strings"
	"testing"
)

func TestHelpHint(t *testing.T) {
	if HelpHint == "" {
		t.Error("HelpHint should not be empty")
	}

	keyPhrases := []string{
		"sprout keys set",
		"API key",
		"guided setup",
	}

	for _, phrase := range keyPhrases {
		if !strings.Contains(HelpHint, phrase) {
			t.Errorf("HelpHint should contain phrase %q", phrase)
		}
	}
}

func TestIsNonInteractiveHint(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error returns false",
			err:  nil,
			want: false,
		},
		{
			name: "error containing full HelpHint returns true",
			err:  errors.New("provider not configured: " + HelpHint),
			want: true,
		},
		{
			name: "error with only part of HelpHint returns false",
			err:  errors.New("error: Run `sprout keys set <provider>`"),
			want: false,
		},
		{
			name: "error without HelpHint returns false",
			err:  errors.New("some other error"),
			want: false,
		},
		{
			name: "exact HelpHint as error returns true",
			err:  errors.New(HelpHint),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNonInteractiveHint(tt.err); got != tt.want {
				t.Errorf("IsNonInteractiveHint(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsNoProviderConfigured(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error returns false",
			err:  nil,
			want: false,
		},
		{
			name: "no provider configured returns true",
			err:  errors.New("no provider configured. Running in non-interactive mode. " + HelpHint),
			want: true,
		},
		{
			name: "failed to initialize provider with HelpHint returns false",
			err:  errors.New("failed to initialize provider openai: Running in non-interactive mode. " + HelpHint),
			want: false,
		},
		{
			name: "model-not-found with HelpHint returns false",
			err:  errors.New("model gpt-5 not supported by provider openrouter. Running in non-interactive mode. " + HelpHint),
			want: false,
		},
		{
			name: "network error returns false",
			err:  errors.New("provider unreachable: dial tcp 10.0.0.1: connect: connection refused"),
			want: false,
		},
		{
			name: "error without HelpHint returns false",
			err:  errors.New("some other error"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNoProviderConfigured(tt.err); got != tt.want {
				t.Errorf("IsNoProviderConfigured(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
