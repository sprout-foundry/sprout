//go:build !js

package tools

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// minimalTextPDF builds a one-page PDF whose text layer holds text.
func minimalTextPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

// fakePython writes a shell script that stands in for the PDF Python env.
func fakePython(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "python")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func stubPDFPython(t *testing.T, execPath string, execErr error) {
	t.Helper()
	fn := func() (string, error) { return execPath, execErr }
	pdfPythonExecutableOverride.Store(&fn)
	t.Cleanup(func() { pdfPythonExecutableOverride.Store(nil) })
}

func TestExtractPDFText_GoNativeWinsWithoutPython(t *testing.T) {
	path := filepath.Join(t.TempDir(), "text.pdf")
	if err := os.WriteFile(path, minimalTextPDF("Hello PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubPDFPython(t, fakePython(t, "echo should-not-run; exit 1"), nil)

	text, hasText, err := extractPDFText(context.Background(), path, 5000)
	if err != nil {
		t.Fatalf("extractPDFText: %v", err)
	}
	if !hasText || !strings.Contains(text, "Hello PDF") {
		t.Fatalf("expected Go-native text, got hasText=%v text=%q", hasText, text)
	}
}

// A PDF the Go reader cannot parse (an encrypted file with an empty user
// password fails the same way) falls back to pdfium instead of being
// reported as having no extractable text.
func TestExtractPDFText_FallsBackToPdfium(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nnot parseable by the go reader"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubPDFPython(t, fakePython(t, `echo "Recovered text"`), nil)

	text, hasText, err := extractPDFText(context.Background(), path, 5000)
	if err != nil {
		t.Fatalf("extractPDFText: %v", err)
	}
	if !hasText || strings.TrimSpace(text) != "Recovered text" {
		t.Fatalf("expected pdfium fallback text, got hasText=%v text=%q", hasText, text)
	}
}

func TestExtractPDFText_ReportsBothFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nnot parseable by the go reader"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubPDFPython(t, fakePython(t, `echo "Error: Incorrect password" >&2; exit 1`), nil)

	_, hasText, err := extractPDFText(context.Background(), path, 5000)
	if hasText {
		t.Fatal("expected no text")
	}
	if err == nil {
		t.Fatal("expected an error naming both extraction failures")
	}
	for _, want := range []string{"go PDF reader", "pdfium page text", "Incorrect password"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should contain %q", err, want)
		}
	}
}

func TestExtractPDFText_PdfiumHonorsCharLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nnot parseable by the go reader"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubPDFPython(t, fakePython(t, `printf 'abcdefghij'`), nil)

	text, hasText, err := extractPDFText(context.Background(), path, 4)
	if err != nil || !hasText {
		t.Fatalf("extractPDFText: hasText=%v err=%v", hasText, err)
	}
	if text != "abcd" {
		t.Fatalf("text = %q, want %q", text, "abcd")
	}
}
