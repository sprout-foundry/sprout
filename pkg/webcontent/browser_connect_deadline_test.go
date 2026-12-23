//go:build !js

package webcontent

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// TestConnectBrowserHonoursDeadline is a regression test for a browser
// that accepted the debug websocket but never answered the handshake:
// rod.New() defaults to context.Background(), so Connect() ignored the
// caller's renderTimeout and blocked forever. The control URL must
// inherit the caller's context.
func TestConnectBrowserHonoursDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	// Accept and hold connections without answering the handshake.
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	closeAll := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	}
	defer closeAll()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	browser, err := connectBrowserBounded(ctx, "ws://"+ln.Addr().String()+"/devtools/browser/test", closeAll)
	if err == nil || browser != nil {
		t.Fatalf("expected connect to fail against a silent server, got browser=%v err=%v", browser, err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("connect ignored caller deadline: took %v", elapsed)
	}
}
