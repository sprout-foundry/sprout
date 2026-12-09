package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/plancontract"
	"github.com/sprout-foundry/sprout/pkg/planstore"
)

// qaRecordHandler implements ToolHandler for qa_record: the agent-facing
// write path for a QA pass. It always writes a durable report under
// .sprout/qa/<stamp>-<slug>.md and, when scope + checks are given, records
// the checks as plan acceptance items through the same write-back as
// plan_add_scope (reusing its argument extractors).
//
// Inputs are validated up front: a bad call writes nothing. Once validation
// passes the report is written unconditionally; only the plan write can fail
// loudly — a rejected plan write keeps the report and returns the store's
// problem list. Pure Go, registered in the shared AllTools list (no build
// tag, no WASM stub), like write_plan; writes stay under .sprout/.
type qaRecordHandler struct{}

func (h *qaRecordHandler) Name() string { return "qa_record" }

func (h *qaRecordHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name: "qa_record",
		Description: "Record a QA pass durably: writes a report under .sprout/qa/<file>.md (title, " +
			"timestamp, findings in severity order, counts) and — when scope + checks are given — also " +
			"appends the replayable checks as plan acceptance items (same write-back as plan_add_scope, " +
			"revision bumped). Use it after a QA pass instead of hand-crafting a plan update: one call " +
			"records the evidence and the replayable checks, then point the user at the report file. " +
			"Inputs are validated first, so a bad call writes nothing; a clean pass with no findings is " +
			"a valid record. The report is always written once validation passes; only the plan write can fail.",
		Required: []string{"title"},
		Parameters: []ParameterDef{
			{
				Name:        "title",
				Type:        "string",
				Required:    true,
				Description: "Short pass title, e.g. \"QA: item CRUD on :3000\".",
			},
			{
				Name:     "findings",
				Type:     "array",
				Required: false,
				Description: "The pass findings; omitted or empty is valid (a clean pass). Each item: " +
					"{severity, title, evidence?, path?}. severity is one of blocker|major|minor|cosmetic; " +
					"title is a short non-empty description; evidence is an optional string (e.g. " +
					"\"screenshot /tmp/qa/create-empty.png; console 'TypeError'\"); path is an optional " +
					"screenshot or file reference.",
				Items: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"severity": map[string]any{"type": "string", "enum": []any{"blocker", "major", "minor", "cosmetic"}, "description": "The finding severity"},
						"title":    map[string]any{"type": "string", "description": "A short, non-empty description of the finding"},
						"evidence": map[string]any{"type": "string", "description": "The capture backing the finding (screenshot path, console message, failed request)"},
						"path":     map[string]any{"type": "string", "description": "A screenshot or file reference for the finding"},
					},
					"required": []any{"severity", "title"},
				},
			},
			{
				Name:     "scope",
				Type:     "object",
				Required: false,
				Description: "Optional scope item the checks cover: {id, title, description?} (same shape as " +
					"plan_add_scope). When present, 'checks' is required and becomes acceptance items for this scope.",
			},
			{
				Name:     "checks",
				Type:     "array",
				Required: false,
				Description: "The replayable checks to record as plan acceptance items — required when 'scope' " +
					"is present. Each item: {id, check, kind, steps?}. kind is one of interaction|page|manual; " +
					"an interaction item carries a non-empty steps[] (browse step format: each step has a " +
					"required action plus selector, value, key, millis, script, expect, screenshot_path as " +
					"applicable); page and manual items carry no steps.",
				Items: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":    map[string]any{"type": "string", "description": "Unique acceptance item ID (must not collide with an existing acceptance ID)"},
						"check": map[string]any{"type": "string", "description": "The concrete check (route, or a short description for manual)"},
						"kind":  map[string]any{"type": "string", "enum": []any{"interaction", "page", "manual"}, "description": "The check kind"},
						"steps": map[string]any{
							"type":        "array",
							"description": "Scripted browse steps; required non-empty for kind interaction, forbidden otherwise",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"action":          map[string]any{"type": "string", "description": "The step verb (e.g. click, fill, assert_text)"},
									"selector":        map[string]any{"type": "string", "description": "CSS selector the step targets"},
									"value":           map[string]any{"type": "string", "description": "The value the step types or fills"},
									"key":             map[string]any{"type": "string", "description": "The keyboard key for press-style steps"},
									"millis":          map[string]any{"type": "integer", "description": "Wait time in milliseconds for sleep-style steps"},
									"script":          map[string]any{"type": "string", "description": "JavaScript snippet for eval-style steps"},
									"expect":          map[string]any{"type": "string", "description": "The expected value or text for assert-style steps"},
									"screenshot_path": map[string]any{"type": "string", "description": "File path for a screenshot_selector step's cropped element screenshot"},
								},
								"required": []any{"action"},
							},
						},
					},
					"required": []any{"id", "kind"},
				},
			},
			{
				Name:     "goal",
				Type:     "string",
				Required: false,
				Description: "Optional plan goal, used only when recording checks for a project with no plan yet " +
					"(it becomes the new plan's goal). Ignored when a plan exists.",
			},
		},
	}
}

