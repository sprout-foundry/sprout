package tools

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/filesystem"
)

// File size constants for read operations
const (
	// defaultMaxFileSize is the maximum file size (in bytes) for reading files
	// Files larger than this will be truncated with head+tail and a warning
	// ~8,000 tokens at 4 chars/token heuristic (~6% of 128K context window)
	defaultMaxFileSize = 32 * 1024 // 32KB default

	// lineRangeMaxSize is the maximum file size (in bytes) when a line range is requested
	// This is larger to ensure we can read enough content for accurate line counts
	lineRangeMaxSize = 2 * 1024 * 1024 // 2MB for line range requests
)

func getFileReadMaxSize() int {
	if raw := configuration.GetEnvSimple("READ_FILE_MAX_BYTES"); raw != "" {
		if size, err := strconv.Atoi(raw); err == nil && size > 0 {
			return size
		}
	}
	return defaultMaxFileSize
}

func ReadFile(ctx context.Context, filePath string) (string, error) {
	return ReadFileWithRange(ctx, filePath, 0, 0)
}

// resolveReadPath resolves the path for reading. PrecheckFileAccess should
// have already set up the bypass context for "allow" paths.
func resolveReadPath(ctx context.Context, filePath string) (string, error) {
	return filesystem.SafeResolvePathWithBypass(ctx, filePath)
}

