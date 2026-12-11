package platformauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/runner"
)

// Client speaks to one platform, with the sign-in token when it has one.
type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

// NewClient returns a client for baseURL; token may be empty before login.
func NewClient(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, HTTPClient: &http.Client{Timeout: 30 * time.Second}}
}

// StartLogin asks the platform for a device code to sign this CLI in.
func (c *Client) StartLogin(ctx context.Context, name, goos, arch string) (*runner.DeviceStart, error) {
	var out runner.DeviceStart
	status, err := c.do(ctx, http.MethodPost, "/cli/device", map[string]string{"name": name, "os": goos, "arch": arch}, &out)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("starting sign-in: platform returned %d", status)
	}
	return &out, nil
}

// Granted is a successful sign-in.
type Granted struct {
	AccessToken  string `json:"access_token"`
	AccountEmail string `json:"account_email"`
}

// PollLogin checks whether the person approved the sign-in; the outcomes are
// the runner device flow's (runner.ErrAuthorizationPending and the rest).
func (c *Client) PollLogin(ctx context.Context, deviceCode string) (*Granted, error) {
	var out Granted
	status, err := c.do(ctx, http.MethodPost, "/runners/device/poll", map[string]string{"device_code": deviceCode}, &out)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		if out.AccessToken == "" {
			return nil, errors.New("platform approved the sign-in but returned no token")
		}
		return &out, nil
	case http.StatusPreconditionRequired:
		return nil, runner.ErrAuthorizationPending
	case http.StatusTooManyRequests:
		return nil, runner.ErrSlowDown
	case http.StatusForbidden:
		return nil, runner.ErrAccessDenied
	case http.StatusGone:
		return nil, runner.ErrExpiredToken
	case http.StatusConflict:
		return nil, errors.New("your account has the most access tokens allowed; revoke one under Account → Developer and sign in again")
	default:
		return nil, fmt.Errorf("polling sign-in: platform returned %d", status)
	}
}

// Account is who the CLI is signed in as.
type Account struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Plan   string `json:"plan"`
	// MCPAllowed is whether the account's plan includes the platform's MCP
	// server, which the sign-in token reaches.
	MCPAllowed bool `json:"mcp_allowed"`
}

// WhoAmI reads the signed-in account.
func (c *Client) WhoAmI(ctx context.Context) (*Account, error) {
	var out Account
	status, err := c.do(ctx, http.MethodGet, "/cli/whoami", nil, &out)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		return nil, ErrNotSignedIn
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("reading the account: platform returned %d", status)
	}
	return &out, nil
}

// Logout revokes the client's token on the platform. A token the platform
// no longer accepts (already revoked) is not an error.
func (c *Client) Logout(ctx context.Context) error {
	status, err := c.do(ctx, http.MethodPost, "/cli/logout", nil, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusUnauthorized {
		return fmt.Errorf("revoking the sign-in: platform returned %d", status)
	}
	return nil
}

// LinkRequest describes the machine (and, for a GPU, its engine) to link.
type LinkRequest struct {
	Name   string `json:"name"`
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Mode   string `json:"mode,omitempty"`
	Engine string `json:"engine,omitempty"`
}

// Linked is a machine linked with the sign-in: the runner's or link's id,
// its key (shown once) and the account it landed on.
type Linked struct {
	RunnerID     string `json:"runner_id,omitempty"`
	LinkID       string `json:"link_id,omitempty"`
	APIKey       string `json:"api_key"`
	AccountEmail string `json:"account_email"`
}

// LinkRunner links this machine as a runner on the signed-in account.
func (c *Client) LinkRunner(ctx context.Context, req LinkRequest) (*Linked, error) {
	return c.link(ctx, "/cli/runners", req)
}

// LinkGPU links a GPU on this machine to the signed-in account.
func (c *Client) LinkGPU(ctx context.Context, req LinkRequest) (*Linked, error) {
	return c.link(ctx, "/cli/gpus", req)
}

func (c *Client) link(ctx context.Context, path string, req LinkRequest) (*Linked, error) {
	var out Linked
	var refusal struct {
		Error string `json:"error"`
	}
	status, body, err := c.doRaw(ctx, http.MethodPost, path, req)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusOK:
		if err := json.Unmarshal(body, &out); err != nil || out.APIKey == "" {
			return nil, errors.New("platform linked the machine but returned no key")
		}
		return &out, nil
	case status == http.StatusUnauthorized:
		return nil, ErrNotSignedIn
	case json.Unmarshal(body, &refusal) == nil && refusal.Error != "":
		return nil, errors.New(refusal.Error)
	default:
		return nil, fmt.Errorf("linking: platform returned %d", status)
	}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) (int, error) {
	status, data, err := c.doRaw(ctx, method, path, body)
	if err != nil {
		return status, err
	}
	if status == http.StatusOK && out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return status, fmt.Errorf("decoding response: %w", err)
		}
	}
	return status, nil
}

func (c *Client) doRaw(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("encoding request: %w", err)
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, data, err
}

// Credits is the signed-in account's platform credit position, as served by
// GET /cli/credits (the same numbers the platform's web UI shows). Amounts are
// credits, not dollars.
type Credits struct {
	// Ledger identifies the accounting ledger the numbers come from (v2).
	Ledger string `json:"ledger"`
	// Plan is the account's platform tier ("free", "pro", ...).
	Plan string `json:"plan"`
	// AllowanceGranted/Remaining are the monthly allowance bucket.
	AllowanceGranted   float64 `json:"allowance_granted"`
	AllowanceRemaining float64 `json:"allowance_remaining"`
	// WelcomeGranted/Remaining are the welcome-credit bucket (null
	// timestamps when the account holds no live welcome grant).
	WelcomeGranted   float64 `json:"welcome_granted"`
	WelcomeRemaining float64 `json:"welcome_remaining"`
	WelcomeExpiresAt *string `json:"welcome_expires_at"`
	// PackRemaining is credits left on purchased packs.
	PackRemaining float64 `json:"pack_remaining"`
	// TotalRemaining is allowance + welcome + pack.
	TotalRemaining float64 `json:"total_remaining"`
	// RefreshesAt is when the monthly allowance resets (null when unknown).
	RefreshesAt *string `json:"refreshes_at"`
	// AccountKind is "user", "team", ...
	AccountKind string `json:"account_kind"`
}

// Credits reads the signed-in account's credit position. A platform that no
// longer exposes /cli/credits answers an error the caller can tolerate
// (the credits badge simply stays hidden).
func (c *Client) Credits(ctx context.Context) (*Credits, error) {
	var out Credits
	status, err := c.do(ctx, http.MethodGet, "/cli/credits", nil, &out)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		return nil, ErrNotSignedIn
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("reading credits: platform returned %d", status)
	}
	return &out, nil
}

// Models returns the ids of the platform-managed models the signed-in account
// is entitled to — the same list the platform's /internal/llm/v1/models
// endpoint advertises (every tier sees the managed alias; paid tiers also
// see the models the admin offers).
func (c *Client) Models(ctx context.Context) ([]string, error) {
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	status, err := c.do(ctx, http.MethodGet, "/internal/llm/v1/models", nil, &out)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		return nil, ErrNotSignedIn
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("reading the platform model list: platform returned %d", status)
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		if strings.TrimSpace(m.ID) != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// LoadPlatformClient resolves the saved sign-in against the platform and
// returns a client for it. The caller is responsible for any error text.
func LoadPlatformClient() (*Client, *Login, error) {
	login, token, ok := Load()
	if !ok {
		return nil, nil, ErrNotSignedIn
	}
	return NewClient(login.PlatformURL, token), login, nil
}
