package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/sprout-foundry/sprout/pkg/console"
	daemonpkg "github.com/sprout-foundry/sprout/pkg/daemon"
)

// defaultDaemonIdleTimeout is applied to daemons spawned by the CLI so they
// reap themselves after the WebUI has been idle this long (SP-136 P2).
const defaultDaemonIdleTimeout = 60 * time.Second

// maybeAutoStartDaemon implements SP-136 P2's lazy daemon auto-start for the
// CLI: when a sprout command starts and no healthy daemon is detected, spawn
// one in the background (best-effort, asynchronous) so later phases (P3/P4)
// can route agent work through it.
//
// It returns a cleanup func (no-op in P2; later phases register a lifecycle
// connection here). It NEVER blocks the caller: startup proceeds in-process
// regardless of what the daemon does — the daemon is a background resource.
//
// Skipped entirely when:
//   - SPROUT_DAEMON=0 (explicit escape hatch → force in-process)
//   - SPROUT_DAEMON=1 (we ARE the daemon process)
//   - daemonMode is active (same as above)
func maybeAutoStartDaemon(ctx context.Context, daemonMode bool) func() {
	if v, ok := os.LookupEnv("SPROUT_DAEMON"); ok && (v == "0" || v == "1") {
		if v == "0" {
			console.GlyphDim.Printf("SPROUT_DAEMON=0 — running in-process (daemon auto-start disabled)")
		}
		return func() {}
	}
	if daemonMode {
		return func() {}
	}

	go func() {
		spec := daemonpkg.DefaultDaemonSpec()
		// Auto-started daemons reap themselves after the idle window.
		spec.Env = append(spec.Env, "SPROUT_DAEMON_IDLE_TIMEOUT="+defaultDaemonIdleTimeout.String())
		// Distinguishes this silent, best-effort background spawn from an
		// explicit `sprout agent -d` / `sprout service start`. createChatAgent
		// uses this to skip the eager local-model preload: nothing routes real
		// agent traffic through an auto-started daemon yet, so preloading here
		// only duplicates GPU/memory work the foreground process is already
		// doing and competes with it for the same GPU — the direct cause of a
		// daemon spawn that never passes its health check within StartTimeout.
		spec.Env = append(spec.Env, "SPROUT_DAEMON_AUTOSTARTED=1")

		already, err := daemonpkg.EnsureDaemon(ctx, spec)
		if err != nil {
			if errors.Is(err, daemonpkg.ErrDaemonDisabled) {
				return // escape hatch — silent by design
			}
			// Fallback: continue in-process. The daemon is an optimization,
			// not a requirement; sprout must always work.
			console.GlyphWarning.Fprintf(os.Stderr,
				"daemon auto-start failed (%v); continuing in-process\n", err)
			return
		}
		if msg := daemonStartNotice(already, spec.DaemonURL); msg != "" {
			console.GlyphDim.Print(msg)
		}
	}()

	// P2 has no connection to register; P3/P4 will Add/Remove on the
	// lifecycle as the CLI opens/closes daemon sessions.
	return func() {}
}

// daemonStartNotice is the transcript line for the auto-start outcome. A
// daemon that was already running changed nothing for this session, so it
// gets none.
func daemonStartNotice(already bool, url string) string {
	if already {
		return ""
	}
	return fmt.Sprintf("background daemon started at %s (idle timeout %s)", url, defaultDaemonIdleTimeout)
}
