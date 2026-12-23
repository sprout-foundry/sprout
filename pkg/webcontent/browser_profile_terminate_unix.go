//go:build !js && !windows

package webcontent

import (
	"syscall"
)

// terminateProcess kills the Chromium process and its whole process group (the
// headed launcher sets Setpgid, so pgid == pid) so children do not linger past
// the profile teardown. A no-op when the PID is non-positive.
func terminateProcess(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
