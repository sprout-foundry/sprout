package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Markdown renders the result compactly for the calling model and for display.
func (r *ReviewChangesResult) Markdown() string {
	var b strings.Builder
	var tokens int
	for _, run := range r.Reviewers {
		tokens += run.TokensUsed
	}
	fmt.Fprintf(&b, "Review verdict: %s — %d MUST_FIX, %d VERIFY, %d NOTE (%d reviewer(s), %s, %d tokens)\n",
		r.Verdict, countSeverity(r.Findings, "MUST_FIX"), countSeverity(r.Findings, "VERIFY"), countSeverity(r.Findings, "NOTE"),
		len(r.Reviewers), r.Elapsed.Round(time.Second), tokens)

	// Tree disclosure: which repository and HEAD this review resolved to.
	// The caller checks this line before trusting the findings — a range
	// like <sha>..HEAD resolves against THIS HEAD, and in a multi-worktree
	// setup the wrong tree produces confident nonsense.
	if r.RepoRoot != "" || r.Branch != "" {
		fmt.Fprintf(&b, "Reviewed tree: %s (HEAD %s)\n", r.RepoRoot, orDash(r.Branch))
	}

	for _, severity := range []string{"MUST_FIX", "VERIFY", "NOTE"} {
		first := true
		for _, f := range r.Findings {
			if f.Severity != severity {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n## %s\n", severity)
				first = false
			}
			loc := f.File
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
			if loc != "" {
				loc += " — "
			}
			fmt.Fprintf(&b, "- %s%s\n", loc, f.Issue)
			if f.Evidence != "" {
				fmt.Fprintf(&b, "  - evidence: %s\n", f.Evidence)
			}
			if f.Fix != "" {
				fmt.Fprintf(&b, "  - fix: %s\n", f.Fix)
			}
		}
	}
	if len(r.Findings) == 0 && r.Verdict == "APPROVE" {
		b.WriteString("\nNo issues found.\n")
	}

	for _, run := range r.Reviewers {
		if run.Error == "" && run.Unstructured == "" {
			continue
		}
		fmt.Fprintf(&b, "\n## Reviewer %s", run.ID)
		if len(run.Files) > 0 {
			fmt.Fprintf(&b, " (%s)", strings.Join(run.Files, ", "))
		}
		b.WriteString("\n")
		if run.Error != "" {
			fmt.Fprintf(&b, "Error: %s\n", run.Error)
		}
		if run.Unstructured != "" {
			fmt.Fprintf(&b, "Unstructured report:\n%s\n", run.Unstructured)
		}
	}
	return b.String()
}

// GuidanceJSON renders findings as {"MUST_FIX": [...], "VERIFY": [...],
// "NOTE": [...]} with issue/evidence/suggestion/file entries — the shape the
// web UI review tab's fix picker parses.
func (r *ReviewChangesResult) GuidanceJSON() string {
	sections := map[string][]map[string]string{}
	for _, f := range r.Findings {
		entry := map[string]string{"issue": f.Issue}
		if f.Evidence != "" {
			entry["evidence"] = f.Evidence
		}
		if f.Fix != "" {
			entry["suggestion"] = f.Fix
		}
		if f.File != "" {
			entry["file"] = f.File
			if f.Line > 0 {
				entry["file"] = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
		}
		sections[f.Severity] = append(sections[f.Severity], entry)
	}
	if len(sections) == 0 {
		return ""
	}
	out, err := json.Marshal(sections)
	if err != nil {
		return ""
	}
	return string(out)
}

// Summary is the one-line verdict and finding counts.
func (r *ReviewChangesResult) Summary() string {
	return strings.SplitN(r.Markdown(), "\n", 2)[0]
}
