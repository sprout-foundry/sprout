package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A stream that keeps sending outlasts chunk_timeout_ms: only a silence ends
// it, never its length.
func TestStreamOutlastsChunkTimeout(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 8; i++ {
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"))
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	})
	p, _ := newStreamingTestProvider(t, handler, 5000, 200)
	p.config.Streaming.IdleChunkTimeoutMs = 1000

	resp, err := p.SendChatRequestStream(context.Background(), nil, nil, "", false, nil)
	if err != nil {
		t.Fatalf("a stream still sending was cut: %v", err)
	}
	if got := resp.Choices[0].Message.Content; got != "aaaaaaaa" {
		t.Fatalf("content = %q, want the whole stream", got)
	}
}

// The response headers must arrive within the first-chunk deadline.
func TestStreamHeaderWaitIsBounded(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	p, _ := newStreamingTestProvider(t, handler, 300, 0)

	start := time.Now()
	_, err := p.SendChatRequestStream(context.Background(), nil, nil, "", false, nil)
	if err == nil {
		t.Fatal("expected an error from a server that never answers")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("header wait cut after %v", elapsed)
	}
}

// A streaming request answered with a plain JSON body that stalls is cut by
// the first-chunk deadline.
func TestStreamJSONBodyStallIsBounded(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[`))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	p, _ := newStreamingTestProvider(t, handler, 300, 0)

	start := time.Now()
	_, err := p.SendChatRequestStream(context.Background(), nil, nil, "", false, nil)
	if err == nil || !strings.Contains(err.Error(), "non-streamed JSON") {
		t.Fatalf("err = %v, want the JSON body read to fail", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("stalled JSON body cut after %v", elapsed)
	}
}
