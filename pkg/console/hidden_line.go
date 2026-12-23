package console

import (
	"context"
	"errors"
	"os"

	"golang.org/x/term"
)

// ReadHiddenLineCtx reads one line from stdin without echoing it, for
// credential prompts. Unlike term.ReadPassword it honours ctx: a cancelled
// or timed-out prompt leaves no read parked on stdin to steal the keystrokes
// meant for the steer box or the REPL, and restores echo before returning.
func ReadHiddenLineCtx(ctx context.Context) (string, error) {
	return readHiddenLineCtx(ctx, os.Stdin)
}

func readHiddenLineCtx(ctx context.Context, in *os.File) (string, error) {
	fd := int(in.Fd()) //nolint:gosec // G115: fd fits in int
	st, err := enterNoEchoMode(fd)
	if errors.Is(err, errors.ErrUnsupported) {
		secret, err := term.ReadPassword(fd)
		return string(secret), err
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = exitSteerMode(fd, st) }()
	return readLineCtx(ctx, fd, in)
}
