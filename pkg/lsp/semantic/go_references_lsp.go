package semantic

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const goReferencesTimeout = 60 * time.Second

type goReference struct {
	file                string
	line, start, endCol int
}

// goplsReferences asks gopls for the references at a position over LSP. The
// gopls command line takes symbol names rather than positions from v0.25 on,
// so the position query goes through the language server protocol instead.
func goplsReferences(goplsPath string, input ToolInput, pos Position) ([]goReference, error) {
	ctx, cancel := context.WithTimeout(context.Background(), goReferencesTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, goplsPath, "serve")
	cmd.Dir = input.ProjectFolder
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("gopls stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("gopls stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start gopls: %w", err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	w := bufio.NewWriter(stdin)
	r := bufio.NewReader(stdout)
	send := func(msg map[string]interface{}) {
		msg["jsonrpc"] = "2.0"
		writeJSONRPC(w, msg)
	}
	file := input.FilePath
	if !filepath.IsAbs(file) {
		file = filepath.Join(input.ProjectFolder, file)
	}
	root := fileURI(input.ProjectFolder)
	uri := fileURI(file)

	send(map[string]interface{}{"id": 1, "method": "initialize", "params": map[string]interface{}{
		"processId":        os.Getpid(),
		"rootUri":          root,
		"workspaceFolders": []map[string]interface{}{{"uri": root, "name": filepath.Base(input.ProjectFolder)}},
		"capabilities":     map[string]interface{}{},
	}})
	if _, err := awaitLSPResponse(r, w, 1); err != nil {
		return nil, fmt.Errorf("initialize gopls: %w", err)
	}
	send(map[string]interface{}{"method": "initialized", "params": map[string]interface{}{}})
	send(map[string]interface{}{"method": "textDocument/didOpen", "params": map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri, "languageId": "go", "version": 1, "text": input.Content},
	}})
	send(map[string]interface{}{"id": 2, "method": "textDocument/references", "params": map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position":     map[string]interface{}{"line": pos.Line - 1, "character": pos.Column - 1},
		"context":      map[string]interface{}{"includeDeclaration": true},
	}})
	resp, err := awaitLSPResponse(r, w, 2)
	if err != nil {
		return nil, fmt.Errorf("gopls references: %w", err)
	}
	send(map[string]interface{}{"id": 3, "method": "shutdown"})
	_, _ = awaitLSPResponse(r, w, 3)
	send(map[string]interface{}{"method": "exit"})
	return parseLSPLocations(resp["result"]), nil
}

// awaitLSPResponse reads until the response with the given id, answering the
// server's own requests (progress, configuration) with an empty result.
func awaitLSPResponse(r *bufio.Reader, w *bufio.Writer, id int) (map[string]interface{}, error) {
	for {
		msg, err := readJSONRPC(r)
		if err != nil {
			return nil, err
		}
		if _, isRequest := msg["method"]; isRequest {
			if reqID, ok := msg["id"]; ok {
				writeJSONRPC(w, map[string]interface{}{"jsonrpc": "2.0", "id": reqID, "result": nil})
			}
			continue
		}
		if got, ok := msg["id"].(float64); !ok || int(got) != id {
			continue
		}
		if e, ok := msg["error"].(map[string]interface{}); ok {
			return nil, fmt.Errorf("%v", e["message"])
		}
		return msg, nil
	}
}

func parseLSPLocations(result interface{}) []goReference {
	items, _ := result.([]interface{})
	refs := make([]goReference, 0, len(items))
	for _, item := range items {
		loc, _ := item.(map[string]interface{})
		uri, _ := loc["uri"].(string)
		rng, _ := loc["range"].(map[string]interface{})
		start, _ := rng["start"].(map[string]interface{})
		end, _ := rng["end"].(map[string]interface{})
		u, err := url.Parse(uri)
		if err != nil || u.Scheme != "file" || start == nil || end == nil {
			continue
		}
		line, _ := start["line"].(float64)
		startChar, _ := start["character"].(float64)
		endChar, _ := end["character"].(float64)
		refs = append(refs, goReference{
			file:   filepath.FromSlash(trimDriveSlash(u.Path)),
			line:   int(line) + 1,
			start:  int(startChar) + 1,
			endCol: int(endChar) + 1,
		})
	}
	return refs
}

// trimDriveSlash turns the URI path /C:/src into C:/src for Windows drives.
func trimDriveSlash(p string) string {
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		return p[1:]
	}
	return p
}
