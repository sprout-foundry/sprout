//go:build !js && windows

package webcontent

import (
	"math"
	"syscall"
)

// terminateProcess kills the Chromium process tree. The headed launcher sets
// CREATE_NEW_PROCESS_GROUP, so killing the main PID leaves any children behind;
// a full group-kill is not available on Windows, so we terminate the process
// handle directly. A no-op when the PID is outside the range uint32 can represent.
func terminateProcess(pid int) {
	if pid <= 0 || pid > math.MaxUint32 {
		return
	}
	handle, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, true, uint32(pid)) //nolint:gosec // G115: Windows PIDs fit in uint32
	if err != nil {
		return
	}
	_ = syscall.TerminateProcess(handle, 0)
	_ = syscall.CloseHandle(handle)
}
