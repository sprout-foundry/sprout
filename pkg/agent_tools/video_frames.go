package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Video limits (#368).
const (
	MaxVideoBytes    = 20 * 1024 * 1024 // inline video size cap
	VideoWarnSeconds = 30.0             // duration above which a clip is flagged
	VideoFrameCount  = 4                // evenly spaced frames for image-only models
)

// ErrFFmpegUnavailable is returned when no ffmpeg/ffprobe is on PATH.
var ErrFFmpegUnavailable = fmt.Errorf("ffmpeg is required to extract frames from video but was not found on PATH")

// FrameExtractor extracts evenly spaced frames (JPEG bytes) from a clip.
// Injectable so tests substitute a fake; production uses ffmpeg.
type FrameExtractor interface {
	ExtractFrames(ctx context.Context, path string, count int) ([][]byte, error)
	Duration(ctx context.Context, path string) (float64, error)
}

// FFmpegExtractor uses ffmpeg/ffprobe via PATH lookup.
type FFmpegExtractor struct{}

func (FFmpegExtractor) Duration(ctx context.Context, path string) (float64, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return 0, ErrFFmpegUnavailable
	}
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", // #nosec G204 -- fixed "ffprobe" binary, LookPath-verified above; path is an argument, not the executable
		"-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe duration: %w", err)
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("parse ffprobe duration: %w", err)
	}
	return d, nil
}

// ExtractFrames pulls count evenly spaced JPEG frames. When the duration
// is known it uses fps=count/duration for true even spacing; otherwise
// it falls back to fps=1 capped at count frames.
func (f FFmpegExtractor) ExtractFrames(ctx context.Context, path string, count int) ([][]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, ErrFFmpegUnavailable
	}
	if count < 1 {
		count = 1
	}
	vf := "fps=1"
	if dur, derr := f.Duration(ctx, path); derr == nil && dur > 0 {
		vf = fmt.Sprintf("fps=%s", strconv.FormatFloat(float64(count)/dur, 'f', 6, 64))
	}
	dir, err := os.MkdirTemp("", "sprout-video-frames-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir for frames: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	pattern := filepath.Join(dir, "frame-%03d.jpg")
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", // #nosec G204 -- fixed "ffmpeg" binary, LookPath-verified above; path/pattern are arguments, not the executable
		"-i", path, "-vf", vf, "-frames:v", strconv.Itoa(count), "-q:v", "3", pattern)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg frame extraction: %w", err)
	}
	var frames [][]byte
	for i := 1; i <= count; i++ {
		b, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("frame-%03d.jpg", i)))
		if err == nil {
			frames = append(frames, b)
		}
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("ffmpeg produced no frames for %s", path)
	}
	return frames, nil
}

// NewFrameExtractor returns the production extractor. Override in tests
// via SetFrameExtractorForTest; the seam exists so frame fallback is
// testable without ffmpeg installed.
var frameExtractor FrameExtractor = FFmpegExtractor{}

// NewFrameExtractor returns the configured extractor.
func NewFrameExtractor() FrameExtractor { return frameExtractor }

// SetFrameExtractorForTest replaces the extractor (tests only).
func SetFrameExtractorForTest(f FrameExtractor) { frameExtractor = f }

// CheckVideo returns an error for oversize clips.
func CheckVideo(path string, size int64) (string, error) {
	if size > MaxVideoBytes {
		return "", fmt.Errorf("video file too large (%d bytes, max %d bytes): %s", size, MaxVideoBytes, path)
	}
	return "", nil
}

// WarningForDuration returns a warning for clips over VideoWarnSeconds.
func WarningForDuration(duration float64) string {
	if duration > VideoWarnSeconds {
		return fmt.Sprintf("[WARN] Clip is %.0fs long (>%.0fs); only the first %d frames / the clip as sent will be shown to the model. Consider a shorter clip.", duration, VideoWarnSeconds, VideoFrameCount)
	}
	return ""
}
