//go:build !js

// Package webui provides React web server with embedded assets

package webui

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"

	"github.com/sprout-foundry/sprout/pkg/updatecheck"
)

const (
	clientContextCleanupInterval = 5 * time.Minute
	clientContextMaxIdle         = 30 * time.Minute
)

// Start starts the web server
func (ws *ReactWebServer) Start(ctx context.Context) error {
	mux := ws.setupRoutes(ctx)

	// Build the middleware chain from inside out:
	//   mux ← securityHeaders ← userID ← authToken ← cookieSync ← CORS
	//
	// CORS must be the outermost wrapper so that Access-Control-* headers
	// appear on every response, including auth errors and preflight OPTIONS.
	//
	// cookieSync sits just inside CORS so it can read the resolved client ID
	// and write the cookie on every response. The cookie is essential for
	// cross-origin session persistence (Cloudflare Pages + tunnel) where
	// custom headers are not preserved across page reloads.
	// The mount prefix is stripped before routing so a proxy that forwards
	// the prefixed path and one that strips it behave identically.
	handler := securityHeadersMiddleware(ws.basePathMiddleware(gitDirMiddleware(mux)))
	handler = ws.userActivityMiddleware(handler)

	// Wrap with user ID extraction middleware for service mode
	if ws.serviceMode && ws.trustedUserHeader != "" {
		inner := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := ws.contextWithUserID(r.Context(), r)
			r = r.WithContext(ctx)
			inner.ServeHTTP(w, r)
		})
	}

	// Wrap with auth token middleware for write endpoints
	handler = authTokenMiddleware(ws.authToken)(handler)

	// cookieSync must wrap authToken so that the cookie is set on every
	// response (including auth error responses). It must also be inside
	// CORS so the Set-Cookie header appears alongside CORS headers.
	handler = cookieSyncMiddleware()(handler)

	// CORS must be the LAST (outermost) wrapper. It handles cross-origin
	// requests from Cloudflare Pages / other origins and must apply to all
	// responses including auth errors, security headers, and preflight OPTIONS.
	handler = corsMiddleware(ws.bindAddr, ws.normalizedAllowedOrigins)(handler)

	ws.server = &http.Server{
		Addr:    formatListenAddr(ws.bindAddr, ws.port),
		Handler: handler,
	}

	var listener net.Listener
	var err error

	if ws.socketPath != "" {
		// Unix socket mode
		// Check for stale socket file: try to dial it to see if something is already listening
		if _, statErr := os.Stat(ws.socketPath); statErr == nil {
			dialConn, dialErr := net.Dial("unix", ws.socketPath)
			if dialErr != nil {
				// Dial failed — nothing is listening, so remove the stale socket file
				os.Remove(ws.socketPath)
			} else {
				// Dial succeeded — something IS listening on this socket
				dialConn.Close()
				return fmt.Errorf("failed to bind web server on unix socket %s: address already in use", ws.socketPath)
			}
		}

		listener, err = net.Listen("unix", ws.socketPath)
		if err != nil {
			return fmt.Errorf("failed to bind web server on unix socket %s: %w", ws.socketPath, err)
		}
		// Set restrictive permissions (owner read/write only)
		if chmodErr := os.Chmod(ws.socketPath, 0600); chmodErr != nil {
			listener.Close()
			return fmt.Errorf("failed to set permissions on unix socket %s: %w", ws.socketPath, chmodErr)
		}
	} else {
		// TCP mode
		listener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", ws.server.Addr)
		if err != nil {
			return fmt.Errorf("failed to bind web server on %s: %w", ws.server.Addr, err)
		}

		// When the configured port is 0, the OS assigns a random free port.
		// Capture the actual port from the listener so GetPort() and logging
		// report the real value.
		if ws.port == 0 {
			actualPort := listener.Addr().(*net.TCPAddr).Port
			ws.port = actualPort
			ws.server.Addr = formatListenAddr(ws.bindAddr, actualPort)
		}
	}

	ws.mutex.Lock()
	if ws.isRunning {
		ws.mutex.Unlock()
		listener.Close()
		return fmt.Errorf("web server is already running")
	}
	ws.listener = listener
	ws.isRunning = true
	ws.mutex.Unlock()

	// The preview origin is best-effort: if the loopback bind fails, the HTML
	// preview falls back to a srcDoc iframe rather than the server refusing to
	// start. See preview_origin.go.
	if ws.previewOrigin == nil {
		ws.previewOrigin = newPreviewOrigin()
	}
	if err := ws.previewOrigin.start(ws.projectFolder); err != nil {
		ws.log().Warn("preview origin unavailable; HTML preview falls back to srcDoc", slog.Any("err", err))
	}

	// Start server in goroutine
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ws.log().Error("web server goroutine panicked", slog.Any("panic", r))
			}
		}()
		if ws.socketPath != "" {
			ws.log().Info("web UI starting on Unix socket", slog.String("socket_path", ws.socketPath))
		} else {
			ws.log().Info("web UI starting", slog.String("address", DisplayAddr(ws.bindAddr)), slog.Int("port", ws.port))
		}
		if err := ws.server.Serve(listener); err != nil && !isExpectedServerCloseError(err) {
			ws.log().Error("web server failed", slog.Any("err", err))
		}
	}()

	// Only start background workers once per ReactWebServer instance.
	// The supervisor may call Start/Shutdown multiple times during the
	// process lifetime; these long-lived goroutines use the parent context
	// and should not be re-spawned on each Start.
	ws.startOnce.Do(func() {
		ws.serverCtx.Store(ctx)

		go ws.startClientContextCleanupWorker(ctx, clientContextCleanupInterval, clientContextMaxIdle)

		// Start terminal session cleanup worker (every 5 minutes, timeout 30 minutes, background timeout 2 hours)
		ws.terminalManager.StartCleanupWorker(ctx, 5*time.Minute, 30*time.Minute, 2*time.Hour)
		// Wire background-session lifecycle events to the WS outbound path.
		ws.installSessionUpdateHook(ws.terminalManager) // Start heartbeat monitor to detect and cancel stale connections with active queries
		go ws.startHeartbeatMonitor(ctx)

		// Stamp and buffer agent-published chat events (which bypass
		// publishClientEventWithChat) for WebSocket reattach replay.
		ws.installRunBufferStamping()

		// Record hosted-preview registrations:
		// the agent's register_preview_port tool publishes preview_port_registered
		// on the shared bus; this subscriber keeps the active hosted preview on
		// the server so /api/preview/status reports the platform URL.
		ws.startHostedPreviewSubscriber()

		// SP-108: Start wakeup poller for auto-resume on background completions.
		go ws.startWakeupPoller(ctx, 2*time.Second)

		// Keep the shared update-check cache fresh for daemon-only usage
		// (browser sessions without any interactive CLI run). Throttled
		// internally; respects the disable knob when the agent has config.
		if !ws.updateCheckSkipped() {
			go updatecheck.RefreshMaybe(ctx, time.Now())
		}
	})

	// Evict idle language server sessions (gopls, TypeScript worker) every 5 minutes.
	startSemanticEviction(ctx)

	// Start file watcher for detecting external changes to open files.
	ws.fileWatcher.start(ctx)

	// Wait for context cancellation
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ws.log().Error("shutdown watcher goroutine panicked", slog.Any("panic", r))
			}
		}()
		<-ctx.Done()
		ws.Shutdown()
	}()

	return nil
}

