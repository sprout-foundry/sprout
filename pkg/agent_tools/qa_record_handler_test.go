//go:build !js

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/plancontract"
	"github.com/sprout-foundry/sprout/pkg/planstore"
)

// ---------------------------------------------------------------------------
// qa_record conformance tests.
//
// qa_record writes a durable report under .sprout/qa/ and, when scope +
// checks are given, records the replayable checks as plan acceptance items
// (the plan_add_scope write-back). These tests assert the on-disk outcomes —
// the report file and the stored plan — not just the tool result.
// ---------------------------------------------------------------------------

// qaValidArgs is a valid qa_record argument set: two findings and a scope
// with one interaction check, shaped as JSON-decoded arguments arrive.
func qaValidArgs() map[string]any {
	return map[string]any{
		"title": "QA: item CRUD on :3000",
		"findings": []any{
			map[string]any{"severity": "minor", "title": "404 route renders blank page", "evidence": "network GET /nope -> 200"},
			map[string]any{"severity": "major", "title": "Save button does nothing on empty name", "path": "/tmp/qa/create-empty.png"},
		},
		"scope": map[string]any{"id": "qa-items", "title": "Item CRUD passes QA"},
		"checks": []any{
			map[string]any{
				"id": "qa-create", "kind": "interaction", "check": "create an item end to end",
				"steps": []any{
					map[string]any{"action": "click", "selector": "nav a[href='/items/new']"},
					map[string]any{"action": "fill", "selector": "#name", "value": "QA item"},
					map[string]any{"action": "assert_text", "expect": "QA item"},
				},
			},
			map[string]any{"id": "qa-visual", "kind": "manual", "check": "item list spacing"},
		},
	}
}

// qaExecute runs the qa_record handler in root and returns the tool result.
func qaExecute(t *testing.T, root string, args map[string]any) ToolResult {
	t.Helper()
	res, err := (&qaRecordHandler{}).Execute(context.Background(), ToolEnv{ProjectFolder: root}, args)
	if err != nil {
		t.Fatalf("Execute returned a Go error: %v", err)
	}
	return res
}

// qaReportPath returns the single report file under root/.sprout/qa/.
func qaReportPath(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, ".sprout", "qa")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read .sprout/qa: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Fatalf("expected exactly one report file, got %d: %v", len(entries), names)
	}
	return filepath.Join(dir, entries[0].Name())
}

// qaNoReports asserts nothing was written under root/.sprout/qa/.
func qaNoReports(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".sprout", "qa"))
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatalf("read .sprout/qa: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("a rejected call must write nothing, found: %v", entries)
	}
}

// ---------------------------------------------------------------------------
// Definition + Validate
// ---------------------------------------------------------------------------

func TestQARecord_Definition(t *testing.T) {
	t.Parallel()
	h := &qaRecordHandler{}
	if h.Name() != "qa_record" {
		t.Errorf("Name() = %q, want qa_record", h.Name())
	}
	d := h.Definition()
	if d.Name != "qa_record" || d.Description == "" {
		t.Errorf("Definition() name/description = %q/%q", d.Name, d.Description)
	}
	if len(d.Required) != 1 || d.Required[0] != "title" {
		t.Errorf("Definition().Required = %v, want [title]", d.Required)
	}
	byName := map[string]ParameterDef{}
	for _, p := range d.Parameters {
		byName[p.Name] = p
	}
	for _, name := range []string{"title", "findings", "scope", "checks", "goal"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("Definition() missing the %q parameter", name)
		}
	}
	if p := byName["findings"]; p.Items == nil {
		t.Error("'findings' (array) must declare Items")
	}
	if p := byName["checks"]; p.Items == nil {
		t.Error("'checks' (array) must declare Items")
	}
}

