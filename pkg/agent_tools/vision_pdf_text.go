//go:build !js

package tools

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync/atomic"
)

// pdfPythonExecutableOverride is a test seam for the pdfium fallback.
var pdfPythonExecutableOverride atomic.Pointer[func() (string, error)]

func resolvePDFPythonExecutable() (string, error) {
	if p := pdfPythonExecutableOverride.Load(); p != nil {
		return (*p)()
	}
	return GetPDFPythonExecutable()
}

// extractPDFText extracts embedded text from a PDF. The Go-native reader is
// tried first; when it errors (an encrypted PDF with an empty user password
// fails this way, for instance), pdfium through the PDF Python environment
// extracts the text. A reader that succeeded with no text is an image-only
// PDF: return no text so the caller's OCR path handles it without paying to
// provision the Python environment first.
func extractPDFText(ctx context.Context, pdfPath string, charLimit int) (string, bool, error) {
	text, hasText, goErr := extractTextWithGoPDF(pdfPath, charLimit)
	if hasText || goErr == nil {
		return text, hasText, goErr
	}

	pythonExec, pythonErr := resolvePDFPythonExecutable()
	if pythonErr != nil {
		return "", false, fmt.Errorf("go PDF reader: %v; Python fallback unavailable: %w", goErr, pythonErr)
	}

	pyText, pyErr := extractTextWithPdfium(ctx, pdfPath, pythonExec, charLimit)
	if pyErr == nil && strings.TrimSpace(pyText) != "" {
		return pyText, true, nil
	}
	if pyErr != nil {
		return "", false, fmt.Errorf("go PDF reader: %v; pdfium text extraction: %w", goErr, pyErr)
	}
	return "", false, goErr
}

const pdfiumTextScript = `
import sys
import pypdfium2 as pdfium
try:
    doc = pdfium.PdfDocument(sys.argv[1])
    parts = []
    for i in range(len(doc)):
        parts.append(doc[i].get_textpage().get_text_range())
    sys.stdout.write("\n".join(parts))
except Exception as e:
    print(f'Error: {e}', file=sys.stderr)
    sys.exit(1)
`

// extractTextWithPdfium reads the text layer of every page with pdfium.
func extractTextWithPdfium(ctx context.Context, pdfPath, pythonExec string, charLimit int) (string, error) {
	cmd := exec.CommandContext(ctx, pythonExec, "-c", pdfiumTextScript, pdfPath) // #nosec G204 -- pythonExec is the PDF venv interpreter resolved by GetPDFPythonExecutable
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("pdfium page text: %s", msg)
		}
		return "", fmt.Errorf("pdfium page text: %w", err)
	}
	text := strings.ReplaceAll(string(output), "\r\n", "\n")
	if charLimit > 0 {
		if runes := []rune(text); len(runes) > charLimit {
			text = string(runes[:charLimit])
		}
	}
	return text, nil
}
