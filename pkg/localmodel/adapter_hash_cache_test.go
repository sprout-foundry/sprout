package localmodel

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAdapterFileMatchesRehashesAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lora.safetensors")
	good := []byte("adapter weights v1")
	sum := sha256.Sum256(good)
	want := hex.EncodeToString(sum[:])
	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if !adapterFileMatches(path, want) {
			t.Fatalf("call %d: matching adapter reported as mismatched", i)
		}
	}

	// A truncated or replaced file changes size and mtime, so the cached
	// verdict must not carry over.
	if err := os.WriteFile(path, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if adapterFileMatches(path, want) {
		t.Fatal("changed adapter still reported as matching")
	}
	if adapterFileMatches(filepath.Join(t.TempDir(), "missing"), want) {
		t.Fatal("missing adapter reported as matching")
	}
}
