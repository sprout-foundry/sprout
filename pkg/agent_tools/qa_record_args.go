package tools

import (
	"fmt"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/plancontract"
)

// Argument extraction + validation.

// qaSeverities is the finding severity enum, in report order.
var qaSeverities = []string{qaSeverityBlocker, qaSeverityMajor, qaSeverityMinor, qaSeverityCosmetic}

const (
	qaSeverityBlocker  = "blocker"
	qaSeverityMajor    = "major"
	qaSeverityMinor    = "minor"
	qaSeverityCosmetic = "cosmetic"
)

type qaFinding struct {
	Severity, Title, Evidence, Path string
}

// qaTitleFromArgs extracts and validates the required non-empty title.
func qaTitleFromArgs(args map[string]any) (string, error) {
	raw, ok := lookupKey(args, "title")
	if !ok || raw == nil {
		return "", fmt.Errorf("qa_record: 'title' is required (a short pass title, e.g. \"QA: item CRUD on :3000\")")
	}
	title := strings.TrimSpace(pasString(raw))
	if title == "" {
		return "", fmt.Errorf("qa_record: 'title' must be a non-empty string")
	}
	return title, nil
}

// qaFindingsFromArgs extracts and validates the optional findings: each is
// {severity, title, evidence?, path?} with a known severity and non-empty
// title. An empty or omitted array is valid (a clean pass).
func qaFindingsFromArgs(args map[string]any) ([]qaFinding, error) {
	raw, ok := lookupKey(args, "findings")
	if !ok || raw == nil {
		return nil, nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("qa_record: 'findings' must be an array of findings, got %T", raw)
	}
	out := make([]qaFinding, 0, len(arr))
	for i, itemRaw := range arr {
		itemMap, ok := itemRaw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("qa_record: findings[%d] must be an object {severity, title, evidence?, path?}, got %T", i, itemRaw)
		}
		f := qaFinding{
			Severity: strings.ToLower(strings.TrimSpace(pasString(itemMap["severity"]))),
			Title:    strings.TrimSpace(pasString(itemMap["title"])),
			Evidence: strings.TrimSpace(pasString(itemMap["evidence"])),
			Path:     strings.TrimSpace(pasString(itemMap["path"])),
		}
		if !qaValidSeverity(f.Severity) {
			return nil, fmt.Errorf("qa_record: findings[%d] has unknown severity %q (valid: %s)", i, f.Severity, strings.Join(qaSeverities, ", "))
		}
		if f.Title == "" {
			return nil, fmt.Errorf("qa_record: findings[%d].title is required (a short description of the finding)", i)
		}
		out = append(out, f)
	}
	return out, nil
}

// qaValidSeverity reports whether s is one of the finding severities.
func qaValidSeverity(s string) bool {
	for _, v := range qaSeverities {
		if s == v {
			return true
		}
	}
	return false
}

// qaChecksFromArgs extracts the optional scope + checks. scope absent →
// (nil, nil, nil): the report alone is recorded. scope present → checks are
// required and validated with the same rules as plan_add_scope (the
// acceptance items are parsed by pasAcceptanceFromArgs, wired to the scope
// id; the store's validation is the final gate for the interaction-steps
// rule).
func qaChecksFromArgs(args map[string]any) (*plancontract.ScopeItem, []plancontract.Acceptance, error) {
	raw, ok := lookupKey(args, "scope")
	if !ok || raw == nil {
		return nil, nil, nil
	}
	scope, err := pasScopeFromArgs(args)
	if err != nil {
		return nil, nil, fmt.Errorf("qa_record: %w", err)
	}
	checksRaw, ok := lookupKey(args, "checks")
	if !ok || checksRaw == nil {
		return nil, nil, fmt.Errorf("qa_record: 'checks' is required when 'scope' is present (the replayable checks to record)")
	}
	checksArr, ok := checksRaw.([]any)
	if !ok {
		return nil, nil, fmt.Errorf("qa_record: 'checks' must be an array of checks, got %T", checksRaw)
	}
	if len(checksArr) == 0 {
		return nil, nil, fmt.Errorf("qa_record: 'checks' must contain at least one check (a scope item needs at least one acceptance item)")
	}
	// Reuse plan_add_scope's extractor: same shape, same wiring to the scope
	// id, same per-item rules. It reads the 'acceptance' key, so hand it a
	// view with the checks under that name.
	acceptance, err := pasAcceptanceFromArgs(map[string]any{"acceptance": checksArr}, scope.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("qa_record: %s", strings.Replace(err.Error(), "plan_add_scope: ", "", 1))
	}
	// The browse-step rule is the store's final gate, but validate it here
	// too so a bad call writes nothing (not even the report).
	for _, a := range acceptance {
		if a.Kind == plancontract.KindInteraction && len(a.Steps) == 0 {
			return nil, nil, fmt.Errorf(
				"qa_record: check %q is missing steps (kind \"interaction\" requires a non-empty steps list)", a.ID)
		}
		if a.Kind != plancontract.KindInteraction && len(a.Steps) > 0 {
			return nil, nil, fmt.Errorf(
				"qa_record: check %q has steps (only kind \"interaction\" may carry steps; this check's kind is %q)", a.ID, a.Kind)
		}
	}
	return &scope, acceptance, nil
}
