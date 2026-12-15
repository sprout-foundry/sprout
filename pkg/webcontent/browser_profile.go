//go:build !js

// browser_profile.go manages named, on-disk headed browser profiles. Each
// instance owns one Chromium process pointed at a --user-data-dir under the
// profile directory, so cookies, localStorage, service workers and sign-ins
// persist across agent runs; each profile sees only the domains in its
// declared scope.
package webcontent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/launcher/flags"
	"github.com/go-rod/rod/lib/proto"

	"github.com/sprout-foundry/sprout/pkg/envutil"
	"github.com/sprout-foundry/sprout/pkg/netproxy"
	"github.com/sprout-foundry/sprout/pkg/utils/pidalive"
)

const (
	// browserProfilesDirName is the subdirectory under the state dir that
	// holds all browser profiles.
	browserProfilesDirName = "browser-profiles"
	// browserProfileConfigFile is the on-disk metadata record for a profile.
	browserProfileConfigFile = "sprout-profile.json"
)

// ProfileConfig is the on-disk metadata record for a named profile.
type ProfileConfig struct {
	Name      string    `json:"name"`
	Scope     []string  `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}

// ProfileInfo is the list/reporting view of one named profile.
type ProfileInfo struct {
	Name      string    `json:"name"`
	Scope     []string  `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
	Running   bool      `json:"running"`
}

// ProfileInstance is a live headed instance for a named profile: one Chromium
// process and one page. Callers must not move the page; close via Close.
type ProfileInstance struct {
	Name    string
	Dir     string
	Scope   []string
	Browser *rod.Browser
	Page    *rod.Page
	// pid is the OS process id of the headed Chromium process, used so Close
	// can wait for the process to fully exit (and terminate it if it does
	// not) instead of racing t.TempDir cleanup or a reload with a still-live
	// browser holding the profile directory. 0 means unknown.
	pid int
	// launcher owns the Chromium process; Close waits (bounded) for the
	// profile's SingletonLock to disappear, force-killing as a fallback.
	launcher *launcher.Launcher
}

// ProfileManager owns the live headed profile instances. It is safe for
// concurrent use.
type ProfileManager struct {
	root string
	mu   sync.Mutex
	// instances holds the currently-running headed instances, keyed by
	// profile name. Closed or absent profiles are simply not present.
	instances map[string]*ProfileInstance
}

// DefaultProfileRoot returns the state-dir-backed root for all profiles:
// $SPROUT_STATE_DIR/browser-profiles (or the default state dir).
func DefaultProfileRoot() (string, error) {
	stateDir, err := envutil.StateDir()
	if err != nil {
		return "", fmt.Errorf("resolve state dir for browser profiles: %w", err)
	}
	return filepath.Join(stateDir, browserProfilesDirName), nil
}

// NewProfileManager creates a manager rooted at the given directory.
func NewProfileManager(root string) *ProfileManager {
	return &ProfileManager{root: root, instances: map[string]*ProfileInstance{}}
}

// profilePaths returns the profile's directory and config path.
func (m *ProfileManager) profilePaths(name string) (dir, configPath string) {
	dir = filepath.Join(m.root, name)
	return dir, filepath.Join(dir, browserProfileConfigFile)
}

// readConfig loads and validates a profile's metadata record.
func (m *ProfileManager) readConfig(name string) (*ProfileConfig, error) {
	_, configPath := m.profilePaths(name)
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q not found (%v); create it with browser_profile action=create", name, err), err)
	}
	var cfg ProfileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("profile %q: cannot parse metadata: %w", name, err)
	}
	if cfg.Name != name {
		return nil, fmt.Errorf("profile %q: metadata names a different profile (%q)", name, cfg.Name)
	}
	// Re-validate scope on every read so a hand-edited file cannot widen a
	// profile's allowlist.
	scope, err := NormalizeScope(cfg.Scope)
	if err != nil {
		return nil, fmt.Errorf("profile %q: invalid scope: %w", name, err)
	}
	cfg.Scope = scope
	return &cfg, nil
}

