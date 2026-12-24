package kit

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Font is a heading face a page may name (data-font), embedded when used.
type Font struct {
	ID       string `json:"id"`
	Family   string `json:"family"`
	About    string `json:"about"`
	Fallback string `json:"fallback"`
	File     string `json:"file"`
	// Weights is the font-weight range the face is used for. A display face
	// has one cut; "100 900" shows that cut at every weight the kit asks for
	// instead of letting the browser fake a bold from it.
	Weights string `json:"weights,omitempty"`
	// Text is a variable file for body text when File is one heavy heading
	// cut, embedded as "<Family> Text" over TextWeights. An extension gives
	// its bytes as FontFiles[ID+textSuffix].
	Text        string `json:"text,omitempty"`
	TextWeights string `json:"text_weights,omitempty"`
}

const textSuffix = "/text"

func loadFontFiles(list []Font) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range list {
		for key, file := range map[string]string{f.ID: f.File, f.ID + textSuffix: f.Text} {
			if file == "" {
				continue
			}
			b, err := fontsFS.ReadFile("fonts/" + file)
			if err != nil {
				panic(fmt.Sprintf("mockupkit: font %s: %v", f.ID, err))
			}
			out[key] = b
		}
	}
	return out
}

// bodyFamily is the family name a font is set in as body text.
func bodyFamily(f Font) string {
	if f.Text != "" {
		return f.Family + " Text"
	}
	return f.Family
}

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

type face struct {
	family, weights string
	data            []byte
}

// blockFaces are the faces a block embeds: the kit choice's heading and body
// fonts, or the kit's fonts a look names.
func blockFaces(c Choice) []face {
	var out []face
	if c.Look != nil {
		for _, f := range LookFonts(*c.Look) {
			out = append(out, face{f.Family, f.Weights, fontFiles[f.ID]})
		}
		return out
	}
	if f, ok := fontBy[c.Font]; ok {
		out = append(out, face{f.Family, f.Weights, fontFiles[f.ID]})
	}
	if f, ok := fontBy[c.Options["body-font"]]; ok {
		if f.Text != "" {
			out = append(out, face{bodyFamily(f), f.TextWeights, fontFiles[f.ID+textSuffix]})
		} else {
			out = append(out, face{f.Family, f.Weights, fontFiles[f.ID]})
		}
	}
	return out
}

// fontFaces are the @font-face rules for the faces, each once.
func fontFaces(list []face) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, f := range list {
		if seen[f.family] {
			continue
		}
		seen[f.family] = true
		weight := ""
		if f.weights != "" {
			weight = "font-weight:" + f.weights + ";"
		}
		fmt.Fprintf(&b, "@font-face{font-family:%q;src:url(data:font/woff2;base64,%s) format(\"woff2\");%sfont-display:swap}\n",
			f.family, base64.StdEncoding.EncodeToString(f.data), weight)
	}
	return b.String()
}

// BodyFontFile is the face a font is set in as body text, for a build that
// ships the design's text face.
func BodyFontFile(id string) (family, weights string, data []byte, ok bool) {
	f, ok := fontBy[id]
	if !ok {
		return "", "", nil, false
	}
	if f.Text != "" {
		return bodyFamily(f), f.TextWeights, fontFiles[f.ID+textSuffix], true
	}
	return f.Family, f.Weights, fontFiles[f.ID], true
}
