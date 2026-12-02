//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveLocalModelSpeed measures prefill and decode throughput for each
// installed catalog model through the real provider on one prompt shape,
// so the catalog's speed copy rests on numbers from the same harness
// rather than from different sessions. Time to first token is the
// prefill; the rest of the turn is decode. SPROUT_LIVE_SPEED=1 enables
// it; SPROUT_LIVE_SPEED_MODELS limits the set (comma-separated catalog
// names). Results are logged and written to SPROUT_LIVE_SPEED_OUT as
// "model prefill_tok_s decode_tok_s" lines.
func TestLiveLocalModelSpeed(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_SPEED") != "1" {
		t.Skip("SPROUT_LIVE_SPEED not set")
	}
	all := []string{"lfm3-vl-2b", "qwen3.5-4b", "qwen3.5-9b", "inkling-2-mini", "qwen3.8-27b", "qwen3.6-35b-a3b"}
	if v := os.Getenv("SPROUT_LIVE_SPEED_MODELS"); v != "" {
		all = strings.Split(v, ",")
	}
	sysPrompt := readLitePrompt(t)
	// ~1.5K-token user turn: long enough for prefill to dominate its own
	// measurement, short enough that every model fits the KV cache.
	user := strings.Repeat("func helper() error { if err := doThing(); err != nil { return err }; return nil }\n\n", 60) +
		"\nExplain what the code above does, then list three ways to improve it. Be thorough."
	msgs := func() []api.Message {
		return []api.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: user},
		}
	}

	var lines []string
	for _, id := range all {
		st, err := ResolveModelID(id)
		if err != nil || !st.Installed {
			t.Logf("%s: not installed, skipping", id)
			continue
		}
		p := GetLocalProvider()
		if err := p.SetModel(id); err != nil {
			t.Fatalf("%s: SetModel: %v", id, err)
		}
		// Turn 1 warms the system prefix and compiles decode kernels; turn
		// 2 is the measured, realistic agent turn (delta prefill over a
		// cached prefix, then decode).
		for turn := 0; turn < 2; turn++ {
			var start, first time.Time
			var tokens int
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			start = time.Now()
			resp, err := p.SendChatRequestStream(ctx, msgs(), nil, "", true, func(content, contentType string) {
				if contentType == "content" && content != "" && first.IsZero() {
					first = time.Now()
				}
				if contentType == "content" {
					tokens++
				}
			})
			cancel()
			if err != nil {
				t.Fatalf("%s turn %d: %v", id, turn, err)
			}
			end := time.Now()
			if turn == 0 {
				continue
			}
			promptToks := resp.Usage.PromptTokens
			// The stream path reports 0 completion tokens; the callback
			// count is the real number of decoded text tokens.
			decodeToks := tokens
			prefillSecs := first.Sub(start).Seconds()
			decodeSecs := end.Sub(first).Seconds()
			if first.IsZero() || prefillSecs <= 0 || decodeSecs <= 0 || decodeToks < 2 {
				t.Fatalf("%s: degenerate timing (prefill %.2fs, decode %.2fs, %d tok, %d callbacks)",
					id, prefillSecs, decodeSecs, decodeToks, tokens)
			}
			pt := float64(promptToks) / prefillSecs
			dt := float64(decodeToks-1) / decodeSecs
			t.Logf("%-16s prefill %6.0f tok/s (%d tok, %.2fs)   decode %5.1f tok/s (%d tok, %.1fs)",
				id, pt, promptToks, prefillSecs, dt, decodeToks, decodeSecs)
			lines = append(lines, fmt.Sprintf("%s %.1f %.1f", id, pt, dt))
		}
		_ = p.SetModel("")
	}
	if out := os.Getenv("SPROUT_LIVE_SPEED_OUT"); out != "" && len(lines) > 0 {
		_ = os.WriteFile(out, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	}
}