// Shutdown gracefully shuts down the web server
func (ws *ReactWebServer) Shutdown() error {
	ws.mutex.Lock()
	if !ws.isRunning {
		ws.mutex.Unlock()
		return nil
	}
	ws.isRunning = false
	listener := ws.listener
	ws.listener = nil
	ws.mutex.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Stop the file watcher.
	ws.fileWatcher.stop()

	// Stop the preview origin listener.
	if ws.previewOrigin != nil {
		ws.previewOrigin.stop()
	}

	// Clean up LSP manager (closes all language server processes)
	if ws.lspManager != nil {
		ws.lspManager.Cleanup()
	}

	// Close all WebSocket connections
	ws.connections.Range(func(conn, value interface{}) bool {
		if wsConn, ok := conn.(*websocket.Conn); ok {
			wsConn.Close()
		}
		return true
	})

	ws.shutdownSSHSessions()

	// Let any agent released during this session finish flushing history
	// before the process goes away.
	ws.waitForAgentTeardown()

	// Close all terminal sessions to clean up PTY processes.
	if err := ws.terminalManager.CloseAllSessions(); err != nil {
		ws.log().Warn("terminal session shutdown failed", slog.Any("err", err))
	}
	ws.log().Info("all terminal sessions closed")

	// Stop any preview dev servers the managers started:
	// they are owned child processes that would otherwise
	// outlive the daemon and hold the dev port.
	ws.stopPreviewManagers()

	// Forget the active hosted preview: it is
	// in-memory state derived from agent events and must not survive a
	// process restart.
	ws.clearHostedPreview()

	// Stop the local LLM server if it was running. The server is a detached
	// process that survives CLI sessions, but when the daemon shuts down
	// explicitly we release its GPU memory.
	stopLocalLLMServer(ws.log())

	if listener != nil {
		_ = listener.Close()
	}

	// Remove the Unix socket file if we were using one
	if ws.socketPath != "" {
		os.Remove(ws.socketPath)
	}

	if err := ws.server.Shutdown(ctx); err != nil && !isExpectedServerCloseError(err) {
		return fmt.Errorf("shutdown web server: %w", err)
	}
	return nil
}