// Create makes a new named profile with the given domain scope. The name must
// not already exist (use open to reuse it). The scope must be non-empty.
func (m *ProfileManager) Create(name string, scope []string) (*ProfileInfo, error) {
	if err := ValidateProfileName(name); err != nil {
		return nil, agenterrors.NewInvalidInputError(err.Error(), err)
	}
	scope, err := NormalizeScope(scope)
	if err != nil {
		return nil, agenterrors.NewInvalidInputError(err.Error(), err)
	}
	if err := os.MkdirAll(m.root, 0o700); err != nil {
		return nil, fmt.Errorf("create browser profiles dir: %w", err)
	}
	dir := filepath.Join(m.root, name)
	if _, err := os.Stat(dir); err == nil {
		return nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q already exists (use action=open to reuse it)", name), nil)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat profile dir: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	cfg := &ProfileConfig{Name: name, Scope: scope, CreatedAt: time.Now()}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		_ = os.Remove(dir)
		return nil, fmt.Errorf("serialize profile metadata: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, browserProfileConfigFile), data, 0o600); err != nil {
		_ = os.Remove(dir)
		return nil, fmt.Errorf("write profile metadata: %w", err)
	}
	return &ProfileInfo{Name: cfg.Name, Scope: cfg.Scope, CreatedAt: cfg.CreatedAt, Running: false}, nil
}

// List returns every profile on disk, sorted by name, with its running state.
func (m *ProfileManager) List() []ProfileInfo {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return nil
	}
	m.mu.Lock()
	running := map[string]bool{}
	for name := range m.instances {
		running[name] = true
	}
	m.mu.Unlock()
	out := []ProfileInfo{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cfg, err := m.readConfig(e.Name())
		if err != nil {
			// Skip profiles with unreadable metadata; the user can list
			// bad entries via disk inspection and fix them.
			continue
		}
		out = append(out, ProfileInfo{
			Name:      cfg.Name,
			Scope:     cfg.Scope,
			CreatedAt: cfg.CreatedAt,
			Running:   running[cfg.Name],
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Close tears down the live instance for a profile while leaving the
// profile directory (and its sign-in state) intact. It is idempotent.
// Close waits (bounded) for the Chromium process to release the profile
// directory before returning, so a caller can remove the directory right
// afterwards. Close is synchronous to that extent: it does not return
// until the lock is gone or the deadline passes. With a launcher handle it
// waits on the lock (force-killing as a fallback); otherwise it waits on
// process exit.
func (m *ProfileManager) Close(name string) error {
	m.mu.Lock()
	inst, ok := m.instances[name]
	delete(m.instances, name)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	if inst.Page != nil {
		_ = inst.Page.Close()
	}
	if inst.Browser != nil {
		_ = inst.Browser.Close()
	}
	if inst.launcher != nil {
		if !waitForProfileLockRelease(inst.Dir, 15*time.Second) {
			// Chromium ignored the CDP close and did not exit in time: force
			// it down. The launcher Kill is best-effort.
			inst.launcher.Kill()
			if !waitForProfileLockRelease(inst.Dir, 5*time.Second) {
				return fmt.Errorf("chromium process did not release profile %q within the deadline", name)
			}
		}
		return nil
	}
	waitForExit(inst.pid, closeExitWait)
	return nil
}

// closeExitWait is the bounded window in which Close waits for the headed
// Chromium process to exit on its own. If Chromium is still alive once the
// window passes, Close terminates the process and waits again, so the
// profile directory is never handed to the caller while Chromium still owns
// it.
const closeExitWait = 5 * time.Second

// waitForExit waits up to wait for the process with the given PID to exit.
// When still alive, the process is terminated and the wait is retried, up to
// a second bounded window. A non-positive PID (unknown process) returns
// immediately.
func waitForExit(pid int, wait time.Duration) {
	if pid <= 0 {
		return
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if !pidalive.IsAlive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !pidalive.IsAlive(pid) {
		return
	}
	terminateProcess(pid)
	remaining := time.Now().Add(2 * time.Second)
	for time.Now().Before(remaining) {
		if !pidalive.IsAlive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitForProcessExit blocks until pid is dead or the deadline passes. It is
// a no-op for pid<=0 (unknown process) and never returns an error: teardown
// is best-effort, and the caller's cleanup is the authority that the
// directory is removable.
func waitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !pidalive.IsAlive(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// waitForProfileLockRelease polls until the Chromium process for dir has
// released its singleton lock (the directory is safe to remove). It returns
// true when the lock disappears and false when the bounded deadline passes.
func waitForProfileLockRelease(dir string, timeout time.Duration) bool {
	lock := filepath.Join(dir, "SingletonLock")
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Lstat(lock); err != nil {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// Launch returns the live instance for a profile, launching headed Chromium
// if needed. The caller may drive the instance's page and must leave it
// running; use Close to tear it down.
func (m *ProfileManager) Launch(ctx context.Context, name string) (*ProfileInstance, error) {
	m.mu.Lock()
	if inst, ok := m.instances[name]; ok {
		m.mu.Unlock()
		return inst, nil
	}
	m.mu.Unlock()

	cfg, err := m.readConfig(name)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(m.root, name)

	l := launcher.New().Headless(false).NoSandbox(true).Context(ctx)
	l.Set(flags.UserDataDir, dir)
	if u := netproxy.URL(); u != nil {
		l.Proxy(u.String())
		l.Set("proxy-bypass-list", "<-loopback>")
	}
	// Prefer a system browser over rod's auto-download.
	for _, bin := range systemBrowserPaths() {
		if _, err := os.Stat(bin); err == nil {
			l = l.Bin(bin)
			break
		}
	}
	u, err := l.Launch()
	if err != nil {
		// Wrap so callers can distinguish "no browser/display" from a bad
		// profile, keeping errors.Is(err, ErrBrowserUnavailable) truthful —
		// the headed test skips on it.
		cause := fmt.Errorf("%w: %v", ErrBrowserUnavailable, err)
		return nil, agenterrors.NewPermanentError(fmt.Sprintf("launch headed Chromium for profile %q: %v (profiles require a machine with a display)", name, err), cause)
	}
	pid := l.PID()
	browser := rod.New().ControlURL(u)
	if err := browser.Connect(); err != nil {
		// The process is up but unusable: kill it so it does not outlive
		// the failed launch and race the caller's cleanup.
		l.Kill()
		waitForProcessExit(pid, 5*time.Second)
		return nil, agenterrors.NewPermanentError(fmt.Sprintf("connect headed browser for profile %q: %v", name, err), err)
	}
	page, err := browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		_ = browser.Close()
		l.Kill()
		waitForProcessExit(pid, 5*time.Second)
		return nil, agenterrors.NewPermanentError(fmt.Sprintf("open page in headed browser for profile %q: %v", name, err), err)
	}

	inst := &ProfileInstance{Name: name, Dir: dir, Scope: cfg.Scope, Browser: browser, Page: page, pid: pid, launcher: l}
	m.mu.Lock()
	// A concurrent Launch may have won; discard ours.
	if existing, ok := m.instances[name]; ok {
		m.mu.Unlock()
		_ = page.Close()
		_ = browser.Close()
		l.Kill()
		waitForExit(pid, closeExitWait)
		return existing, nil
	}
	m.instances[name] = inst
	m.mu.Unlock()
	return inst, nil
}

// FindLiveInstance returns the live instance for a profile, or nil when it is
// not running.
func (m *ProfileManager) FindLiveInstance(name string) *ProfileInstance {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.instances[name]
}

// OpenResult is the summary of a profile open/info call — the instance is
// live, and the page state is reported.
type OpenResult struct {
	Name     string
	FinalURL string
	Title    string
	Running  bool
}

// Open launches (or reuses) the headed instance for name and, when url is
// non-empty, navigates there after enforcing the profile's scope.
func (m *ProfileManager) Open(ctx context.Context, name, url string) (*OpenResult, error) {
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	// Validate the target before launching: an out-of-scope URL must never
	// bring up the headed browser. The scope check uses the on-disk config.
	if url != "" {
		cfg, err := m.readConfig(name)
		if err != nil {
			return nil, err
		}
		host, err := URLHost(url)
		if err != nil {
			return nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q navigation refused: %v", name, err), err)
		}
		if !HostInScope(host, cfg.Scope) {
			return nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q is scoped to %s; refusing to navigate to %s", name, strings.Join(cfg.Scope, ", "), host), nil)
		}
	}
	inst, err := m.Launch(ctx, name)
	if err != nil {
		return nil, err
	}
	if url != "" {
		if err := navigateWithRetry(inst.Page, url); err != nil {
			return nil, fmt.Errorf("navigate to %s: %w", url, err)
		}
		// Best-effort settle: a live page that never goes idle is not fatal.
		waitStableTolerant(inst.Page)
	}
	info, err := inst.Page.Info()
	if err != nil {
		return nil, fmt.Errorf("page info for profile %q: %w", inst.Name, err)
	}
	return &OpenResult{Name: inst.Name, FinalURL: info.URL, Title: info.Title, Running: true}, nil
}

// Info reports the page state of the live instance without navigating. It is
// the machine-side counterpart to the user confirming sign-in: the user
// performs the sign-in in the window, then the agent checks the landing page
// here before driving it.
func (m *ProfileManager) Info(ctx context.Context, name string) (*OpenResult, error) {
	inst, err := m.Launch(ctx, strings.TrimSpace(name))
	if err != nil {
		return nil, err
	}
	info, err := inst.Page.Info()
	if err != nil {
		return nil, fmt.Errorf("page info for profile %q: %w", inst.Name, err)
	}
	return &OpenResult{Name: inst.Name, FinalURL: info.URL, Title: info.Title, Running: true}, nil
}

// CloseAll tears down every live instance, waiting (bounded) for each to
// release its profile directory. Profile directories remain on disk. The
// first Close error is returned; remaining instances are still closed.
func (m *ProfileManager) CloseAll() error {
	m.mu.Lock()
	names := make([]string, 0, len(m.instances))
	for name := range m.instances {
		names = append(names, name)
	}
	m.mu.Unlock()
	var firstErr error
	for _, name := range names {
		if err := m.Close(name); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// globalProfileManager is process-wide so the headed profile instance is
// shared between the browser_profile tool and browse_url.
var (
	globalProfileManager     *ProfileManager
	globalProfileManagerOnce sync.Once
	globalProfileManagerErr  error
)

// GetGlobalProfileManager returns the process-wide profile manager, creating
// it on first use.
func GetGlobalProfileManager() (*ProfileManager, error) {
	globalProfileManagerOnce.Do(func() {
		root, err := DefaultProfileRoot()
		if err != nil {
			globalProfileManagerErr = err
			return
		}
		globalProfileManager = NewProfileManager(root)
	})
	if globalProfileManagerErr != nil {
		return nil, globalProfileManagerErr
	}
	return globalProfileManager, nil
}

// CloseGlobalProfiles tears down every live headed instance owned by the
// global manager.
func CloseGlobalProfiles() {
	if globalProfileManager != nil {
		_ = globalProfileManager.CloseAll()
	}
}
