package api

import "testing"

func TestVideoHelpers(t *testing.T) {
	for p, want := range map[string]string{".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".avi": "", "clip.MP4": "video/mp4"} {
		if got := VideoMIMEForPath(p); got != want {
			t.Errorf("VideoMIMEForPath(%q)=%q want %q", p, got, want)
		}
		if IsVideoExtension(p) != (want != "") {
			t.Errorf("IsVideoExtension(%q) mismatch", p)
		}
	}
	msgs := []Message{{Role: "user", Content: "hi", Images: []ImageData{{Type: "video/mp4", Base64: "x"}, {Type: "image/png", Base64: "y"}}}}
	if !MessagesHaveVideos(msgs) {
		t.Fatal("expected video present")
	}
	stripped := StripVideosWithNote(msgs)
	if len(stripped[0].Images) != 1 || stripped[0].Images[0].Type != "image/png" {
		t.Fatalf("strip wrong: %+v", stripped[0].Images)
	}
	if len(msgs[0].Images) != 2 {
		t.Fatal("input mutated")
	}
	if SupportsVideo(nil) {
		t.Fatal("nil client must not support video")
	}
}