func TestQARecord_Validate(t *testing.T) {
	t.Parallel()
	h := &qaRecordHandler{}
	if err := h.Validate(qaValidArgs()); err != nil {
		t.Errorf("Validate(valid args) = %v, want nil", err)
	}
	if err := h.Validate(map[string]any{"title": "clean pass"}); err != nil {
		t.Errorf("Validate(title only) = %v, want nil", err)
	}
	if err := h.Validate(nil); err == nil {
		t.Error("Validate(nil) should error (title is required)")
	}
	if err := h.Validate(map[string]any{"title": "  "}); err == nil {
		t.Error("Validate(blank title) should error")
	}
	if err := h.Validate(map[string]any{"title": "x", "findings": []any{map[string]any{"severity": "huge", "title": "t"}}}); err == nil {
		t.Error("Validate(unknown severity) should error")
	}
	if err := h.Validate(map[string]any{"title": "x", "scope": map[string]any{"title": "no id"}, "checks": []any{map[string]any{"id": "c1", "kind": "page"}}}); err == nil {
		t.Error("Validate(scope without id) should error")
	}
	if err := h.Validate(map[string]any{"title": "x", "scope": map[string]any{"id": "s", "title": "t"}}); err == nil {
		t.Error("Validate(scope without checks) should error")
	}
}

// ---------------------------------------------------------------------------
// Report writing
// ---------------------------------------------------------------------------

func TestQARecord_ReportWrittenOrderedWithCounts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	args := qaValidArgs()
	delete(args, "scope")
	delete(args, "checks")

	res := qaExecute(t, dir, args)
	if res.IsError {
		t.Fatalf("Execute IsError for a valid report, output: %s", res.Output)
	}
	if !strings.Contains(res.Output, "2 findings: 0 blocker, 1 major, 1 minor, 0 cosmetic") {
		t.Errorf("output must carry the count line, got: %s", res.Output)
	}

	path := qaReportPath(t, dir)
	if !strings.HasSuffix(path, ".md") || !strings.Contains(filepath.Base(path), "qa-item-crud-on-3000") {
		t.Errorf("report path = %q, want a slugged .md under .sprout/qa/", path)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	report := string(body)
	for _, want := range []string{
		"# QA: item CRUD on :3000",
		"major — Save button does nothing on empty name",
		"minor — 404 route renders blank page",
		"Counts: 2 findings (0 blocker, 1 major, 1 minor, 0 cosmetic)",
		"/tmp/qa/create-empty.png",
		"network GET /nope -> 200",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q, got:\n%s", want, report)
		}
	}
	// Severity order: the major finding precedes the minor one.
	if strings.Index(report, "major —") > strings.Index(report, "minor —") {
		t.Errorf("findings must be ordered by severity (major before minor), got:\n%s", report)
	}

	so, ok := res.StructuredOut.(map[string]any)
	if !ok {
		t.Fatalf("StructuredOut = %T, want map[string]any", res.StructuredOut)
	}
	if so["report_path"] != path || so["findings_count"] != 2 || so["major"] != 1 || so["minor"] != 1 {
		t.Errorf("StructuredOut = %v, want report_path/findings_count/major/minor", so)
	}
}

func TestQARecord_CleanPassIsValid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res := qaExecute(t, dir, map[string]any{"title": "QA: clean pass", "findings": []any{}})
	if res.IsError {
		t.Fatalf("Execute IsError for a clean pass, output: %s", res.Output)
	}
	body, err := os.ReadFile(qaReportPath(t, dir))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.Contains(string(body), "clean pass") || !strings.Contains(string(body), "Counts: 0 findings") {
		t.Errorf("clean-pass report must say so, got:\n%s", body)
	}
}

func TestQARecord_NoScopeLeavesPlanUntouched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res := qaExecute(t, dir, map[string]any{"title": "QA: report only", "findings": []any{
		map[string]any{"severity": "blocker", "title": "app does not boot"},
	}})
	if res.IsError {
		t.Fatalf("Execute IsError for a report-only call, output: %s", res.Output)
	}
	qaReportPath(t, dir) // report exists
	if _, err := os.Stat(planstore.PlanJSONPath(dir)); !os.IsNotExist(err) {
		t.Errorf("a report-only call must not write the plan, stat err = %v", err)
	}
}

