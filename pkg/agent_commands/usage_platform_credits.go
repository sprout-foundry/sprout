package commands

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// fetchPlatformCredits asks the signed-in platform for the account's credit
// allocation. It returns (nil, false) when the CLI has no sign-in — the
// platform is irrelevant to that user and nothing is rendered. It returns
// (nil, true) when a sign-in exists but the platform cannot be reached
// (bounded to 3 seconds so a hanging platform never stalls the /usage
// command) — the caller renders a brief note rather than an error.
func fetchPlatformCredits() (*platformauth.Credits, bool) {
	client, _, err := platformauth.LoadPlatformClient()
	if err != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	credits, err := client.Credits(ctx)
	if err != nil || credits == nil {
		return nil, true
	}
	return credits, true
}

// formatCreditTimestamp trims a raw RFC3339 stamp down to the date portion so
// the dashboard stays readable; anything unparsable is printed verbatim.
func formatCreditTimestamp(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("2006-01-02")
}

// printPlatformCreditsSection renders the platform credits block for /usage.
// signedIn is true when a sign-in exists (so a failed fetch is a platform
// problem worth mentioning); a signed-out user sees nothing — the platform
// is irrelevant to them and the output stays identical to before.
func printPlatformCreditsSection(credits *platformauth.Credits, signedIn bool, w io.Writer) {
	if credits == nil {
		if signedIn {
			_, _ = fmt.Fprintln(w)
			_, _ = fmt.Fprintln(w, " Platform credits")
			_, _ = fmt.Fprintln(w, "   Couldn't reach the platform — your credit allocation is unavailable right now.")
		}
		return
	}
	// An account with no credit ledger (no allowance, welcome grant, or
	// packs) renders nothing — a block of zeros would read as a drained
	// balance for an account that simply has no allocation.
	if credits.TotalRemaining == 0 && credits.AllowanceGranted == 0 &&
		credits.WelcomeGranted == 0 && credits.PackRemaining == 0 {
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintf(w, " Platform credits (account-level)   plan %s", credits.Plan)
	if credits.AccountKind != "" {
		_, _ = fmt.Fprintf(w, " · %s", credits.AccountKind)
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, " ──────────────────────────────────────────────────────────────────")
	_, _ = fmt.Fprintf(w, "  Allowance    %s remaining (of %s granted)", formatCredits(credits.AllowanceRemaining), formatCredits(credits.AllowanceGranted))
	if credits.RefreshesAt != nil && *credits.RefreshesAt != "" {
		_, _ = fmt.Fprintf(w, " · refreshes %s", formatCreditTimestamp(*credits.RefreshesAt))
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintf(w, "  Welcome      %s remaining (of %s granted)", formatCredits(credits.WelcomeRemaining), formatCredits(credits.WelcomeGranted))
	if credits.WelcomeExpiresAt != nil && *credits.WelcomeExpiresAt != "" {
		_, _ = fmt.Fprintf(w, " · expires %s", formatCreditTimestamp(*credits.WelcomeExpiresAt))
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintf(w, "  Packs        %s remaining\n", formatCredits(credits.PackRemaining))
	_, _ = fmt.Fprintf(w, "  Total        %s remaining\n", formatCredits(credits.TotalRemaining))
}

// formatCredits renders a credit amount compactly — whole credits by default.
func formatCredits(n float64) string {
	if n < 0 {
		n = 0
	}
	if n >= 10 {
		return fmt.Sprintf("%.0f", n)
	}
	return fmt.Sprintf("%.1f", n)
}
