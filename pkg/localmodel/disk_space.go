package localmodel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// diskHeadroom is kept free after a download so the machine stays usable:
// the OS, swap and the model's own KV-cache working set all need space
// on the same volume. A download that would leave less than this is
// refused unless SPROUT_ALLOW_LOW_DISK=1 is set.
const diskHeadroom = 2 * 1024 * 1024 * 1024

// ErrInsufficientDisk is returned when the models volume lacks the space
// for a download plus headroom. Callers surface it verbatim: it already
// names the model, the bytes needed and the bytes free.
var ErrInsufficientDisk = errors.New("insufficient disk space")

// insufficientDiskError carries the numbers behind ErrInsufficientDisk so
// a UI can render its own message from the same figures.
type insufficientDiskError struct {
	Model    string
	Need     uint64
	Free     uint64
	Download uint64
	Headroom uint64
}

func (e *insufficientDiskError) Error() string {
	return fmt.Sprintf("%s needs %s of free disk space (%s download + %s headroom) but %s has %s free — free up space or set SPROUT_ALLOW_LOW_DISK=1 to download anyway",
		e.Model, formatGB(e.Need), formatGB(e.Download), formatGB(e.Headroom), modelsVolumeLabel(), formatGB(e.Free))
}

func (e *insufficientDiskError) Unwrap() error { return ErrInsufficientDisk }

// checkDiskSpace reports whether the volume that will receive a download
// into targetDir can hold downloadBytes plus headroom. targetDir need not
// exist yet: the nearest existing ancestor is stat'ed, which is the same
// volume the files will land on unless a mount sits in between (a rare
// layout the download itself would surface anyway). An unknown size (0)
// or an unavailable stat is not an error: the download proceeds and fails
// on its own if space runs out, which is the behaviour every model had
// before this check existed.
func checkDiskSpace(targetDir, model string, downloadBytes uint64) error {
	if downloadBytes == 0 || os.Getenv("SPROUT_ALLOW_LOW_DISK") == "1" {
		return nil
	}
	probe := targetDir
	for {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return nil // no existing ancestor: nothing to stat
		}
		probe = parent
	}
	free, err := freeDiskBytes(probe)
	if err != nil {
		return nil
	}
	need := downloadBytes + diskHeadroom
	if need < downloadBytes {
		return nil // overflow: an absurd size, not a real download
	}
	if free >= need {
		return nil
	}
	return &insufficientDiskError{Model: model, Need: need, Free: free, Download: downloadBytes, Headroom: diskHeadroom}
}

// DiskHeadroom is the space checkDiskSpace keeps free after a download;
// UIs use it to arrive at the same fits-on-disk verdict.
func DiskHeadroom() uint64 { return diskHeadroom }

// CheckDiskSpace is the exported pre-flight for callers that announce a
// download before starting it: refuse here, before the "Downloading…"
// line, so the user never sees a download that cannot begin. targetDir is
// where the download will land.
func CheckDiskSpace(targetDir, model string, downloadBytes uint64) error {
	return checkDiskSpace(targetDir, model, downloadBytes)
}

// DiskSpaceFor returns the free bytes on the models volume, or false when
// the figure is unavailable. UIs use it to explain a refused download up
// front rather than after the user clicks.
func DiskSpaceFor(modelsDir string) (uint64, bool) {
	dir := modelsDir
	if dir == "" {
		dir = DefaultModelsDir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, false
	}
	free, err := freeDiskBytes(dir)
	if err != nil {
		return 0, false
	}
	return free, true
}

func modelsVolumeLabel() string {
	root := DefaultModelsDir
	for {
		parent := filepath.Dir(root)
		if parent == root {
			return root
		}
		root = parent
	}
}

// FormatBytes renders a byte count for people (B, KB, MB, GB). The one
// formatter for download sizes, progress and disk figures so the UI and
// the CLI never disagree about what "GB" means.
func FormatBytes(n int64) string {
	const unit = 1024
	switch {
	case n < unit:
		return fmt.Sprintf("%d B", n)
	case n < unit*unit:
		return fmt.Sprintf("%.1f KB", float64(n)/unit)
	case n < unit*unit*unit:
		return fmt.Sprintf("%.1f MB", float64(n)/(unit*unit))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(unit*unit*unit))
	}
}

func formatGB(b uint64) string { return FormatBytes(int64(b)) }
