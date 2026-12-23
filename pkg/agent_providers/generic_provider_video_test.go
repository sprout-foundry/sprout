package providers

import (
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/modelcontract"
)

func TestModelInfoVideoVerdict(t *testing.T) {
	if v, k := ModelInfoVideoVerdict(ModelInfo{Tags: []string{"video"}}); !v || !k {
		t.Fatalf("video tag: %v %v", v, k)
	}
	if v, k := ModelInfoVideoVerdict(ModelInfo{Tags: []string{"vision"}}); k || v {
		t.Fatal("vision alone is not a video verdict")
	}
	if v, k := ModelInfoVideoVerdict(ModelInfo{Tags: []string{"text-only"}}); !k || v {
		t.Fatal("text-only must veto video")
	}
	if _, k := ModelInfoVideoVerdict(ModelInfo{Tags: []string{"coding"}}); k {
		t.Fatal("unrelated tags unknown")
	}
}

func TestBuildMultiModalContentVideoPart(t *testing.T) {
	p := &GenericProvider{}
	out := p.buildMultiModalContent("describe this clip", []api.ImageData{{Base64: "AAAA", Type: "video/mp4"},
		{Base64: "BBBB", Type: "image/png"},
	})
	parts, ok := out.([]map[string]interface{})
	if !ok || len(parts) != 3 {
		t.Fatalf("unexpected parts: %#v", out)
	}
	vp, ok := parts[0]["video_url"].(map[string]interface{})
	if !ok || !strings.HasPrefix(vp["url"].(string), "data:video/mp4;base64,") {
		t.Fatalf("video part wrong: %#v", parts[0])
	}
	if parts[1]["type"] != "image_url" || parts[2]["type"] != "text" {
		t.Fatalf("image/text order wrong: %#v", parts)
	}
}

func TestCapabilitiesVideoRoundTrip(t *testing.T) {
	c := modelcontract.CapabilitiesFromTags([]string{"vision", "video", "tools"})
	if !modelcontract.IsTrue(c.Video) || !modelcontract.IsTrue(c.Vision) {
		t.Fatal("video tag not parsed")
	}
	tags := modelcontract.CapabilityTags(c)
	found := false
	for _, t := range tags {
		if t == "video" {
			found = true
		}
	}
	if !found {
		t.Fatalf("video tag not rendered: %v", tags)
	}
}