func (h *qaRecordHandler) Validate(args map[string]any) error {
	if args == nil {
		return agenterrors.NewValidation("qa_record: 'title' is required", nil)
	}
	if _, err := qaTitleFromArgs(args); err != nil {
		return agenterrors.NewValidation(err.Error(), nil)
	}
	if _, err := qaFindingsFromArgs(args); err != nil {
		return agenterrors.NewValidation(err.Error(), nil)
	}
	if _, _, err := qaChecksFromArgs(args); err != nil {
		return agenterrors.NewValidation(err.Error(), nil)
	}
	return nil
}

func (h *qaRecordHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {
	root := env.ProjectFolder
	if root == "" {
		return ToolResult{
			Output:  "qa_record: no project folder available — cannot write .sprout/qa/",
			IsError: true,
		}, nil
	}

	// Validate everything before touching disk: a bad call writes nothing.
	title, err := qaTitleFromArgs(args)
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}
	findings, err := qaFindingsFromArgs(args)
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}
	scope, acceptance, err := qaChecksFromArgs(args)
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}
	hasChecks := scope != nil

	now := time.Now().UTC()
	reportPath, reportFile, err := qaCreateReportFile(root, now, title)
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}

	counts := qaSeverityCounts(findings)
	structured := map[string]any{
		"report_path":    reportPath,
		"findings_count": len(findings),
		"blocker":        counts[qaSeverityBlocker],
		"major":          counts[qaSeverityMajor],
		"minor":          counts[qaSeverityMinor],
		"cosmetic":       counts[qaSeverityCosmetic],
	}

	var b strings.Builder
	fmt.Fprintf(&b, "QA report recorded: %s (%d findings: %d blocker, %d major, %d minor, %d cosmetic)",
		reportPath, len(findings),
		counts[qaSeverityBlocker], counts[qaSeverityMajor], counts[qaSeverityMinor], counts[qaSeverityCosmetic])

	if !hasChecks {
		if err := qaFinishReport(reportFile, reportPath, title, now, findings, nil, 0, false, ""); err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, nil
		}
		b.WriteString("\nNo scope/checks provided: the report was recorded, the plan was left untouched.")
		return ToolResult{Output: b.String(), StructuredOut: structured}, nil
	}

	// Record the checks: the same plan write-back as plan_add_scope.
	store := planstore.New()
	plan, err := store.Load(root)
	if err != nil {
		if !errors.Is(err, planstore.ErrNoPlan) {
			_ = qaFinishReport(reportFile, reportPath, title, now, findings, acceptance, 0, false, "could not read the existing plan: "+err.Error())
			fmt.Fprintf(&b, "\nqa_record: could not read the existing plan, checks were not recorded (the report was kept): %v", err)
			return ToolResult{Output: b.String(), IsError: true, StructuredOut: structured}, nil
		}
		goal := ""
		if g, ok := lookupKey(args, "goal"); ok {
			goal = strings.TrimSpace(pasString(g))
		}
		if goal == "" {
			goal = scope.Title
		}
		plan = plancontract.New(goal, now)
	}

	plan.Scope = append(plan.Scope, *scope)
	plan.Acceptance = append(plan.Acceptance, acceptance...)

	stored, err := store.Save(root, plan)
	if err != nil {
		_ = qaFinishReport(reportFile, reportPath, title, now, findings, acceptance, 0, false, err.Error())
		fmt.Fprintf(&b, "\nThe report was kept, but recording the checks failed:\n%s", pasSaveError(err))
		return ToolResult{Output: b.String(), IsError: true, StructuredOut: structured}, nil
	}

	// The report is still open (not yet closed) and ours: fill in the checks
	// section with the revision they landed in.
	if err := qaFinishReport(reportFile, reportPath, title, now, findings, acceptance, stored.Revision, true, ""); err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}

	acceptanceIDs := make([]string, 0, len(acceptance))
	fmt.Fprintf(&b, "\nChecks recorded: scope %q (%s) added to the structured plan (revision %d, %d check(s)): %s",
		scope.ID, scope.Title, stored.Revision, len(acceptance), planstore.PlanJSONPath(root))
	for _, a := range acceptance {
		kindDesc := plancontract.KindDescription(a.Kind)
		if kindDesc == "" {
			kindDesc = string(a.Kind)
		}
		fmt.Fprintf(&b, "\n  + acceptance %s (%s, %s): %s", a.ID, a.Scope, a.Kind, orDash(a.Check, kindDesc))
		acceptanceIDs = append(acceptanceIDs, a.ID)
	}
	b.WriteString("\nRendered view: " + planstore.PlanMarkdownPath(root))

	structured["scope_id"] = scope.ID
	structured["acceptance_ids"] = acceptanceIDs
	structured["revision"] = stored.Revision

	return ToolResult{Output: b.String(), StructuredOut: structured}, nil
}

func (h *qaRecordHandler) Aliases() []string      { return nil }
func (h *qaRecordHandler) Timeout() time.Duration { return 0 }
func (h *qaRecordHandler) MaxResultSize() int     { return 0 }
func (h *qaRecordHandler) SafeForParallel() bool  { return false }
func (h *qaRecordHandler) Interactive() bool      { return false }