func TestQARecord_CollisionAppendsSuffix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	args := map[string]any{"title": "QA: same title", "findings": []any{}}
	first := qaExecute(t, dir, args)
	if first.IsError {
		t.Fatalf("first call IsError: %s", first.Output)
	}
	second := qaExecute(t, dir, args)
	if second.IsError {
		t.Fatalf("second call IsError: %s", second.Output)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".sprout", "qa"))
	if err != nil {
		t.Fatalf("read .sprout/qa: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("two calls must produce two files, got %d", len(entries))
	}
	firstPath := first.StructuredOut.(map[string]any)["report_path"].(string)
	secondPath := second.StructuredOut.(map[string]any)["report_path"].(string)
	if firstPath == secondPath {
		t.Errorf("collision must not overwrite: both calls returned %q", firstPath)
	}
	if !strings.Contains(filepath.Base(secondPath), "-1.md") {
		t.Errorf("colliding report name = %q, want a -1 suffix", filepath.Base(secondPath))
	}
}

// ---------------------------------------------------------------------------
// Checks recorded as plan acceptance items
// ---------------------------------------------------------------------------

func TestQARecord_ChecksRecordedInPlan(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pasWritePlanFile(t, dir, pasFixturePlanJSON)

	res := qaExecute(t, dir, qaValidArgs())
	if res.IsError {
		t.Fatalf("Execute IsError for a valid record with checks, output: %s", res.Output)
	}
	if !strings.Contains(res.Output, "revision 2") {
		t.Errorf("output must name the new revision, got: %s", res.Output)
	}

	plan := pasStoredPlan(t, dir)
	if plan.Revision != 2 {
		t.Errorf("stored revision = %d, want 2", plan.Revision)
	}
	acc := plan.AcceptanceForScope("qa-items")
	if len(acc) != 2 {
		t.Fatalf("scope qa-items must be covered by 2 acceptance items, got %d", len(acc))
	}
	for _, a := range acc {
		if a.Scope != "qa-items" {
			t.Errorf("acceptance %s scope = %q, want qa-items", a.ID, a.Scope)
		}
	}
	if acc[0].ID != "qa-create" || acc[0].Kind != plancontract.KindInteraction || len(acc[0].Steps) != 3 {
		t.Errorf("stored qa-create = %+v, want an interaction item with 3 steps", acc[0])
	}
	if acc[1].ID != "qa-visual" || acc[1].Kind != plancontract.KindManual {
		t.Errorf("stored qa-visual = %+v, want a manual item", acc[1])
	}

	// The report names the revision the checks landed in.
	body, err := os.ReadFile(qaReportPath(t, dir))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.Contains(string(body), "Plan revision: 2") || !strings.Contains(string(body), "qa-create (interaction)") {
		t.Errorf("report must list the recorded checks + revision, got:\n%s", body)
	}

	so := res.StructuredOut.(map[string]any)
	if so["scope_id"] != "qa-items" || so["revision"] != 2 {
		t.Errorf("StructuredOut scope_id/revision = %v/%v, want qa-items/2", so["scope_id"], so["revision"])
	}
	ids, ok := so["acceptance_ids"].([]string)
	if !ok || len(ids) != 2 || ids[0] != "qa-create" {
		t.Errorf("StructuredOut acceptance_ids = %v, want [qa-create qa-visual]", so["acceptance_ids"])
	}
}

func TestQARecord_CreatesPlanWhenAbsent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir() // no plan yet
	args := qaValidArgs()
	args["goal"] = "Item CRUD"
	res := qaExecute(t, dir, args)
	if res.IsError {
		t.Fatalf("Execute IsError for a first record, output: %s", res.Output)
	}
	plan := pasStoredPlan(t, dir)
	if plan.Goal != "Item CRUD" {
		t.Errorf("stored goal = %q, want the scripted goal", plan.Goal)
	}
	if len(plan.AcceptanceForScope("qa-items")) != 2 {
		t.Error("the checks must be stored on the fresh plan")
	}
}

// ---------------------------------------------------------------------------
// Rejected calls write nothing
// ---------------------------------------------------------------------------

