package tools

import (
	"context"
	"testing"
)

type fakeExtractor struct {
	frames [][]byte
	dur    float64
	err    error
}

func (f fakeExtractor) ExtractFrames(_ context.Context, _ string, _ int) ([][]byte, error) {
	return f.frames, f.err
}
func (f fakeExtractor) Duration(_ context.Context, _ string) (float64, error) { return f.dur, f.err }

func TestVideoLimitsAndWarning(t *testing.T) {
	if _, err := CheckVideo("x.mp4", MaxVideoBytes+1); err == nil {
		t.Fatal("expected oversize error")
	}
	if _, err := CheckVideo("x.mp4", 1); err != nil {
		t.Fatal(err)
	}
	if WarningForDuration(10) != "" || WarningForDuration(45) == "" {
		t.Fatal("duration warning threshold wrong")
	}
}

func TestFrameExtractorSeam(t *testing.T) {
	orig := NewFrameExtractor()
	defer SetFrameExtractorForTest(orig)
	SetFrameExtractorForTest(fakeExtractor{frames: [][]byte{[]byte("a"), []byte("b")}})
	got, err := NewFrameExtractor().ExtractFrames(context.Background(), "x.mp4", 4)
	if err != nil || len(got) != 2 {
		t.Fatalf("fake extractor: got %v err %v", got, err)
	}
}

func TestFFmpegExtractorUnavailableShape(t *testing.T) {
	// With ffmpeg present this succeeds only on real media; the contract
	// under test is the error type, exercised via a missing-file call
	// (non-nil error, never a panic). Availability check is explicit.
	if _, err := (FFmpegExtractor{}).ExtractFrames(context.Background(), "/nonexistent.mp4", 2); err == nil {
		t.Fatal("expected error for missing input")
	}
}