func ReadFileWithRange(ctx context.Context, filePath string, startLine, endLine int) (string, error) {
	// SECURITY: Validate path is within working directory (handles symlinks properly).
	// PrecheckFileAccess should have already set up the bypass context for
	// "allow" paths. For "prompt" paths, this will fail with a filesystem
	// error since the interactive gate is gone (SP-127 M4).
	cleanPath, err := resolveReadPath(ctx, filePath)
	if err != nil {
		return "", fmt.Errorf("resolve file path: %w", err)
	}

	// Security check passed - now check if file exists
	// Note: os.Stat uses blocking syscalls. On network filesystems, this can hang.
	// The symlink resolution above already has a timeout; stat gets a short timeout too.
	info, err := statWithTimeout(ctx, cleanPath)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("file does not exist: %s", cleanPath)
	}
	if err != nil {
		return "", fmt.Errorf("access file %s: %w", cleanPath, err)
	}

	// Check if it's a directory
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory, not a file: %s", cleanPath)
	}

	// Check file extension for common non-text file types
	if isNonTextFileExtension(cleanPath) {
		return "", fmt.Errorf("only text content files can be read. %s appears to be a non-text file", cleanPath)
	}

	// When a line range is requested, we need to read the full file to ensure accuracy
	// Otherwise, truncation can cause incorrect line counts (e.g., 700-line file truncated to 295 lines)

	maxFileSize := getFileReadMaxSize()
	if startLine > 0 || endLine > 0 {
		// For line range requests, read much more to ensure we get the requested lines
		maxFileSize = lineRangeMaxSize
	}

	// Open and read the file
	file, err := os.Open(cleanPath)
	if err != nil {
		return "", fmt.Errorf("open file %s: %w", cleanPath, err)
	}
	defer file.Close()

	var content []byte
	var truncated bool
	var headLines, tailLines int
	var fileTotalLines int

	if startLine > 0 || endLine > 0 {
		// For line-range reads, just read up to maxFileSize (could be lineRangeMaxSize)
		content, err = readAllWithContext(ctx, cleanPath, maxFileSize)
		if err != nil {
			return "", fmt.Errorf("read file %s: %w", cleanPath, err)
		}
		// Truncation when the file is larger than the cap — readAllWithContext
		// returns at most maxFileSize bytes, so a full-cap read of a bigger
		// file is indistinguishable from an exact fit by length alone; compare
		// the on-disk size instead. The size comes from the bounded
		// statWithTimeout above, so this adds no new hang surface.
		if info.Size() > int64(maxFileSize) {
			// Trim to last complete line to avoid mid-line split
			if idx := bytes.LastIndex(content, []byte("\n")); idx > 0 {
				content = content[:idx]
			}
			truncated = true
		}
	} else if info.Size() > int64(maxFileSize) {
		// Head+tail truncation: read 60% from start, 40% from end
		headSize := maxFileSize * 60 / 100
		tailSize := maxFileSize - headSize

		head := make([]byte, headSize)
		n, err := fileReadWithContext(ctx, cleanPath, 0, head)
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("read head %s: %w", cleanPath, err)
		}
		head = head[:n]
		headLines = strings.Count(string(head), "\n")

		// Seek to position for tail
		tailOffset := info.Size() - int64(tailSize)
		if tailOffset < 0 {
			tailOffset = 0
		}

		tail := make([]byte, tailSize)
		n, err = fileReadWithContext(ctx, cleanPath, tailOffset, tail)
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("read tail %s: %w", cleanPath, err)
		}
		tail = tail[:n]
		tailLines = strings.Count(string(tail), "\n")

		omittedKB := (info.Size() - int64(headSize) - int64(tailSize)) / 1024
		if omittedKB < 1 {
			omittedKB = 1
		}

		content = []byte(string(head) + "\n\n... [~" + fmt.Sprintf("%d", omittedKB) + "KB omitted] ...\n\n" + string(tail))
		// Count the file's total lines so the truncation notice can point the
		// model at the exact view_range covering the omitted middle. This is a
		// second streaming pass over the file, only on the already-truncated
		// path (files over the read cap), so the extra cost is bounded and paid
		// once per truncated read rather than on every read.
		fileTotalLines = countFileLines(ctx, cleanPath)
		truncated = true
	} else {
		// For smaller files, read all content with context cancellation support
		content, err = readAllWithContext(ctx, cleanPath, int(maxFileSize))
		if err != nil {
			return "", fmt.Errorf("read file %s: %w", cleanPath, err)
		}
	}

	// Check if content appears to be binary/non-text
	if isBinaryContent(content) {
		return "", fmt.Errorf("only text content files can be read. %s appears to contain binary/non-text content", cleanPath)
	}

	fileContent := string(content)

	// If line range is specified, extract only those lines
	if startLine > 0 || endLine > 0 {
		lines := strings.Split(fileContent, "\n")
		totalLines := len(lines)

		// Validate line ranges
		if startLine < 1 {
			startLine = 1
		}
		if endLine < 1 || endLine > totalLines {
			endLine = totalLines
		}
		if startLine > totalLines {
			return "", fmt.Errorf("start line %d exceeds file length %d", startLine, totalLines)
		}
		if startLine > endLine {
			return "", fmt.Errorf("start line %d is greater than end line %d", startLine, endLine)
		}

		// Extract the specified range (convert to 0-based indexing)
		selectedLines := lines[startLine-1 : endLine]
		fileContent = strings.Join(selectedLines, "\n")

		// Warn if the 2MB line-range read cap cut the file short. The total
		// line count is genuinely unknown here — the file was truncated at
		// 2MB, so lines past that point were never read. Say so, and point at
		// where the readable content ends so the model can narrow its range.
		if truncated {
			lastAvailable := totalLines
			fileContent = fmt.Sprintf("[WARN] File exceeds the 2MB line-range read cap, so the total line count is unavailable and the readable content ends at line %d. Requested lines %d-%d. Read a range within 1-%d, e.g. view_range=[%d, %d], or use a smaller range to target a specific section.\n\n%s",
				lastAvailable, startLine, endLine, lastAvailable,
				maxInt(1, lastAvailable-49), lastAvailable, fileContent)
		}

		// Add line range info to result
		return fmt.Sprintf("Lines %d-%d of %s:\n%s", startLine, endLine, cleanPath, fileContent), nil
	}

	// Add truncation warning if file was truncated (head+tail mode only)
	if truncated && (headLines > 0 || tailLines > 0) {
		shownKB := maxFileSize / 1024
		omittedKB := (info.Size() - int64(maxFileSize)) / 1024
		if omittedKB < 1 {
			omittedKB = 1
		}
		notice := ""
		if fileTotalLines > 0 {
			notice = fmt.Sprintf("[WARN] File truncated — total %d lines (%d bytes, %dKB). Showing ~%dKB: first %d lines and last %d lines, ~%dKB omitted.",
				fileTotalLines, info.Size(), info.Size()/1024+1, shownKB, headLines, tailLines, omittedKB)
			firstOmitted := headLines + 1
			lastOmitted := fileTotalLines - tailLines
			// Clamp for pathological cases (a file only marginally over the cap
			// can have the head and tail chunks overlap once the line counts
			// are compared, e.g. lastOmitted < firstOmitted).
			if lastOmitted < firstOmitted {
				lastOmitted = firstOmitted
			}
			// Point at the exact view_range covering the omitted middle.
			notice += fmt.Sprintf(" Use view_range parameter to read the omitted part, e.g. view_range=[%d, %d] for lines %d-%d, or a smaller sub-range of it.",
				firstOmitted, lastOmitted, firstOmitted, lastOmitted)
		} else {
			notice = fmt.Sprintf("[WARN] File truncated — total %d bytes (%dKB). Showing ~%dKB: first %d lines and last %d lines, ~%dKB omitted.",
				info.Size(), info.Size()/1024+1, shownKB, headLines, tailLines, omittedKB)
			notice += " Use view_range parameter to read specific line ranges, e.g. view_range=[1,50]."
		}
		fileContent = notice
		fileContent += "\n" + string(content)
	}

	return fileContent, nil
}

// maxInt returns the larger of a and b.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// countFileLines streams the file and counts '\n' bytes, returning the line
// count as strings.Split(content, "\n") would: nl_total + 1 for a non-empty
// file, 0 for an empty file. This intentionally matches the reader's own line
// indexing (strings.Split) so the truncation notice's suggested view_range
// lands on the exact omitted middle. A read error returns 0 (the notice then
// falls back to generic guidance rather than blocking the read).
func countFileLines(ctx context.Context, path string) int {
	type countResult struct {
		n   int
		err error
	}
	resultCh := make(chan countResult, 1)
	go func() {
		file, err := os.Open(path)
		if err != nil {
			resultCh <- countResult{0, err}
			return
		}
		defer func() { _ = file.Close() }()
		buf := make([]byte, 64*1024)
		lines := 0
		anyBytes := false
		for {
			n, err := file.Read(buf)
			if n > 0 {
				anyBytes = true
				lines += bytes.Count(buf[:n], []byte("\n"))
			}
			if err != nil {
				break
			}
		}
		if anyBytes {
			lines++
		}
		resultCh <- countResult{lines, nil}
	}()

	select {
	case res := <-resultCh:
		return res.n
	case <-ctx.Done():
		return 0
	}
}

