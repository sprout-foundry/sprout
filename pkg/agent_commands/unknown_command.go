package commands

import "errors"

// ErrUnknownCommand reports a slash command the registry does not know.
var ErrUnknownCommand = errors.New("unknown command")
