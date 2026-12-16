package tools

import (
	"strings"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// ValidateProfileArgs enforces the conflicts between a named browser profile
// and the rest of the incognito/session machinery. A persistent profile drives
// its own page and stored sign-in state; the incognito/session machinery below
// would fight it. Empty cookies/headers maps are tolerated (they carry no
// override), mirroring the tool handler's lenient validation.
func ValidateProfileArgs(args map[string]any) error {
	profile := strings.TrimSpace(extractStringOrEmpty(args, "profile"))
	if profile == "" {
		return nil
	}
	if _, ok := args["session_id"]; ok {
		return agenterrors.NewInvalidInputError("profile cannot be combined with session_id", nil)
	}
	if v, ok := args["persist_session"].(bool); ok && v {
		return agenterrors.NewInvalidInputError("profile cannot be combined with persist_session", nil)
	}
	if v, ok := args["close_session"].(bool); ok && v {
		return agenterrors.NewInvalidInputError("profile cannot be combined with close_session", nil)
	}
	blockMapArg := func(key string, message string) error {
		v, ok := args[key]
		if !ok || v == nil {
			return nil
		}
		if m, isMap := v.(map[string]any); isMap && len(m) == 0 {
			return nil
		}
		if km, isMap2 := v.(map[string]string); isMap2 && len(km) == 0 {
			return nil
		}
		return agenterrors.NewInvalidInputError(message, nil)
	}
	if err := blockMapArg("cookies", "profile cannot be combined with cookies (it would override the sign-in state the profile persists)"); err != nil {
		return err
	}
	if err := blockMapArg("headers", "profile cannot be combined with headers"); err != nil {
		return err
	}
	if v, ok := args["allow_file_url"].(bool); ok && v {
		return agenterrors.NewInvalidInputError("profile cannot be combined with allow_file_url", nil)
	}
	if err := webcontent.ValidateProfileName(profile); err != nil {
		return agenterrors.NewInvalidInputError(err.Error(), err)
	}
	return nil
}
