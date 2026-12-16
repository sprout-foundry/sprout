//go:build !js && windows

package webcontent

import (
	"math"

	"golang.org/x/sys/windows"
)

// terminateProcess kills the Chromium process tree. The headed launcher sets
// CREATE_NEW_PROCESS_GROUP, so killing the main PID leaves any children behind;
// a full group-kill is not available on Windows, so we terminate the process
// handle directly. A no-op when the PID is non-positive.
func terminateProcess(pid int) {
	if pid <= 0 || pid > math.MaxUint32 {
		return
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, true, uint32(pid)) //nolint:gosec // G115: guarded above by the MaxUint32 check
	if err != nil {
		return
	}
	_ = windows.TerminateProcess(handle, 0)
	_ = windows.CloseHandle(handle)
}
