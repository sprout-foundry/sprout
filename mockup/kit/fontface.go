package kit

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// LookFonts are the kit's fonts a look's type names first, heading then
// body: a look set in one of the kit's fonts is shown in it, where any other
// font falls back to the viewer's own.
func LookFonts(l Look) []Font {
	var out []Font
	for _, stack := range []string{l.FontHead, l.FontBody} {
		first := strings.Trim(strings.TrimSpace(strings.Split(stack, ",")[0]), `"' `)
		if first == "" {
			continue
		}
		for _, f := range fonts {
			if strings.EqualFold(f.Family, first) {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

// blockFonts are the faces a block embeds: the kit choice's heading and body
// fonts, or the kit's fonts a look names.
func blockFonts(c Choice) []Font {
	if c.Look != nil {
		return LookFonts(*c.Look)
	}
	var out []Font
	for _, id := range []string{c.Font, c.Options["body-font"]} {
		if f, ok := fontBy[id]; ok {
			out = append(out, f)
		}
	}
	return out
}

// fontFaces are the @font-face rules for the fonts, each once.
func fontFaces(list []Font) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, f := range list {
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		weight := ""
		if f.Weights != "" {
			weight = "font-weight:" + f.Weights + ";"
		}
		fmt.Fprintf(&b, "@font-face{font-family:%q;src:url(data:font/woff2;base64,%s) format(\"woff2\");%sfont-display:swap}\n",
			f.Family, base64.StdEncoding.EncodeToString(fontFiles[f.ID]), weight)
	}
	return b.String()
}
