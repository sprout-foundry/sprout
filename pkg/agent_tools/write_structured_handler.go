package tools

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/filesystem"
)

// NOTE: This handler is part of the SP-038-4 migration. The old implementation
// lives in pkg/agent/tool_handlers_structured.go:handleWriteStructuredFile().
// Once the migration is complete, the old implementation can be removed.

// writeStructuredFileHandler implements ToolHandler for the write_structured_file tool.
type writeStructuredFileHandler struct{}

func (h *writeStructuredFileHandler) Name() string {
	return "write_structured_file"
}

func (h *writeStructuredFileHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "write_structured_file",
		Description: "Write schema-validated structured data to JSON/YAML with deterministic formatting. Key insertion order is preserved — fields appear in the file in the order you provide them, producing predictable diffs.",
		Parameters: []ParameterDef{
			{
				Name:        "path",
				Type:        "string",
				Required:    true,
				Description: "Path to the structured file to write",
			},
			{
				Name:        "format",
				Type:        "string",
				Required:    false,
				Description: "Optional format override: json or yaml (otherwise inferred from extension)",
			},
			{
				Name:        "data",
				Type:        "object",
				Required:    true,
				Description: "Structured data object/array to serialize",
			},
			{
				Name:        "schema",
				Type:        "object",
				Required:    false,
				Description: "Optional JSON Schema subset used to validate data before writing",
			},
		},
		Required: []string{"path", "data"},
	}
}

func (h *writeStructuredFileHandler) Validate(args map[string]any) error {
	path, err := extractString(args, "path")
	if err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return agenterrors.NewValidation("parameter 'path' must not be empty", nil)
	}

	// Check that 'data' exists (required)
	if _, exists := args["data"]; !exists {
		return agenterrors.NewValidation("parameter 'data' is required", nil)
	}

	// Validate format if provided
	if fmtRaw, exists := args["format"]; exists && fmtRaw != nil {
		if fmtStr, ok := fmtRaw.(string); ok {
			if strings.TrimSpace(fmtStr) == "" {
				return agenterrors.NewValidation("parameter 'format' must not be empty if provided", nil)
			}
		}
	}

	return nil
}

func (h *writeStructuredFileHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {
	// SP-127 M2: Gate 1 precheck. Consult the classifier before the
	// resolve so Deny paths return a typed error immediately and Allow
	// paths bypass the gate entirely. Prompt paths fall through and will
	// fail with the raw filesystem error.

	path, err := extractString(args, "path")
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, err
	}

	// SP-127 M2: Gate 1 precheck. Consult the classifier before the
	// resolve so Deny paths return a typed error immediately and Allow
	// paths bypass the gate entirely.
	resolvedStructured, decision := PrecheckFileAccess(ctx, env.FileAccessClassifier, "write_structured_file", path)
	if decision == "deny" {
		return ToolResult{Output: fmt.Sprintf("write blocked: %s is declared read_only in the active workflow's allowed_paths", path), IsError: true},
			agenterrors.NewPermission(fmt.Sprintf("write blocked: %s is declared read_only", path), nil)
	}
	if decision == "allow" {
		// Path is workspace/tmp/allowlisted — bypass the gate and resolve directly.
		ctx = filesystem.WithSecurityBypass(ctx)
	}
	// "prompt" → interactive approval; on deny fall through to the raw error.
	if decision == "prompt" {
		if ctx2, approved := promptForOffProjectFolderPath(ctx, env, "write_structured_file", path, resolvedStructured, "write"); approved {
			ctx = ctx2
		}
	}

	format := InferStructuredFormat(path, getOptionalString(args, "format"))
	if format == "" {
		return ToolResult{Output: "unsupported structured format: use json or yaml", IsError: true},
			agenterrors.NewValidation("unsupported structured format: use json or yaml", nil)
	}

	data, exists := args["data"]
	if !exists {
		return ToolResult{Output: "parameter 'data' is required", IsError: true},
			agenterrors.NewValidation("parameter 'data' is required", nil)
	}

	// Validate against schema if provided
	if schemaRaw, ok := args["schema"]; ok && schemaRaw != nil {
		schema, err := toSchemaMap(schemaRaw)
		if err != nil {
			return ToolResult{Output: fmt.Sprintf("failed to parse schema: %v", err), IsError: true}, err
		}
		if errs := validateDataAgainstSchema(data, schema, "$"); len(errs) > 0 {
			return ToolResult{Output: FormatStructuredValidationError("write_structured_file", errs, "").Error(), IsError: true},
				FormatStructuredValidationError("write_structured_file", errs, "")
		}
	}

	// SP-082-1: Preserve key insertion order from the LLM's original JSON.
	// When RawArgsJSON is available, parse the "data" sub-object directly from
	// the source text into a *yaml.Node (which preserves map key order), then
	// serialize that.  Fall back to converting args data through mapToYamlNode
	// when RawArgsJSON is absent (e.g., unit tests that construct args as Go maps).
	var content string
	if env.RawArgsJSON != "" {
		content, err = serializeWithOrder(env.RawArgsJSON, format)
	} else {
		node := mapToYamlNode(data)
		content, err = serializeYamlNode(format, node)
	}
	if err != nil {
		return ToolResult{Output: fmt.Sprintf("failed to serialize structured content: %v", err), IsError: true}, err
	}

	// Capture pre-write content for change tracking BEFORE WriteFile
	// mutates the file (same contract as write_file). Empty = create.
	// Resolve the path the way the write itself does (against the
	// project folder on ctx) so a daemon run outside the project folder
	// records the true pre-state of the file it overwrites.
	trackPath := trackingPath(ctx, path)
	var preWriteOriginal string
	existed := false
	if env.ResolveToolFuncs().TracksWrites() {
		if data, readErr := os.ReadFile(trackPath); readErr == nil {
			preWriteOriginal = string(data)
			existed = true
		}
	}

	result, err := WriteFile(ctx, path, content)
	if err != nil {
		return ToolResult{
			Output:  "",
			IsError: true,
		}, agenterrors.NewTool("write_structured_file", fmt.Sprintf("write structured file %q: %v", path, err), err)
	}

	// Session change tracking (same contract as write_file). Best-effort.
	if funcs := env.ResolveToolFuncs(); funcs.TracksWrites() {
		if trackErr := funcs.TrackWrite(trackPath, preWriteOriginal, content, existed); trackErr != nil {
			log.Printf("[write_structured_file] change tracking failed for %q: %v", path, trackErr)
		}
	}
	// Surface the change over the event bus (WebUI feed, ACP diff update).
	// Best-effort, same contract as the tracker.
	publishFileChanged(env, trackPath, "write", content)

	// Write to output writer if available
	if env.OutputWriter != nil {
		io.WriteString(env.OutputWriter, result)
	}

	return ToolResult{
		Output:     result,
		TokenUsage: int64(estimateTokenUsage(result)),
	}, nil
}

func (h *writeStructuredFileHandler) Aliases() []string      { return nil }
func (h *writeStructuredFileHandler) Timeout() time.Duration { return 0 }
func (h *writeStructuredFileHandler) MaxResultSize() int     { return 0 }
func (h *writeStructuredFileHandler) SafeForParallel() bool  { return false }
func (h *writeStructuredFileHandler) Interactive() bool      { return false }

// getOptionalString extracts an optional string from args, returning "" if not present.
func getOptionalString(args map[string]any, key string) string {
	if val, ok := args[key]; ok && val != nil {
		if s, ok := val.(string); ok {
			return s
		}
	}
	return ""
}
