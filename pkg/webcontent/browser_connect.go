//go:build !js

package webcontent

import (
	"context"
	"fmt"
	"time"

	"github.com/go-rod/rod"
)

// connectBrowser builds a rod client for an already-launched browser
// whose lifetime belongs to the renderer's cache, not to one call: a
// per-call deadline must still bound Connect() (rod's websocket
// handshake reads the response without consulting ctx), but it must not
// be baked into the cached handle, or every CDP call on a later call
// inherits a deadline that has already expired.
func connectBrowser(controlURL string) *rod.Browser {
	return rod.New().ControlURL(controlURL)
}

// connectBrowserBounded connects with a child deadline enforced even
// though rod's websocket handshake reads the response without
// consulting ctx. On deadline expiry kill() (the launcher's Kill, which
// terminates the browser process) is invoked to close the connection
// and unblock the handshake; the connect then reports the deadline
// error instead of hanging the caller past its bound. The returned
// browser is re-based on context.Background(): the deadline bounded
// this connect only.
func connectBrowserBounded(ctx context.Context, controlURL string, kill func()) (*rod.Browser, error) {
	type result struct {
		browser *rod.Browser
		err     error
	}
	done := make(chan result, 1)
	go func() {
		browser := connectBrowser(controlURL).Context(ctx)
		done <- result{browser: browser, err: browser.Connect()}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.browser.Context(context.Background()), nil
	case <-ctx.Done():
		if kill != nil {
			kill()
		}
		// Killing the process closes the websocket and unblocks the
		// handshake goroutine; wait briefly for it to surface the
		// error, then give up rather than hold the caller hostage.
		select {
		case r := <-done:
			if r.err != nil {
				return nil, r.err
			}
			return r.browser.Context(context.Background()), nil
		case <-time.After(2 * time.Second):
			return nil, fmt.Errorf("browser connect: %w", ctx.Err())
		}
	}
}
