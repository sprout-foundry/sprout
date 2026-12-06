package acp

import (
	"encoding/json"
	"fmt"

	"github.com/sprout-foundry/sprout/pkg/security"
)

// Permission option ids. They are the protocol's optionId values, stable
// because the client echoes one back verbatim.
const (
	permissionOptionAllowOnce    = "allow_once"
	permissionOptionAllowAlways  = "allow_always"
	permissionOptionRejectOnce   = "reject_once"
	permissionOptionRejectAlways = "reject_always"
	permissionOutcomeSelected    = "selected"
	permissionToolStatusPending  = "pending"
)

// PermissionRequestParams is the payload of a `session/request_permission`
// request the agent sends to the client.
type PermissionRequestParams struct {
	SessionID string                   `json:"sessionId"`
	ToolCall  PermissionToolCallUpdate `json:"toolCall"`
	Options   []PermissionOption       `json:"options"`
}

// PermissionToolCallUpdate identifies the call the decision is about. It is
// the ACP ToolCallUpdate shape, so a client that already holds the call's
// tool_call update can match it by toolCallId.
type PermissionToolCallUpdate struct {
	ToolCallID string         `json:"toolCallId,omitempty"`
	Title      string         `json:"title"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	RawInput   any            `json:"rawInput,omitempty"`
	Meta       map[string]any `json:"_meta,omitempty"`
}

// PermissionOption is one answer the client may pick.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// PermissionOutcome is the selected (or cancelled) outcome.
type PermissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

// PermissionRequestResult is the client's answer to `session/request_permission`.
type PermissionRequestResult struct {
	Outcome PermissionOutcome `json:"outcome"`
}

// permissionOptions are the four answers every request offers. The set is
// fixed so the client's UI is predictable; grant persistence follows the
// agent's own allowlist rules, not a new mechanism.
func permissionOptions() []PermissionOption {
	return []PermissionOption{
		{OptionID: permissionOptionAllowOnce, Name: "Allow once", Kind: "allow_once"},
		{OptionID: permissionOptionAllowAlways, Name: "Always allow this tool", Kind: "allow_always"},
		{OptionID: permissionOptionRejectOnce, Name: "Reject once", Kind: "reject_once"},
		{OptionID: permissionOptionRejectAlways, Name: "Always reject this tool", Kind: "reject_always"},
	}
}

// decisionForOutcome maps the client's answer onto the approval manager's
// decision. Only an explicit selection of an allow option approves; a
// cancelled outcome, an unknown option id, a nil result or a parse failure
// all deny, so a malformed answer can never let a tool through.
func decisionForOutcome(result *PermissionRequestResult) security.ApprovalDecision {
	if result == nil || result.Outcome.Outcome != permissionOutcomeSelected {
		return security.ApprovalDeny
	}
	switch result.Outcome.OptionID {
	case permissionOptionAllowOnce:
		return security.ApprovalApproveOnce
	case permissionOptionAllowAlways:
		return security.ApprovalApproveAlways
	default:
		return security.ApprovalDeny
	}
}

// decodePermissionResult reads the result of a `session/request_permission`
// response. A JSON-RPC error is reported as an error, which the caller treats
// as a denial.
func decodePermissionResult(msg *Message) (*PermissionRequestResult, error) {
	if msg == nil {
		return nil, fmt.Errorf("empty permission response")
	}
	if msg.Error != nil {
		return nil, msg.Error
	}
	var result PermissionRequestResult
	if err := json.Unmarshal(msg.Result, &result); err != nil {
		return nil, fmt.Errorf("decode permission result: %w", err)
	}
	return &result, nil
}