func TestQARecord_InvalidSeverityWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	args := qaValidArgs()
	args["findings"] = []any{map[string]any{"severity": "catastrophic", "title": "boom"}}
	res := qaExecute(t, dir, args)
	if !res.IsError {
		t.Fatalf("Execute must be IsError for an unknown severity, output: %s", res.Output)
	}
	if !strings.Contains(res.Output, "catastrophic") {
		t.Errorf("the error must name the bad severity, got: %s", res.Output)
	}
	qaNoReports(t, dir)
	if _, err := os.Stat(planstore.PlanJSONPath(dir)); !os.IsNotExist(err) {
		t.Error("a rejected call must not write the plan")
	}
}

func TestQARecord_MissingTitleWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res := qaExecute(t, dir, map[string]any{"findings": []any{}})
	if !res.IsError || !strings.Contains(res.Output, "title") {
		t.Fatalf("Execute must be IsError naming the missing title, got: %s", res.Output)
	}
	qaNoReports(t, dir)
}

func TestQARecord_BadScopeWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	args := qaValidArgs()
	args["scope"] = map[string]any{"title": "no id"}
	res := qaExecute(t, dir, args)
	if !res.IsError || !strings.Contains(res.Output, "scope.id") {
		t.Fatalf("Execute must be IsError naming the missing scope id, got: %s", res.Output)
	}
	qaNoReports(t, dir)
}

func TestQARecord_InteractionWithoutStepsWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pasWritePlanFile(t, dir, pasFixturePlanJSON)
	before, _ := os.ReadFile(planstore.PlanJSONPath(dir))

	args := qaValidArgs()
	args["checks"] = []any{map[string]any{"id": "qa-create", "kind": "interaction", "check": "no steps"}}
	res := qaExecute(t, dir, args)
	if !res.IsError || !strings.Contains(res.Output, "is missing steps") {
		t.Fatalf("Execute must be IsError naming the missing steps, got: %s", res.Output)
	}
	qaNoReports(t, dir)
	after, _ := os.ReadFile(planstore.PlanJSONPath(dir))
	if string(before) != string(after) {
		t.Error("a rejected call must leave the stored plan byte-identical")
	}
}

func TestQARecord_NoProjectFolder(t *testing.T) {
	t.Parallel()
	res, err := (&qaRecordHandler{}).Execute(context.Background(), ToolEnv{}, qaValidArgs())
	if err != nil {
		t.Fatalf("Execute returned a Go error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "no project folder") {
		t.Errorf("without a project folder the write must be refused, got: %s", res.Output)
	}
}

// The report must not stamp failed checks as recorded. When the plan write
// fails, the durable report renders the prepared checks as unrecorded rather
// than inventing a revision — the next real record overwrites it anyway, and
// the tool output names the failure.
func TestQARecord_FailedPlanWriteKeepsReportHonest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pasWritePlanFile(t, dir, pasFixturePlanJSON)

	// Force the plan write to fail: a directory at the plan JSON path.
	planJSON := planstore.PlanJSONPath(dir)
	if err := os.Remove(planJSON); err != nil {
		t.Fatalf("remove fixture plan: %v", err)
	}
	if err := os.MkdirAll(planJSON, 0o755); err != nil {
		t.Fatalf("plant plan dir: %v", err)
	}

	res := qaExecute(t, dir, qaValidArgs())
	if !res.IsError {
		t.Fatalf("a failed plan write must IsError, got: %s", res.Output)
	}
	if !strings.Contains(res.Output, "checks were not recorded") {
		t.Errorf("output must name the failed checks write, got: %s", res.Output)
	}
	body, err := os.ReadFile(qaReportPath(t, dir))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "Not recorded") {
		t.Errorf("report must say the checks were not recorded, got:\n%s", text)
	}
	if !strings.Contains(text, "Reason:") {
		t.Errorf("report must name why the write-back failed, got:\n%s", text)
	}
	if strings.Contains(text, "Plan revision:") {
		t.Errorf("report must not invent a revision for a failed write, got:\n%s", text)
	}
	so := res.StructuredOut.(map[string]any)
	if _, claimed := so["revision"]; claimed {
		t.Errorf("StructuredOut must not claim a revision for a failed write, got: %v", so["revision"])
	}
}
