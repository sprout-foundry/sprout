//go:build !js

package webcontent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseErrorMissingLibs(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "chrome shared-library error",
			input: "chrome: error while loading shared libraries: libnss3.so: cannot open shared object file: No such file or directory",
			want:  []string{"libnss3.so"},
		},
		{
			name:  "multiple libraries from one error",
			input: "chrome: error while loading shared libraries: libnss3.so: libnspr4.so: libnss3.so: cannot open shared object file",
			want:  []string{"libnss3.so", "libnspr4.so"},
		},
		{
			name:  "versioned library name",
			input: "chrome: error while loading shared libraries: libasound.so.2: cannot open shared object file",
			want:  []string{"libasound.so.2"},
		},
		{
			name:  "unrelated launch error yields no libs",
			input: "[launcher] Failed to get the debug url: the process exited",
			want:  nil,
		},
		{
			name:  "paths elsewhere in the message are not mistaken for libs",
			input: "[launcher] Failed to get the debug url: ws://127.0.0.1:9222/ nothing happened libfoo-resolved.so still not missing",
			want:  nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseErrorMissingLibs(tc.input)
			if len(got) != len(tc.want) {
				t.Fatalf("parseErrorMissingLibs(%q) = %v, want %v", tc.input, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("parseErrorMissingLibs(%q) = %v, want %v", tc.input, got, tc.want)
				}
			}
		})
	}
}

func TestParseLddMissing(t *testing.T) {
	sample := `
linux-vdso.so.1 (0x00007fffd4c3f000)
libnss3.so => not found
libnspr4.so => not found
	libnspr4.so.0 => not found
libgtk-3.so.0 => /usr/lib/x86_64-linux-gnu/libgtk-3.so.0 (0x00007fe12a0ca000)
`
	got := parseLddMissing(sample)
	want := map[string]bool{"libnss3.so": true, "libnspr4.so": true, "libnspr4.so.0": true}
	if len(got) != len(want) {
		t.Fatalf("parseLddMissing = %v, want %v", got, want)
	}
	for _, lib := range got {
		if !want[lib] {
			t.Errorf("unexpected library %q in %v", lib, got)
		}
	}
}

func TestParseLddMissingPathOnlyLine(t *testing.T) {
	sample := "\t/usr/lib/x86_64-linux-gnu/libnss3.so => not found\n"
	got := parseLddMissing(sample)
	if len(got) != 1 || got[0] != "libnss3.so" {
		t.Fatalf("parseLddMissing = %v, want [libnss3.so]", got)
	}
}

func TestBinaryFromErrorText(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "chrome")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("rod-prefixed message", func(t *testing.T) {
		errText := "[launcher] Failed to launch the browser, the doc might help https://go-rod.github.io/#/compatibility?id=os: " +
			bin + ": error while loading shared libraries: libnss3.so: cannot open shared object file"
		if got := binaryFromErrorText(errText); got != bin {
			t.Errorf("binaryFromErrorText = %q, want %q", got, bin)
		}
	})

	t.Run("bare message", func(t *testing.T) {
		errText := bin + ": error while loading shared libraries: libnss3.so: cannot open shared object file"
		if got := binaryFromErrorText(errText); got != bin {
			t.Errorf("binaryFromErrorText = %q, want %q", got, bin)
		}
	})

	t.Run("nonexistent binary is not trusted", func(t *testing.T) {
		nonexistent := filepath.Join(tmp, "missing")
		errText := "[launcher] ... " + nonexistent + ": error while loading shared libraries: libnss3.so"
		if got := binaryFromErrorText(errText); got != "" {
			t.Errorf("binaryFromErrorText = %q, want \"\"", got)
		}
	})

	t.Run("message without the marker", func(t *testing.T) {
		if got := binaryFromErrorText("[launcher] Failed to get the debug url"); got != "" {
			t.Errorf("binaryFromErrorText = %q, want \"\"", got)
		}
	})
}

func TestPackageForLib(t *testing.T) {
	tests := map[string]string{
		"libnss3.so":     "libnss3",
		"libnspr4.so":    "libnspr4",
		"libasound.so.2": "libasound2",
		"libgtk-3.so.0":  "libgtk-3-0",
		"libfoo.so.1":    "libfoo",
	}
	for lib, want := range tests {
		if got := packageForLib(lib); got != want {
			t.Errorf("packageForLib(%q) = %q, want %q", lib, got, want)
		}
	}
}

func TestT64Variant(t *testing.T) {
	if got := t64Variant("libasound2"); got != "libasound2t64" {
		t.Errorf("t64Variant(libasound2) = %q, want libasound2t64", got)
	}
	if got := t64Variant("libgtk-3-0"); got != "libgtk-3-0t64" {
		t.Errorf("t64Variant(libgtk-3-0) = %q, want libgtk-3-0t64", got)
	}
	if got := t64Variant("libnss3"); got != "" {
		t.Errorf("t64Variant(libnss3) = %q, want empty (libnss3 was not t64-renamed)", got)
	}
}

func TestResolvePackage(t *testing.T) {
	// Without apt-cache available (e.g. on macOS) the mapped plain name is
	// returned unverified; that path must never invent an unverified install.
	pkg, verified := resolvePackage("libnss3.so")
	if pkg != "libnss3" {
		t.Errorf("resolvePackage = %q, want libnss3", pkg)
	}
	_ = verified // value depends on the host's apt; no assertion here
}

func TestEnrichLaunchError(t *testing.T) {
	original := errors.New("chrome: error while loading shared libraries: libnss3.so: libnspr4.so: cannot open shared object file")

	err := enrichLaunchError(fmt.Errorf("browser launch: %w", original), "")
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, want := range []string{"browser launch", "libnss3.so", "libnspr4.so", "Missing system libraries", "install"} {
		if !strings.Contains(msg, want) {
			t.Errorf("enriched error missing %q: %s", want, msg)
		}
	}
	// The original launch error must stay reachable for unwrapping.
	if !errors.Is(err, original) {
		t.Error("enriched error does not unwrap to the original launch error")
	}
}

func TestEnrichLaunchErrorUnchangedWithoutMissingLibs(t *testing.T) {
	original := errors.New("browser connect failed: something else")
	err := enrichLaunchError(original, "")
	if err != original {
		t.Errorf("expected the original error to pass through unchanged, got %v", err)
	}
}

func TestBrowserLaunchMissingLibsErrorMessage(t *testing.T) {
	cause := errors.New("launch failed")
	err := &browserLaunchMissingLibsError{
		Cause:      cause,
		Libs:       []string{"libnss3.so", "libnspr4.so"},
		Pkgs:       []string{"libnss3", "libnspr4"},
		Suggestion: "sudo apt-get install -y libnss3 libnspr4",
	}
	msg := err.Error()
	if !strings.Contains(msg, "libnss3.so") || !strings.Contains(msg, "libnspr4.so") {
		t.Errorf("message does not name the missing libs: %s", msg)
	}
	if !strings.Contains(msg, "apt-get install") {
		t.Errorf("message does not offer an install command: %s", msg)
	}
	if !errors.Is(err, cause) {
		t.Error("message does not unwrap to the cause")
	}
}
