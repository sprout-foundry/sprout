// Package capture holds the page-side serializer (serializer.js) that turns
// a rendered page into one standalone HTML document. It is meant to be run
// by a caller that drives its own headless browser: Script marshals options
// and injects them into the page-side script, Parse unwraps what the page
// returns. The package itself imports no browser library.
package capture

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed serializer.js
var serializerJS string

// Options carries the serializer's inputs. It is marshaled to JSON and
// substituted for the __OPTS__ placeholder in the page-side script.
type Options struct {
	Selector       string
	MaxBytes       int
	Level          int
	ViewportWidth  int
	ViewportHeight int
	// KeepImageURLs leaves pictures as absolute addresses (resolved against
	// the page) instead of inlining them as data URLs. Canvases and fonts
	// behave as today. Default false reproduces the historical output.
	KeepImageURLs bool
}

// Result is what the page-side serializer returns.
type Result struct {
	HTML     string `json:"html"`
	Trimmed  bool   `json:"trimmed"`
	Title    string `json:"title"`
	FinalURL string `json:"finalUrl"`
	Error    string `json:"error"`
}

// Script returns the page-side serializer with the options injected. The
// result contains no __OPTS__ placeholder.
func Script(opts Options) (string, error) {
	optsJSON, err := json.Marshal(map[string]any{
		"selector":       opts.Selector,
		"maxBytes":       opts.MaxBytes,
		"level":          opts.Level,
		"viewportWidth":  opts.ViewportWidth,
		"viewportHeight": opts.ViewportHeight,
		"keepImageURLs":  opts.KeepImageURLs,
	})
	if err != nil {
		return "", fmt.Errorf("marshal serializer options: %w", err)
	}
	script := strings.Replace(serializerJS, "__OPTS__", string(optsJSON), 1)
	if strings.Contains(script, "__OPTS__") {
		return "", fmt.Errorf("serializer embed lost __OPTS__ placeholder")
	}
	return script, nil
}

// Parse unwraps the raw value the page returns (a JSON object, or a JSON
// string holding one) and reports errors.
func Parse(raw string) (*Result, error) {
	var parsed Result
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		// res.Value.JSON for a string produces "..." (quoted). Unwrap it.
		var inner string
		if err2 := json.Unmarshal([]byte(raw), &inner); err2 != nil {
			return nil, fmt.Errorf("parse serializer result: %w (raw: %.200s)", err, raw)
		}
		if err3 := json.Unmarshal([]byte(inner), &parsed); err3 != nil {
			return nil, fmt.Errorf("parse serializer result: %w (raw: %.200s)", err3, raw)
		}
	}
	if parsed.Error != "" {
		return nil, fmt.Errorf("%s", parsed.Error)
	}
	if parsed.HTML == "" {
		return nil, fmt.Errorf("serializer returned no html")
	}
	return &parsed, nil
}
