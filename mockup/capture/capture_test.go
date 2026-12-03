package capture

import (
	"strings"
	"testing"
)

func TestScript_InjectsOptions(t *testing.T) {
	script, err := Script(Options{
		Selector:       "#main",
		MaxBytes:       800,
		Level:          1,
		ViewportWidth:  390,
		ViewportHeight: 844,
		KeepImageURLs:  true,
	})
	if err != nil {
		t.Fatalf("Script: %v", err)
	}
	if strings.Contains(script, "__OPTS__") {
		t.Error("script still contains __OPTS__ placeholder")
	}
	for _, want := range []string{`"selector":"#main"`, `"maxBytes":800`, `"level":1`, `"viewportWidth":390`, `"viewportHeight":844`, `"keepImageURLs":true`} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q", want)
		}
	}
}

func TestScript_DefaultKeepImageURLsFalse(t *testing.T) {
	script, err := Script(Options{MaxBytes: 400000})
	if err != nil {
		t.Fatalf("Script: %v", err)
	}
	if !strings.Contains(script, `"keepImageURLs":false`) {
		t.Error("script should marshal keepImageURLs:false by default")
	}
}

func TestParse_Object(t *testing.T) {
	raw := `{"html":"<html></html>","trimmed":false,"title":"T","finalUrl":"http://example.com/"}`
	res, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.HTML != "<html></html>" || res.Title != "T" || res.FinalURL != "http://example.com/" {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestParse_QuotedString(t *testing.T) {
	inner := `{"html":"<html></html>","trimmed":true,"title":"T","finalUrl":"http://example.com/"}`
	raw := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(inner) + `"`
	res, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.HTML == "" || !res.Trimmed {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestParse_ErrorResult(t *testing.T) {
	raw := `{"error":"selector not found: #nope"}`
	_, err := Parse(raw)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "selector not found") {
		t.Errorf("error should carry the reason: %v", err)
	}
}

func TestParse_EmptyHTML(t *testing.T) {
	raw := `{"html":"","trimmed":false,"title":"","finalUrl":"http://example.com/"}`
	_, err := Parse(raw)
	if err == nil {
		t.Fatal("expected error for empty html")
	}
	if !strings.Contains(err.Error(), "no html") {
		t.Errorf("unexpected error: %v", err)
	}
}
