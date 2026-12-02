//go:build !linux && !darwin

package localmodel

import "errors"

var errDiskSpaceUnavailable = errors.New("free disk space unavailable on this platform")

func freeDiskBytes(string) (uint64, error) { return 0, errDiskSpaceUnavailable }
