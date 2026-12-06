package acp

import "encoding/json"

// ProtocolVersion is the ACP major version this package implements.
const ProtocolVersion = 1

// Method and notification names this package handles.
const (
	MethodInitialize          = "initialize"
	MethodSessionNew          = "session/new"
	MethodSessionList         = "session/list"
	MethodSessionClose        = "session/close"
	MethodSessionPrompt       = "session/prompt"
	MethodSessionCancel       = "session/cancel"
	MethodRequestPermission   = "session/request_permission"
	MethodSessionLoad         = "session/load"
	NotificationSessionUpdate = "session/update"
	NotificationSessionCancel = "session/cancel"
)

// Stop reasons a `session/prompt` result may carry. Sprout maps its turn
// termination reasons onto the ACP stop reasons: a turn either finishes
// (end_turn, or max_tokens / max_turn_requests when it stopped on a limit),
// is cancelled, ends because the client refused a permission request
// (refusal), or fails and is answered with an error instead.
const (
	StopReasonEndTurn         = "end_turn"
	StopReasonMaxTokens       = "max_tokens"
	StopReasonMaxTurnRequests = "max_turn_requests"
	StopReasonCancelled       = "cancelled"
	StopReasonRefusal         = "refusal"
)

// PermissionCapabilityMetaKey marks the agent-side extension advertised under
// agentCapabilities._meta: ACP v1 has no field of its own for permission
// requests, so the agent declares that it will ask.
const PermissionCapabilityMetaKey = "com.sprout/permission"

// JSON-RPC and ACP error codes.
// See https://agentclientprotocol.com/protocol/v1/error#error-codes
const (
	CodeParseError       = -32700
	CodeInvalidRequest   = -32600
	CodeMethodNotFound   = -32601
	CodeInvalidParams    = -32602
	CodeInternalError    = -32603
	CodeResourceNotFound = -32002
)

// Implementation identifies a client or agent.
type Implementation struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

// InitializeParams is the payload of an `initialize` request. Client
// capabilities are carried through verbatim: this phase needs none of them.
type InitializeParams struct {
	ProtocolVersion    int             `json:"protocolVersion"`
	ClientCapabilities json.RawMessage `json:"clientCapabilities,omitempty"`
	ClientInfo         *Implementation `json:"clientInfo,omitempty"`
}

// InitializeResult is the `initialize` response.
type InitializeResult struct {
	ProtocolVersion   int               `json:"protocolVersion"`
	AgentCapabilities AgentCapabilities `json:"agentCapabilities"`
	AgentInfo         Implementation    `json:"agentInfo"`
	AuthMethods       []any             `json:"authMethods"`
}

// AgentCapabilities advertises what this agent supports. ACP clients treat an
// omitted field as unsupported, so nothing is advertised speculatively.
type AgentCapabilities struct {
	LoadSession         bool                 `json:"loadSession"`
	PromptCapabilities  *PromptCapabilities  `json:"promptCapabilities,omitempty"`
	MCPCapabilities     *MCPCapabilities     `json:"mcpCapabilities,omitempty"`
	SessionCapabilities *SessionCapabilities `json:"sessionCapabilities,omitempty"`
	// Meta carries agent-extension flags. There is no v1 field for the
	// permission flow, so PermissionCapabilityMetaKey announces it here.
	Meta map[string]any `json:"_meta,omitempty"`
}

// PromptCapabilities lists the prompt content blocks the agent accepts.
// Only text and resource_link (the ACP baseline) are accepted in this phase.
type PromptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

// MCPCapabilities lists the MCP transports the agent can dial. Stdio is the
// baseline transport all ACP agents support and is deliberately not advertised;
// only HTTP/SSE are optional, so they are the only fields. Sprout is stdio-only,
// so if it is advertised at all it carries http:false and sse:false.
type MCPCapabilities struct {
	HTTP bool `json:"http"`
	SSE  bool `json:"sse"`
}

// SessionCapabilities lists the optional session methods the agent supports.
// A non-nil marker object advertises support; nil omits it.
type SessionCapabilities struct {
	List  *struct{} `json:"list,omitempty"`
	Close *struct{} `json:"close,omitempty"`
}

// SessionNewParams is the payload of `session/new`.
type SessionNewParams struct {
	CWD        string      `json:"cwd"`
	MCPServers []MCPServer `json:"mcpServers,omitempty"`
}

