package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/plancontract"
)

// Report writing.

// qaCreateReportFile creates a fresh, non-existing report file under
// <root>/.sprout/qa/ named <stamp>-<slug>.md (suffixed on collision), open
// for qaFinishReport.
func qaCreateReportFile(root string, now time.Time, title string) (string, *os.File, error) {
	dir := filepath.Join(root, ".sprout", "qa")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, fmt.Errorf("qa_record: creating %s: %w", dir, err)
	}
	base := now.Format("20060102-150405") + "-" + qaSlug(title)
	for i := 0; i < 1000; i++ {
		name := base + ".md"
		if i > 0 {
			name = fmt.Sprintf("%s-%d.md", base, i)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return path, f, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", nil, fmt.Errorf("qa_record: creating %s: %w", path, err)
		}
	}
	return "", nil, fmt.Errorf("qa_record: could not find a free report file name under %s", dir)
}

// qaFinishReport writes the report body to the open file and closes it.
// revision is the plan revision the checks landed in (0 when none); recorded
// reports whether the checks actually landed in the plan; failure is the
// reason the checks were not recorded (empty for a clean-pass report).
func qaFinishReport(f *os.File, path, title string, now time.Time, findings []qaFinding, checks []plancontract.Acceptance, revision int, recorded bool, failure string) error {
	_, werr := f.WriteString(qaRenderReport(title, now, findings, checks, revision, recorded, failure))
	cerr := f.Close()
	if werr != nil {
		return fmt.Errorf("qa_record: writing %s: %w", path, werr)
	}
	if cerr != nil {
		return fmt.Errorf("qa_record: closing %s: %w", path, cerr)
	}
	return nil
}

// qaSlug renders a title as a filesystem-safe slug (lowercase alphanumerics
// joined by single dashes; empty input yields "qa").
func qaSlug(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	if slug := strings.Trim(b.String(), "-"); slug != "" {
		return slug
	}
	return "qa"
}

// qaRenderReport renders the report body: title, timestamp, findings in
// severity order with their evidence, a count line, and the recorded checks.
func qaRenderReport(title string, now time.Time, findings []qaFinding, checks []plancontract.Acceptance, revision int, recorded bool, failure string) string {
	counts := qaSeverityCounts(findings)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "Recorded: %s\n\n", now.Format(time.RFC3339))

	b.WriteString("## Findings\n\n")
	if len(findings) == 0 {
		b.WriteString("No findings — clean pass.\n\n")
	} else {
		for _, sev := range qaSeverities {
			for _, f := range findings {
				if f.Severity != sev {
					continue
				}
				fmt.Fprintf(&b, "### %s — %s\n\n", f.Severity, f.Title)
				if f.Evidence != "" {
					fmt.Fprintf(&b, "- evidence: %s\n", f.Evidence)
				}
				if f.Path != "" {
					fmt.Fprintf(&b, "- path: %s\n", f.Path)
				}
				b.WriteString("\n")
			}
		}
	}
	fmt.Fprintf(&b, "Counts: %d findings (%d blocker, %d major, %d minor, %d cosmetic)\n\n",
		len(findings), counts[qaSeverityBlocker], counts[qaSeverityMajor], counts[qaSeverityMinor], counts[qaSeverityCosmetic])

	b.WriteString("## Recorded checks\n\n")
	if len(checks) == 0 {
		b.WriteString("None recorded (no scope/checks provided).\n")
		return b.String()
	}
	if !recorded {
		b.WriteString("Not recorded: the checks were prepared, but the plan write-back failed. The checks below are listed for reference only.\n\n")
		if failure != "" {
			fmt.Fprintf(&b, "Reason: %s\n\n", failure)
		}
		for _, a := range checks {
			summary := a.Check
			if summary == "" {
				summary = plancontract.KindDescription(a.Kind)
			}
			fmt.Fprintf(&b, "- %s (%s): %s\n", a.ID, a.Kind, summary)
		}
		return b.String()
	}
	fmt.Fprintf(&b, "Plan revision: %d\n\n", revision)
	for _, a := range checks {
		summary := a.Check
		if summary == "" {
			summary = plancontract.KindDescription(a.Kind)
		}
		fmt.Fprintf(&b, "- %s (%s): %s\n", a.ID, a.Kind, summary)
	}
	return b.String()
}

// qaSeverityCounts counts findings per severity.
func qaSeverityCounts(findings []qaFinding) map[string]int {
	c := map[string]int{}
	for _, f := range findings {
		c[f.Severity]++
	}
	return c
}
