//go:build !js

package webcontent

// browser_profile_headed_test.go exercises the headed launch path that
// browser_profile relies on. It is skipped when no display is available
// (it is a headless machine) and otherwise launches a real headed Chromium
// instance: the starting point for the sign-in handoff.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// waitForChromiumExit polls until the Chromium process for dir has released
// everything it wrote into the profile directory (or the bounded deadline
// passes). The tests launch headed browsers that exit asynchronously after
// CloseAll; t.TempDir cleanup then frees the directory. The wait is bounded
// so the test cannot hang, and the test fails if the profile is not released
// in time: a racing RemoveAll is exactly the failure this wait exists to
// prevent. The only file the manager itself writes into the profile is the
// metadata record, which may stay behind.
func waitForChromiumExit(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if profileDirEmpty(dir) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("headed browser did not release profile dir within 30s (dir %s)", dir)
}

// profileDirEmpty reports whether dir is reduced to the manager-owned
// metadata record (or already gone). Any remaining entries — including a
// nested Default subdirectory — indicate the Chromium process is still
// flushing.
func profileDirEmpty(dir string) bool {
	empty := true
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// Already gone counts as empty.
			if os.IsNotExist(err) {
				return filepath.SkipAll
			}
			return err
		}
		if path == dir {
			return nil
		}
		// The manager-owned metadata record (top-level only) may stay behind.
		if !info.IsDir() && filepath.Dir(path) == dir && info.Name() == browserProfileConfigFile {
			return nil
		}
		empty = false
		return filepath.SkipAll
	})
	if err != nil {
		if os.IsNotExist(err) {
			return true
		}
		return false
	}
	return empty
}

func headedDisplayAvailable(t *testing.T) bool {
	t.Helper()
	switch runtime.GOOS {
	case "darwin":
		// A logged-in macOS machine always has a window server.
		return true
	case "windows":
		return true
	default:
		return strings.TrimSpace(os.Getenv("DISPLAY")) != "" || strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
	}
}

func TestProfileHeadedLaunch(t *testing.T) {
	if !headedDisplayAvailable(t) {
		t.Skip("headed browser requires a display")
	}

	root := t.TempDir()
	mgr := NewProfileManager(root)
	t.Cleanup(func() {
		// Close waits (bounded) for the Chromium process to release the
		// profile directory; the extra wait below asserts the lock is gone
		// before t.TempDir's cleanup removes the directory.
		if err := mgr.CloseAll(); err != nil {
			t.Errorf("close headed profile: %v", err)
		}
		waitForChromiumExit(t, filepath.Join(root, "headed-test"))
	})

	_, err := mgr.Create("headed-test", []string{"127.0.0.1"})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := mgr.Open(ctx, "headed-test", "")
	if err != nil {
		// A display that actually goes away between the check and the launch
		// (SSH session killed, window server exited) should skip, not fail.
		if errors.Is(err, ErrBrowserUnavailable) {
			t.Skipf("headed browser unavailable: %v", err)
		}
		t.Fatalf("open headed profile: %v", err)
	}
	if !res.Running {
		t.Error("expected the opened profile to report running")
	}

	// A second open reuses the same instance (no second process).
	res2, err := mgr.Open(ctx, "headed-test", "")
	if err != nil {
		t.Fatalf("second open should reuse the running instance: %v", err)
	}
	if res2.Running == false {
		t.Error("expected the reused open to report running")
	}
}

