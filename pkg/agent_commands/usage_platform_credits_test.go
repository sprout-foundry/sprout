package commands

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

func TestPrintPlatformCreditsSectionRendersAllocation(t *testing.T) {
	refreshes := "2027-01-01T00:00:00Z"
	expires := "2026-12-10T00:00:00Z"
	credits := &platformauth.Credits{
		Ledger:             "v2",
		Plan:               "pro",
		AccountKind:        "personal",
		AllowanceGranted:   750,
		AllowanceRemaining: 500.25,
		WelcomeGranted:     100,
		WelcomeRemaining:   90,
		WelcomeExpiresAt:   &expires,
		PackRemaining:      42,
		TotalRemaining:     632.25,
		RefreshesAt:        &refreshes,
	}
	var buf bytes.Buffer
	printPlatformCreditsSection(credits, true, &buf)
	out := buf.String()
	for _, want := range []string{"Platform credits", "plan pro", "personal", "Allowance", "500", "refreshes 2027-01-01", "Welcome", "90 remaining", "expires 2026-12-10", "Packs", "42 remaining", "Total", "632"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

// TestPrintPlatformCreditsSectionSignedOutSilent pins that a CLI with no
// sign-in renders nothing — the platform is irrelevant to that user and the
// /usage output stays identical to before the platform integration.
func TestPrintPlatformCreditsSectionSignedOutSilent(t *testing.T) {
	var buf bytes.Buffer
	printPlatformCreditsSection(nil, false, &buf)
	if buf.Len() != 0 {
		t.Errorf("signed-out /usage should print nothing, got:\n%s", buf.String())
	}
}

// TestPrintPlatformCreditsSectionReachabilityNote pins that a signed-in user
// whose platform fetch failed gets a brief note, not silence.
func TestPrintPlatformCreditsSectionReachabilityNote(t *testing.T) {
	var buf bytes.Buffer
	printPlatformCreditsSection(nil, true, &buf)
	if !strings.Contains(buf.String(), "Couldn't reach the platform") {
		t.Errorf("reachability note missing; got:\n%s", buf.String())
	}
}

func TestFormatCreditTimestampDateOnly(t *testing.T) {
	if got := formatCreditTimestamp("2027-01-01T00:00:00Z"); got != "2027-01-01" {
		t.Errorf("date = %q, want 2027-01-01", got)
	}
	if got := formatCreditTimestamp("not-a-stamp"); got != "not-a-stamp" {
		t.Errorf("unparsable stamp should print verbatim, got %q", got)
	}
}

func TestFetchPlatformCreditsSignedOutReturnsNil(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	credits, signedIn := fetchPlatformCredits()
	if credits != nil {
		t.Errorf("fetchPlatformCredits() = %+v, want nil when signed out", credits)
	}
	if signedIn {
		t.Error("fetchPlatformCredits() should report not-signed-in when signed out")
	}
}

// TestPrintPlatformCreditsSectionEmptyLedgerSilent pins that an account with
// no credit allocation renders nothing — zeros are not a meaningful badge.
func TestPrintPlatformCreditsSectionEmptyLedgerSilent(t *testing.T) {
	var buf bytes.Buffer
	printPlatformCreditsSection(&platformauth.Credits{Plan: "free", AccountKind: "user"}, true, &buf)
	if buf.Len() != 0 {
		t.Errorf("empty-ledger account should render nothing, got:\n%s", buf.String())
	}
}
