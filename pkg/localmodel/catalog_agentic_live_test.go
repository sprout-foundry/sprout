//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sprout-foundry/sinter/llm/catalog"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveCatalogAgentic runs the agentic battery against every installed
// catalog model the machine can run: each must call tools correctly,
// stay well-formed, recover from a tool error, and — when it has vision —
// describe an image. This is the release gate for "sprout works with
// each model in the catalog". SPROUT_LIVE_AGENTIC=1 enables it;
// SPROUT_LIVE_AGENTIC_MODELS limits the set (comma-separated names).
func TestLiveCatalogAgentic(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_AGENTIC") != "1" {
		t.Skip("SPROUT_LIVE_AGENTIC not set")
	}
	ram := tensorTotalSystemRAM()
	var names []string
	for _, tm := range catalog.TieredCatalogForRAM(ram) {
		if tm.Status == catalog.TierBlocked {
			continue
		}
		names = append(names, tm.Model.Name)
	}
	if v := os.Getenv("SPROUT_LIVE_AGENTIC_MODELS"); v != "" {
		names = strings.Split(v, ",")
	}

	type report struct {
		name        string
		passed, ran int
		wellFormed  int
		vision      string
		skippedWhy  string
	}
	var reports []report
	for _, name := range names {
		st, err := ResolveModelID(name)
		if err != nil || !st.Installed {
			reports = append(reports, report{name: name, skippedWhy: "not installed"})
			t.Logf("%-16s not installed, skipping", name)
			continue
		}
		p := GetLocalProvider()
		if err := p.SetModel(name); err != nil {
			t.Errorf("%s: SetModel: %v", name, err)
			continue
		}
		rep := report{name: name}
		scenarios := append(agenticScenarios(), agenticScenariosWithImages()...)
		for _, sc := range scenarios {
			if len(sc.images) > 0 && !p.SupportsVision() {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			r := runAgenticScenario(ctx, p, sc)
			cancel()
			rep.ran++
			if r.OK {
				rep.passed++
			}
			if r.WellFormed {
				rep.wellFormed++
			}
			status := "ok"
			if !r.OK {
				status = "FAIL"
			}
			t.Logf("%-16s %-18s %-4s progress=%d/%d wellFormed=%v turns=%d invalid=%d %s",
				name, sc.name, status, r.Progress, r.Want, r.WellFormed, r.Turns, r.InvalidCalls, firstErr(r))
		}
		// One plain vision question per vision model: the red-square check
		// the LFM3 vision suite uses, so a model that never saw an image in
		// the scripted scenarios is still covered.
		if p.SupportsVision() {
			rep.vision = "FAIL"
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			resp, err := p.SendChatRequest(ctx, []api.Message{
				{Role: "user", Content: "What color is this image? Answer with one word.", Images: []api.ImageData{{URL: pngDataURL(colorRGBA(220, 30, 30, 255))}}},
			}, nil, "", true)
			cancel()
			if err == nil && strings.Contains(strings.ToLower(resp.Choices[0].Message.Content), "red") {
				rep.vision = "ok"
			}
		}
		_ = p.SetModel("")
		reports = append(reports, rep)
		t.Logf("%-16s passed %d/%d wellFormed %d/%d vision=%s", name, rep.passed, rep.ran, rep.wellFormed, rep.ran, rep.vision)
	}

	for _, r := range reports {
		if r.skippedWhy != "" {
			continue
		}
		if r.ran == 0 {
			t.Errorf("%s: no scenarios ran", r.name)
			continue
		}
		if r.passed != r.ran {
			t.Errorf("%s: passed %d/%d scenarios", r.name, r.passed, r.ran)
		}
		if r.wellFormed != r.ran {
			t.Errorf("%s: well-formed %d/%d scenarios", r.name, r.wellFormed, r.ran)
		}
		if r.vision == "FAIL" {
			t.Errorf("%s: vision check failed", r.name)
		}
	}
}
