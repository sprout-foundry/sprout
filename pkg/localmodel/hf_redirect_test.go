package localmodel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// A private repo's resolve 302s to a CDN host. The stdlib drops
// Authorization when the host changes, which turns the CDN's answer into a
// 404 — the token has to be re-attached, but only to HF's own hosts.
func TestHFForwardToken(t *testing.T) {
	t.Setenv("HF_TOKEN", "hf_test_token")

	mk := func(host string) (*http.Request, []*http.Request) {
		first, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://huggingface.co/org/m/resolve/main/f", nil)
		first.Header.Set("Authorization", "Bearer hf_test_token")
		next, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://"+host+"/x", nil)
		return next, []*http.Request{first}
	}

	cases := []struct {
		name string
		host string
		ok   bool
	}{
		{"hf cdn", "us.aws.cdn.hf.co", true},
		{"api host", "huggingface.co", true},
		{"third party", "evil.example.com", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			next, via := mk(c.host)
			err := hfForwardToken(next, via)
			if !c.ok {
				if err == nil {
					t.Fatal("token must be refused for a non-HF redirect target")
				}
				if next.Header.Get("Authorization") != "" {
					t.Fatal("refused redirect must not carry the token")
				}
				return
			}
			if err != nil {
				t.Fatalf("hfForwardToken: %v", err)
			}
			if got := next.Header.Get("Authorization"); got != "Bearer hf_test_token" {
				t.Fatalf("Authorization = %q, want it forwarded", got)
			}
		})
	}

	t.Run("no token, no error", func(t *testing.T) {
		next, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://evil.example.com/x", nil)
		first, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://huggingface.co/x", nil)
		if err := hfForwardToken(next, []*http.Request{first}); err != nil {
			t.Fatalf("no token to leak; got %v", err)
		}
	})

	// The test harness redirects within one httptest host; that must keep
	// working with a token set, or every download test breaks under HF_TOKEN.
	t.Run("same host allowed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/start" {
				http.Redirect(w, r, "/cdn/f", http.StatusFound) //nolint:gosec // G710: redirect within the test server
				return
			}
			if got := r.Header.Get("Authorization"); got != "Bearer hf_test_token" {
				t.Errorf("hop 2 Authorization = %q", got)
			}
			_, _ = w.Write([]byte("ok"))
		}))
		defer srv.Close()
		req, _ := hfNewRequest(context.Background(), http.MethodGet, srv.URL+"/start")
		resp, err := hfHTTPClient.Do(req)
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d", resp.StatusCode)
		}
	})

	t.Run("redirect chain capped", func(t *testing.T) {
		next, via := mk("huggingface.co")
		for i := 0; i < 10; i++ {
			via = append(via, via[0])
		}
		if err := hfForwardToken(next, via); err == nil {
			t.Fatal("10+ redirects must stop")
		}
	})
}

// The hfCLI cache token must never be read by the downloader: it only
// honours HF_TOKEN, so a test env that leaks the cache can't authenticate
// as the wrong account.
func TestHFRequestOnlyUsesEnvToken(t *testing.T) {
	t.Setenv("HF_TOKEN", "")
	_ = os.Setenv("HUGGING_FACE_HUB_TOKEN", "hf_must_not_be_used")
	t.Cleanup(func() { _ = os.Unsetenv("HUGGING_FACE_HUB_TOKEN") })
	req, err := hfNewRequest(context.Background(), http.MethodGet, "https://huggingface.co/x")
	if err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("Authorization"); got != "" {
		t.Fatalf("Authorization = %q; only HF_TOKEN is honoured", got)
	}
}
