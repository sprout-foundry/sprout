//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly) || js

package console

func flushTTYInput(int) error { return nil }