// TestProfileHeadedNavigation exercises the real scoped navigation path: the
// profile must refuse a URL outside its declared scope and must navigate
// inside it.
func TestProfileHeadedNavigation(t *testing.T) {
	if !headedDisplayAvailable(t) {
		t.Skip("headed browser requires a display")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<h1 id=ok>home</h1>"))
	}))
	t.Cleanup(srv.Close)

	root := t.TempDir()
	mgr := NewProfileManager(root)
	t.Cleanup(func() {
		if err := mgr.CloseAll(); err != nil {
			t.Errorf("close headed profile: %v", err)
		}
		waitForChromiumExit(t, filepath.Join(root, "headed-nav"))
	})

	if _, err := mgr.Create("headed-nav", []string{"127.0.0.1"}); err != nil {
		t.Fatalf("create profile: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Outside-scope navigation is refused before any browser work.
	if _, err := mgr.Open(ctx, "headed-nav", "https://example.com/"); err == nil {
		t.Fatal("expected out-of-scope navigation to be refused")
	} else if !strings.Contains(err.Error(), "scoped") {
		t.Fatalf("expected a scope refusal, got: %v", err)
	}

	// In-scope navigation succeeds (loopback scope matches the httptest
	// server).
	res, err := mgr.Open(ctx, "headed-nav", srv.URL)
	if err != nil {
		t.Fatalf("open in-scope profile: %v", err)
	}
	if !strings.HasPrefix(res.FinalURL, "http://127.0.0.1") && !strings.HasPrefix(res.FinalURL, "http://localhost") {
		t.Errorf("expected the page to have navigated to the loopback server, got %q", res.FinalURL)
	}
}

// TestProfileHeadedInfo exercises the machine-side verification the agent
// performs after the user confirms sign-in: info reports the page state
// without navigating, so the agent can check it before driving.
func TestProfileHeadedInfo(t *testing.T) {
	if !headedDisplayAvailable(t) {
		t.Skip("headed browser requires a display")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>Dashboard</h1></body></html>"))
	}))
	t.Cleanup(srv.Close)

	root := t.TempDir()
	mgr := NewProfileManager(root)
	t.Cleanup(func() {
		if err := mgr.CloseAll(); err != nil {
			t.Errorf("close headed profile: %v", err)
		}
		waitForChromiumExit(t, filepath.Join(root, "headed-info"))
	})

	if _, err := mgr.Create("headed-info", []string{"127.0.0.1"}); err != nil {
		t.Fatalf("create profile: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if _, err := mgr.Open(ctx, "headed-info", srv.URL); err != nil {
		t.Fatalf("open headed profile: %v", err)
	}
	res, err := mgr.Info(ctx, "headed-info")
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if !res.Running {
		t.Error("expected the instance to report running")
	}
	if !strings.Contains(res.FinalURL, "127.0.0.1") {
		t.Errorf("expected the page to report the loopback server, got %q", res.FinalURL)
	}
}

// TestProfileHeadedCloseAll leaves the TempDir removable: after CloseAll
// returns, the profile directory must not still be being written by the
// Chromium process, and removing it must succeed.
func TestProfileHeadedCloseAll(t *testing.T) {
	if !headedDisplayAvailable(t) {
		t.Skip("headed browser requires a display")
	}

	root := t.TempDir()
	mgr := NewProfileManager(root)
	t.Cleanup(func() {
		// The Close is fire-and-forget over CDP; CloseAll must wait for the
		// process before TempDir cleanup runs, otherwise the directory is
		// not removable.
		mgr.CloseAll()
	})

	if _, err := mgr.Create("headed-closeall", []string{"127.0.0.1"}); err != nil {
		t.Fatalf("create profile: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if _, err := mgr.Open(ctx, "headed-closeall", ""); err != nil {
		if errors.Is(err, ErrBrowserUnavailable) {
			t.Skipf("headed browser unavailable: %v", err)
		}
		t.Fatalf("open headed profile: %v", err)
	}

	mgr.CloseAll()

	// The profile directory keeps the on-disk sign-in state, so it is not
	// expected to be empty — only that no Chromium process is still writing
	// it, which the removal below proves. A removal failure is the
	// "TempDir cleanup: directory not empty" failure the Close wait prevents.
	dir := filepath.Join(root, "headed-closeall")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("profile dir not removable after CloseAll: %v", err)
	}
}