// MCPServer is an MCP server the client wants the agent to connect to. A
// server is stdio when command is present and HTTP/SSE when url is present;
// stdio is the only transport sprout connects in this phase.
type MCPServer struct {
	Name    string        `json:"name"`
	Command string        `json:"command,omitempty"`
	Args    []string      `json:"args,omitempty"`
	Env     []EnvVariable `json:"env,omitempty"`
	URL     string        `json:"url,omitempty"`
	Headers []HTTPHeader  `json:"headers,omitempty"`
}

// EnvVariable is one environment entry of a stdio MCP server.
type EnvVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// HTTPHeader is one header of an HTTP/SSE MCP server.
type HTTPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SessionNewResult is the `session/new` response. MCPServers echoes each
// configured server back — redacted, status included — so the client knows
// what was actually dialled.
type SessionNewResult struct {
	SessionID  string                `json:"sessionId"`
	MCPServers []SessionServerResult `json:"mcpServers,omitempty"`
}

// SessionServerStatus is what happened to one configured server.
type SessionServerStatus string

const (
	SessionServerStatusConnected SessionServerStatus = "connected"
	SessionServerStatusFailed    SessionServerStatus = "failed"
	SessionServerStatusIgnored   SessionServerStatus = "ignored"
)

// SessionServerResult is the redacted echo of one configured server. Env and
// header values are never echoed; only the command, its (redacted) args and
// the dial outcome.
type SessionServerResult struct {
	Name      string              `json:"name"`
	Transport string              `json:"transport"`
	Command   string              `json:"command,omitempty"`
	Args      []string            `json:"args,omitempty"`
	Status    SessionServerStatus `json:"status"`
	Note      string              `json:"note,omitempty"`
}

// SessionListParams is the payload of `session/list`. cwd and cursor are the
// ACP parameters; sessionID narrows the answer to a single live session.
type SessionListParams struct {
	SessionID string `json:"sessionId,omitempty"`
	CWD       string `json:"cwd,omitempty"`
	Cursor    string `json:"cursor,omitempty"`
}

// SessionListResult is the `session/list` response.
type SessionListResult struct {
	Sessions   []SessionInfo `json:"sessions"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

// SessionInfo describes one session in `session/list`.
type SessionInfo struct {
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd"`
	Title     string `json:"title,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// SessionCloseParams is the payload of `session/close`.
type SessionCloseParams struct {
	SessionID string `json:"sessionId"`
}

// SessionLoadParams is the payload of `session/load`. The cwd must match the
// cwd the session was created in: a client that loads a session against a
// different project must fail loudly, not attach to a different workspace.
type SessionLoadParams struct {
	SessionID  string      `json:"sessionId"`
	CWD        string      `json:"cwd"`
	MCPServers []MCPServer `json:"mcpServers,omitempty"`
}

// SessionLoadResult is the `session/load` response.
type SessionLoadResult struct {
	SessionID string `json:"sessionId"`
}

// SessionUpdateParams is the payload of a `session/update` notification.
// Update carries one of the ACP update objects; only its sessionUpdate
// discriminator is validated here.
type SessionUpdateParams struct {
	SessionID string         `json:"sessionId"`
	Update    map[string]any `json:"update"`
}

// ContentBlock is one entry of a `session/prompt` prompt array. Only text
// blocks are used; the other fields exist so their presence can be logged and
// ignored rather than failing the turn.
type ContentBlock struct {
	Type     string       `json:"type"`
	Text     string       `json:"text,omitempty"`
	Data     string       `json:"data,omitempty"`
	URL      string       `json:"url,omitempty"`
	Resource *LinkContent `json:"resource,omitempty"`
}

// LinkContent is the payload of a resource_link (or embedded resource) block.
type LinkContent struct {
	URI  string `json:"uri,omitempty"`
	Text string `json:"text,omitempty"`
}

// SessionPromptParams is the payload of `session/prompt`.
type SessionPromptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []ContentBlock `json:"prompt"`
}

// SessionPromptResult is the `session/prompt` response.
type SessionPromptResult struct {
	StopReason string `json:"stopReason"`
}

// SessionCancelParams is the payload of the `session/cancel` notification.
type SessionCancelParams struct {
	SessionID string `json:"sessionId"`
}