// isNonTextFileExtension checks if the file extension indicates a non-text file
func isNonTextFileExtension(filePath string) bool {
	// Common non-text file extensions
	nonTextExtensions := []string{
		".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tiff", ".webp", // Images
		// .pdf removed — handled by handleReadFileWithImages before reaching here
		".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", // Documents
		".zip", ".tar", ".gz", ".rar", ".7z", // Archives
		".mp3", ".wav", ".ogg", ".flac", ".aac", // Audio
		".avi", ".wmv", ".mkv", // Video (mp4/mov/webm handled via video input, #368)
		".exe", ".dll", ".so", ".dylib", ".bin", // Executables
		".db", ".sqlite", ".mdb", // Databases
		".ico", ".woff", ".woff2", ".ttf", // Fonts/icons
		".psd", ".ai", ".eps", // Design files
		".class", ".jar", // Java
		".pyc", ".pyd", // Python compiled
		".o", ".obj", // Compiled objects
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	for _, nonTextExt := range nonTextExtensions {
		if ext == nonTextExt {
			return true
		}
	}
	return false
}

// isBinaryContent checks if the content appears to be binary data
func isBinaryContent(content []byte) bool {
	// If file is empty, it's not binary
	if len(content) == 0 {
		return false
	}

	// Check for null bytes (common in binary files)
	for _, b := range content {
		if b == 0 {
			return true
		}
	}

	// Check for high percentage of non-printable characters
	nonPrintableCount := 0
	totalBytes := len(content)

	// Sample first 1KB for efficiency with large files
	sampleSize := totalBytes
	if sampleSize > 1024 {
		sampleSize = 1024
	}

	for i := 0; i < sampleSize; i++ {
		if content[i] < 32 && content[i] != 9 && content[i] != 10 && content[i] != 13 { // Not tab, LF, CR
			nonPrintableCount++
		}
	}

	// If more than 30% of sampled bytes are non-printable, consider it binary
	if float64(nonPrintableCount)/float64(sampleSize) > 0.3 {
		return true
	}

	return false
}

// statWithTimeout wraps os.Stat with a short timeout to guard against hangs
// on unresponsive network filesystems (NFS, cloud mounts, Docker volumes).
func statWithTimeout(ctx context.Context, path string) (os.FileInfo, error) {
	type statResult struct {
		info os.FileInfo
		err  error
	}
	resultCh := make(chan statResult, 1)
	go func() {
		info, err := os.Stat(path)
		resultCh <- statResult{info, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("stat timed out after 5s for: %s", path)
	case res := <-resultCh:
		return res.info, res.err
	}
}

// readAllWithContext reads an entire file with context cancellation support.
// Unlike io.ReadAll, this launches the read in a goroutine so that if the context
// is cancelled (e.g., tool timeout fires), the goroutine is abandoned rather than
// blocking until EOF. The maxSize parameter limits memory usage for very large files.
func readAllWithContext(ctx context.Context, path string, maxSize int) ([]byte, error) {
	type readResult struct {
		data []byte
		err  error
	}
	resultCh := make(chan readResult, 1)

	go func() {
		file, err := os.Open(path)
		if err != nil {
			resultCh <- readResult{nil, fmt.Errorf("open file: %w", err)}
			return
		}
		defer file.Close()

		limited := &io.LimitedReader{R: file, N: int64(maxSize)}
		data, err := io.ReadAll(limited)
		if err != nil {
			resultCh <- readResult{nil, fmt.Errorf("read file: %w", err)}
			return
		}
		resultCh <- readResult{data: data}
	}()

	select {
	case res := <-resultCh:
		return res.data, res.err
	case <-ctx.Done():
		// Abandon the goroutine — file handle will be GC'd eventually
		return nil, ctx.Err()
	}
}

// fileReadWithContext reads a specific portion of a file using read(2) syscalls.
// This is used for head+tail reads where we need precise positioning.
func fileReadWithContext(ctx context.Context, path string, offset int64, buf []byte) (int, error) {
	type readResult struct {
		n   int
		err error
	}
	resultCh := make(chan readResult, 1)

	go func() {
		file, err := os.Open(path)
		if err != nil {
			resultCh <- readResult{0, fmt.Errorf("open file: %w", err)}
			return
		}
		defer file.Close()

		if offset > 0 {
			if _, err := file.Seek(offset, io.SeekStart); err != nil {
				resultCh <- readResult{0, fmt.Errorf("seek: %w", err)}
				return
			}
		}
		n, err := file.Read(buf)
		resultCh <- readResult{n, err}
	}()

	select {
	case res := <-resultCh:
		return res.n, res.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}
