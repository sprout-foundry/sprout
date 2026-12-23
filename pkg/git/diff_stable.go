package git

import "strings"

// StableDiffFlags pin a diff to the canonical a/ b/ unified format the
// diff parsers expect, regardless of user config (diff.mnemonicPrefix,
// diff.noprefix, diff.srcPrefix/diff.dstPrefix, color.diff, external diff
// drivers). Flags are inserted immediately after the `diff` subcommand.
var StableDiffFlags = []string{"--src-prefix=a/", "--dst-prefix=b/", "--no-color", "--no-ext-diff"}

// StableDiffArgs returns args with StableDiffFlags inserted after a leading
// `diff` subcommand, skipping any flag already present (by name or name=
// form). Other commands are returned unchanged.
func StableDiffArgs(args []string) []string {
	if len(args) == 0 || args[0] != "diff" {
		return args
	}
	var missing []string
	for _, f := range StableDiffFlags {
		name := f
		if i := strings.IndexByte(name, '='); i >= 0 {
			name = name[:i]
		}
		if !hasStableFlag(args, name) {
			missing = append(missing, f)
		}
	}
	if len(missing) == 0 {
		return args
	}
	out := make([]string, 0, len(args)+len(missing))
	out = append(out, args[0])
	out = append(out, missing...)
	out = append(out, args[1:]...)
	return out
}

// IsDiffCommand reports whether args invoke `git diff`.
func IsDiffCommand(args []string) bool {
	return len(args) > 0 && args[0] == "diff"
}

// hasFlag reports whether any arg is exactly flag or starts with flag=.
func hasStableFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			return true
		}
	}
	return false
}
