# Data Model: Independent Go MCP SDK for Protocol 2026-07-28

**Feature**: `001-go-mcp-sdk` | **Date**: 2026-11-20 | **Plan**: [plan.md](./plan.md) | **Spec**: [spec.md](./spec.md) | **Research**: [research.md](./research.md)

This is a design artifact for a Go library, not a database schema. It describes the
protocol and domain entities as Go-level types (structs, interfaces, constants) together
with their wire representation, the package that owns each one, state transitions,
relationships, validation rules, and the typed error surface.

**Sketch convention.** Every `go` block below contains type declarations, constants, and
doc comments only — no function bodies and no method implementations. All timestamp and
network types (`time.Time`, `*http.Client`, `context.Context`) are Go standard library
types.

**Normative sources.** Behaviour is governed by [spec.md](./spec.md) (58 FRs, 11 NFRs,
15 SCs) and the Phase 0 decisions in [research.md](./research.md). Requirement ids are
cited inline; the spec is not restated here.

**Design invariants that shape every type** (R-003, R-004): all cross-package contracts
are `core` types; `client` and `server` import `core` only and receive transports, auth,
middleware, and loggers by injection; the protocol era is chosen once per connection and
never inferred from traffic (FR-051).

---

## Package map

Root module: `github.com/qi-lore/qi-mcp-sdk` (`go.mod` with zero `require` directives,
R-001, FR-039, FR-040, NFR-002). Nested modules carry every dependency (`adapters/*`,
`config`, `cmd`).

| # | Entity | Owning package | Notes |
|---|--------|----------------|-------|
| 1 | JSON-RPC Message | `core` | codec + error codes; no third-party deps |
| 2 | Request Metadata (`_meta`) | `core` | modern-era per-request context (FR-002, FR-003) |
| 3 | Capability Set | `core` | declared peer features (FR-014) |
| 4 | Tool Definition | `core` | registration types consumed by `server` (FR-013) |
| 5 | Resource Definition | `core` | registration types consumed by `server` (FR-013) |
| 6 | Prompt Definition | `core` | registration types consumed by `server` (FR-013) |
| 7 | Result Envelope (`resultType`) | `core` | typed outcome (FR-006) |
| 8 | MRTR trio (inputRequests / inputResponses / requestState) | `core` | driven by `client`, honoured by `server` (FR-007) |
| 9 | Session | `core` (type) / `client`, `server` (live instances) | modern: stateless; legacy: session id (FR-051–FR-053) |
| 10 | Protocol Era & Version Negotiation | `core` | `Era`, revisions, negotiation record (FR-005, FR-051, FR-054) |
| 11 | Transport | interface in `core`; implementations in `transport` | `transport.Stdio`, `transport.HTTP` (FR-019–FR-021, R-003) |
| 12 | Bearer Token / Authorization Resource | `auth` (contract types in `core`) | RFC 8707 matching (FR-025) |
| 13 | Logging Contract | `core` | injected `log/slog`-based sink, silent by default (FR-057) |
| 14 | Token Validator | interface in `core`; default impl in `auth` | pluggable contract + stdlib JWKS default (FR-025, R-008) |
| 15 | Hook | `core`; implementations/chains in `middleware` | middleware interception (FR-012, FR-017, FR-024, R-009) |
| 16 | Token Source | `core`; implementations in `auth` | outbound credential supply (FR-011) |
| 17 | Era | `core` | era selector enum (FR-051, R-004) |

---

## Entities

### 1. JSON-RPC Message

**Purpose**: the envelope carrying every exchange (FR-001; spec "Key Entities").

**Owning package**: `core`. **Wire**: JSON-RPC 2.0 objects; `jsonrpc` MUST be `"2.0"`.

```go
// RequestID is a JSON-RPC 2.0 correlation id: a string or an integer. Never null
// in MCP. Its raw form is preserved so ids round-trip byte-for-byte (edge case:
// "duplicate/serializing request id").
type RequestID = json.RawMessage

// Request is an id-bearing call that expects exactly one Response (FR-001).
type Request struct {
	JSONRPC string          `json:"jsonrpc"`          // MUST be "2.0"
	ID      RequestID       `json:"id"`               // correlation id; must be unique among in-flight ids
	Method  string          `json:"method"`           // e.g. "tools/call", "server/discover"
	Params  json.RawMessage `json:"params,omitempty"`
}

// Notification is an id-less message; no response is ever returned for it (FR-001, FR-009).
type Notification struct {
	JSONRPC string          `json:"jsonrpc"` // MUST be "2.0"
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response carries exactly one of Result or Error — never both, never neither (FR-001).
type Response struct {
	JSONRPC string          `json:"jsonrpc"` // MUST be "2.0"
	ID      RequestID       `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is the JSON-RPC 2.0 error object (FR-001, FR-018).
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Standard JSON-RPC 2.0 error codes used by the codec and dispatch (FR-018).
const (
	CodeParseError     = -32700 // malformed JSON body
	CodeInvalidRequest = -32600 // structurally invalid envelope
	CodeMethodNotFound = -32601 // unknown or unadvertised method
	CodeInvalidParams  = -32602 // invalid params, including missing/incomplete _meta
	CodeInternalError  = -32603 // handler failure
)
```

**Constraints**: exactly one of `Result`/`Error` on a `Response`; `jsonrpc` is always
`"2.0"`; notifications carry no `id` (edge case "malformed JSON-RPC envelope"; FR-018).

---

### 2. Request Metadata (`_meta`)

**Purpose**: the per-request protocol context that replaces connection state in the modern
era (FR-002, FR-003; spec "Key Entities").

**Owning package**: `core`. **Wire**: the `_meta` member of a request's `params`.

```go
// MetaKey is a fully-qualified MCP _meta key.
type MetaKey string

// Required MCP _meta keys (FR-002).
const (
	MetaKeyProtocolVersion    MetaKey = "io.modelcontextprotocol/protocolVersion"
	MetaKeyClientCapabilities MetaKey = "io.modelcontextprotocol/clientCapabilities"
)

// Meta is the per-request metadata block (FR-002, FR-003). It is supplied fresh on
// every request and is NEVER inherited from a previous request on the same connection.
type Meta struct {
	// ProtocolVersion MUST equal a supported revision and MUST be present (FR-002).
	ProtocolVersion string `json:"io.modelcontextprotocol/protocolVersion"`
	// ClientCapabilities MUST be present (FR-002).
	ClientCapabilities *CapabilitySet `json:"io.modelcontextprotocol/clientCapabilities"`
	// Extra holds request-scoped extension keys; unknown keys are preserved verbatim.
	Extra map[string]json.RawMessage `json:"-"`
}
```

**Constraints**: both required keys MUST be present, else the request is rejected with
`-32602` and HTTP 400 where applicable (FR-002, FR-018; edge case "missing or incomplete
`_meta`"). Modern-era only — the legacy path carries no `_meta` requirement (see
"Era differences").

---

### 3. Capability Set

**Purpose**: declares which features a peer offers (FR-014; spec "Key Entities").

**Owning package**: `core`. **Wire**: capability objects inside `server/discover` results,
`initialize` results, and `_meta.clientCapabilities`.

```go
// CapabilitySet is the declared feature set of a server or client (FR-014).
type CapabilitySet struct {
	Tools       *ToolsCapability       `json:"tools,omitempty"`       // server
	Resources   *ResourcesCapability   `json:"resources,omitempty"`   // server
	Prompts     *PromptsCapability     `json:"prompts,omitempty"`     // server
	Elicitation *ElicitationCapability `json:"elicitation,omitempty"` // client
}

// Sub-capabilities.
type ToolsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}
type ResourcesCapability struct {
	Subscribe   bool `json:"subscribe,omitempty"`
	ListChanged bool `json:"listChanged,omitempty"`
}
type PromptsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}
type ElicitationCapability struct {
	Enabled bool `json:"enabled,omitempty"`
}
```

**Constraints**: a call to an operation the peer did not advertise MUST NOT be dispatched
as if present — an unadvertised/unknown method yields `-32601` (FR-014, FR-018; edge case
"unregistered method").

---

### 4. Tool Definition

**Purpose**: a callable operation registered on a server (FR-013, FR-015).

**Owning package**: `core` (registration surface in `server`).

```go
// ToolDefinition is a callable operation (FR-013, FR-015).
type ToolDefinition struct {
	Name         string      `json:"name"`                   // MUST satisfy MCP tool name rules (FR-013)
	Description  string      `json:"description,omitempty"`
	InputSchema  *JSONSchema `json:"inputSchema"`            // required; bounded validation (FR-008, R-007)
	OutputSchema *JSONSchema `json:"outputSchema,omitempty"` // optional
}
```

**Constraints**: unique `Name` within one server; `Name` MUST satisfy the MCP tool name
rules; a violation fails at registration time with a typed error and MUST NOT shadow or
replace an existing registration (FR-013, SC-015; edge case "duplicate or malformed
registration").

---

### 5. Resource Definition

**Purpose**: a readable data source registered on a server (FR-013, FR-015).

**Owning package**: `core` (registration surface in `server`).

```go
// ResourceDefinition is a readable data source (FR-013, FR-015). Exactly one of URI
// or URITemplate is set.
type ResourceDefinition struct {
	URI         string `json:"uri,omitempty"`         // fixed URI
	URITemplate string `json:"uriTemplate,omitempty"` // templated URI (RFC 6570 shape)
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`    // declared media type
}
```

**Constraints**: exactly one of `URI`/`URITemplate` MUST be set; the resource identifier
(`URI`, or `URITemplate` for a template) MUST be unique within one server; collision fails at
registration time (FR-013, SC-015). `Name` is a display label: it is not the uniqueness key
and is not validated as an identifier — settled in [research.md](./research.md) R-019. MCP
name rules apply where MCP defines a name as the identifier, which for resources is the URI.

---

### 6. Prompt Definition

**Purpose**: a reusable templated message registered on a server (FR-013, FR-015).

**Owning package**: `core` (registration surface in `server`).

```go
// PromptDefinition is a reusable templated message (FR-013, FR-015).
type PromptDefinition struct {
	Name        string           `json:"name"`           // MUST satisfy MCP prompt name rules (FR-013)
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// PromptArgument is one declared prompt parameter.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}
```

**Constraints**: unique `Name`; MCP prompt name rules enforced at registration time with a
typed error (FR-013, SC-015).

---

### 6b. Handler payloads and shared value types

**Purpose**: the types the registration handlers and the bounded validator are declared to
take and return. `contracts/core-api.md` references these in its `server` package signatures
(`RegisterTool(def ToolDefinition, h ToolHandler)` where
`ToolHandler func(ctx, *ToolCall) (*ToolResult, error)`), so they are declared here rather
than left implicit.

**Owning package**: `core`.

```go
// JSONSchema is a JSON Schema document validated by the bounded subset validator
// (FR-008, R-007). It is retained verbatim: validation never rewrites the document.
// It marshals and unmarshals as the raw JSON document itself.
type JSONSchema struct {
	Raw json.RawMessage // the schema as supplied by the caller
}

func (s *JSONSchema) UnmarshalJSON(b []byte) error
func (s *JSONSchema) MarshalJSON() ([]byte, error)

// ToolCall is the decoded invocation passed to a ToolHandler.
type ToolCall struct {
	Name      string          `json:"name"`      // MUST match a registered tool
	Arguments json.RawMessage `json:"arguments"` // validated against InputSchema first
	Meta      *RequestMeta    `json:"_meta,omitempty"`
}

// ToolResult is what a ToolHandler returns. The MRTR fields are populated only when the
// handler asks the client for input (FR-006, FR-007).
type ToolResult struct {
	Content           []ContentBlock `json:"content"`                     // at least one block
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
	ResultType        ResultType      `json:"resultType,omitempty"`        // empty means complete
	InputRequests     []InputRequest  `json:"inputRequests,omitempty"`
	RequestState      *RequestState   `json:"requestState,omitempty"`
}

// ContentBlock is one returned content item; Type discriminates the variant. Only the
// fields meaningful for Type are set.
type ContentBlock struct {
	Type     string `json:"type"`               // "text", "image", "resource", ...
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`     // base64 for binary variants
	MimeType string `json:"mimeType,omitempty"`
	URI      string `json:"uri,omitempty"`
}

// TextContent returns a text ContentBlock. It exists so callers never hand-build the
// most common block and get the discriminator wrong.
func TextContent(text string) ContentBlock

// ResourceRead and PromptGet are the decoded requests passed to their handlers; the
// matching results carry Content/Messages plus the same optional MRTR fields as
// ToolResult and are declared with it in the implementation.
type ResourceRead struct {
	URI  string       `json:"uri"`
	Meta *RequestMeta `json:"_meta,omitempty"`
}

type PromptGet struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
	Meta      *RequestMeta      `json:"_meta,omitempty"`
}
```

**Constraints**: a handler never receives `_meta`-incomplete input — the server rejects a
request missing a required `_meta` key before dispatch (FR-002, FR-018), so `Meta` is
non-nil whenever the modern era is in force and nil in legacy mode. `ValidateSchema(ctx,
schema, value json.RawMessage) error` (core-api.md) is the low-level entry point the server
uses to enforce `InputSchema`; both it and the `JSONSchema` method form obey the R-007
budgets and disable external `$ref` by default.

---

### 7. Result Envelope (`resultType`)

**Purpose**: the typed result of a request (FR-006, FR-007; spec "Key Entities").

**Owning package**: `core`.

```go
// ResultType discriminates a result envelope (FR-006).
type ResultType string

const (
	ResultTypeComplete      ResultType = "complete"
	ResultTypeInputRequired ResultType = "input_required"
)

// ResultEnvelope is the typed result of a request (FR-006, FR-007). On the wire the
// operation-specific payload fields sit alongside resultType in one JSON object;
// Absent resultType decodes to ResultTypeComplete (FR-006).
type ResultEnvelope struct {
	ResultType    ResultType      `json:"resultType,omitempty"`
	InputRequests []InputRequest  `json:"inputRequests,omitempty"` // REQUIRED when resultType is input_required
	RequestState  *RequestState   `json:"requestState,omitempty"`  // opaque; only meaningful with input_required
	Payload       json.RawMessage `json:"-"`                       // operation-specific result fields
}
```

**Constraints**: an absent `resultType` MUST be treated as `complete` and is never an
error (FR-006; edge case "absent `resultType`"). When `resultType` is `input_required`,
`InputRequests` MUST be non-empty and `RequestState` SHOULD be present (FR-007).

---

### 8. MRTR trio — Input Request / Input Response / Request State

**Purpose**: the three-part round trip that lets a server obtain extra input before
completion (FR-007; spec "Key Entities").

**Owning package**: `core` (client driver in `client`, resume path in `server`).

```go
// InputRequest is one thing the server needs before it can complete (FR-007).
type InputRequest struct {
	ID     string          `json:"id"`               // correlates with an InputResponse
	Kind   string          `json:"kind"`             // e.g. "elicitation"
	Prompt json.RawMessage `json:"prompt,omitempty"` // what is being asked
	Schema *JSONSchema     `json:"schema,omitempty"` // shape the answer MUST match (bounded)
}

// InputResponse is the client's answer to one InputRequest (FR-007).
type InputResponse struct {
	ID    string          `json:"id"`              // MUST match an InputRequest.ID
	Value json.RawMessage `json:"value,omitempty"`
	Error *Error          `json:"error,omitempty"` // the client could not satisfy the request
}

// RequestState is opaque, server-issued state that the client round-trips verbatim so
// the server can resume a flow (FR-007). The client MUST NOT interpret or mutate it.
type RequestState struct {
	Value json.RawMessage
}
```

**Constraints**: each `InputResponse.ID` MUST match an `InputRequest.ID`; `RequestState`
is byte-preserving and opaque; a client that cannot satisfy `input_required` MUST be able
to abandon the flow without corrupting subsequent requests (FR-007; edge case "MRTR
interrupted").

---

### 9. Session

**Purpose**: a client–server interaction context (FR-051–FR-053, FR-055; spec "Key
Entities").

**Owning package**: `core` defines the value type; `client` and `server` hold live
instances.

```go
// Session is the interaction context for one connection (FR-051, FR-052, FR-053).
// Modern era: carries no protocol-level state — each request is self-contained (FR-003).
// Legacy era: carries the handshake-issued identifier echoed on subsequent requests.
type Session struct {
	Era          Era            // modern (default) or legacy (FR-051)
	Revision     string         // negotiated protocol revision
	SessionID    string         // legacy only; always empty in the modern era (FR-055)
	PeerCaps     CapabilitySet  // capabilities of the peer
	PeerInfo     Implementation // peer identity metadata
	Established  bool           // true once negotiation/handshake has completed
}

// Implementation identifies a peer (FR-028 "implementation metadata").
type Implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
```

**Constraints**: `SessionID` MUST be empty for a modern session; a legacy session id
presented on a modern request, or a modern `_meta`-only request arriving in legacy mode,
MUST be rejected deterministically (FR-051, FR-055; edge case "era boundary violation").
Modern-era behaviour MUST NOT depend on any legacy session state (FR-055, SC-013).

---

### 10. Protocol Era & Version Negotiation

**Purpose**: the revision governing an interchange and how it was selected (FR-005,
FR-051, FR-054; spec "Key Entities").

**Owning package**: `core`.

```go
// Era selects the protocol behaviour for a connection (FR-051, R-004). It is a
// connection-level, caller-selected value and is NEVER inferred from observed traffic.
type Era int

const (
	EraModern Era = iota // default and primary: 2026-07-28
	EraLegacy            // explicitly selected only: 2025-11-25
)

// Protocol revision constants (FR-005). 2025-11-25 is the ONLY supported legacy
// revision (FR-051).
const (
	Revision2026_07_28 = "2026-07-28"
	Revision2025_11_25 = "2025-11-25"
)

// VersionNegotiation records how the active revision was chosen (FR-005, FR-054).
type VersionNegotiation struct {
	Era       Era
	Selected  string   // the revision in force
	Supported []string // the local supported set
	Requested string   // what the peer asked for
	Method    string   // "server/discover" (modern) or "initialize" (legacy)
}
```

**Constraints**: negotiation selects exactly one revision per connection; for modern it is
restated on every request in `_meta` (FR-002, FR-005); for legacy it is fixed by the
handshake (FR-052, FR-053). A peer in legacy mode offering any revision other than
`2025-11-25` is rejected with a typed negotiation error listing the supported revisions
(FR-051, FR-054; edge case "unsupported legacy revision").

---

### 11. Transport

**Purpose**: a bidirectional message channel independent of any concrete implementation
(FR-019; spec "Key Entities").

**Owning package**: interface in `core` (R-003); implementations `transport.Stdio` and
`transport.HTTP` in `transport` (FR-020, FR-021).

```go
// Transport is a bidirectional JSON-RPC message channel (FR-019). It is owned by
// core so that client and server never import transport (R-003, plan Constitution G4).
type Transport interface {
	// Send writes one JSON-RPC message (request, response, or notification).
	Send(ctx context.Context, msg Message) error
	// Receive returns the next inbound JSON-RPC message (blocking; FR-004 context rule).
	Receive(ctx context.Context) (Message, error)
	// Close releases the transport's goroutines and resources (R-017).
	Close() error
}

// Message is the union the codec produces: exactly one of Request, Response, or
// Notification is populated (see entity 1).
type Message struct {
	Request      *Request
	Response     *Response
	Notification *Notification
}
```

**Framing** (R-005): stdio is newline-delimited JSON with an explicit maximum line length;
Streamable HTTP uses a single endpoint, HTTP `POST`, JSON and SSE response bodies, and no
session-identifier header in the modern era (FR-020, FR-021). Bounded buffering and
goroutine ownership are mandated by R-016 and NFR-007.

---

### 12. Bearer Token / Authorization Resource

**Purpose**: the credential and the target it is scoped to (FR-025, FR-027; spec "Key
Entities").

**Owning package**: `auth` (contract-shaped value types may be referenced from `core`).

```go
// Credential is an inbound bearer token plus its HTTP scheme. The token value MUST
// NEVER appear in a log entry or an error message (FR-027, SC-007).
type Credential struct {
	Token  string // sensitive; never logged
	Scheme string // "Bearer"
}

// AuthorizationResource is the RFC 8707 resource identifier the endpoint canonicalises
// to and matches against a token's `resource` claim (FR-025).
type AuthorizationResource struct {
	URI string
}

// TokenInfo is the successful validation outcome. It carries no credential material.
type TokenInfo struct {
	Subject  string
	Issuer   string
	Audience []string
	Expiry   time.Time
	NotBefore time.Time
	Scopes   []string
}
```

**Constraints**: the resource MUST match the endpoint's canonical resource (FR-025);
expired, not-yet-valid, unknown-issuer, and unknown-`kid` tokens are rejected (edge case
"auth edge cases"); credential material is never surfaced (FR-027, SC-007).

---

### 13. Logging Contract

**Purpose**: the injected sink for SDK diagnostics (FR-057; spec "Key Entities").

**Owning package**: `core`.

```go
// Logger is the injected diagnostics contract, expressed in terms of the standard
// library's log/slog (FR-057, R-003). A nil Logger is valid and means silent: the
// SDK produces no log output at all unless the caller supplies one. Transports and
// middleware emit diagnostics through this contract and NEVER write to stdout or
// stderr directly (NFR-011).
type Logger interface {
	Log(ctx context.Context, record slog.Record)
}
```

**Constraints**: silent by default (FR-057); SDK code MUST NOT write diagnostics to
standard output, so the stdio protocol channel is never corrupted (NFR-011; edge case
"diagnostics on the protocol channel"). A `*slog.Logger` is adapted to `Logger` by a core
helper (declaration only).

---

### 14. Token Validator

**Purpose**: the contract that turns an inbound credential plus the endpoint's expected
resource into a validation outcome (FR-025, R-008; spec "Key Entities").

**Owning package**: interface in `core`; default implementation `auth.JWKSValidator` in
`auth`.

```go
// TokenValidator validates an inbound credential against the endpoint's expected
// resource (FR-025, R-008). Implementations may be the stdlib default or operator-supplied.
type TokenValidator interface {
	Validate(ctx context.Context, credential Credential, resource AuthorizationResource) (TokenInfo, error)
}

// JWKSValidator is the standard-library-only default TokenValidator (FR-025, R-008).
type JWKSValidator struct {
	Issuer      string        // expected `iss`
	Audience    string        // expected `aud`/`azp`
	Resource    string        // RFC 8707 canonical resource
	Algorithms  []string      // explicit allowlist; "none" is never permitted (R-008)
	KeyCacheTTL time.Duration // bounded key cache TTL
	ClockSkew   time.Duration // small configurable skew for exp/nbf
	HTTPClient  *http.Client  // optional; defaults to a bounded-timeout client
}
```

**Constraints**: algorithm allowlist `RS256/384/512`, `PS256/384/512`, `ES256/384/512`,
`EdDSA` only; published keys fetched over HTTP, cached with bounded TTL, refreshed once on
unknown `kid` (FR-025, R-008); failure reasons are typed (see Errors) and never embed the
token (FR-027).

---

### 15. Hook

**Purpose**: intercept a request or response in a middleware chain (FR-012, FR-017,
FR-024; R-009).

**Owning package**: interface in `core`; chains and built-in hooks (`recovery`, `logging`,
`auth`) in `middleware`.

```go
// Hook is one ordered middleware stage: it receives the next Handler and returns the
// Handler to dispatch through, so a chain composes by nesting. Request-side logic runs
// before next and response-side logic after it; request hooks run outermost-first and
// response hooks run in reverse (FR-012, FR-017, FR-024, R-009). A hook may reject by
// returning an error without calling next, which short-circuits dispatch. Hooks MUST NOT
// implicitly mutate request _meta.
type Hook interface {
	// Intercept wraps next. Request-side logic runs before next; response-side logic
	// runs after it returns.
	Intercept(next Handler) Handler
}
```

**Constraints**: a hook may reject before dispatch (FR-024); hooks MUST NOT implicitly
mutate `_meta` (R-009); a panic in a handler is converted to an error by the recovery
hook rather than propagating (FR-017, R-009); the recovered error has no exported identity
and maps to an internal failure (decision 0011).

---

### 16. Token Source

**Purpose**: supply an outbound bearer token for HTTP-based transports (FR-011).

**Owning package**: interface in `core`; implementations in `auth`.

```go
// TokenSource supplies an outbound bearer token for HTTP transports (FR-011). It is the
// outbound counterpart of TokenValidator and keeps client free of an auth import (R-003).
type TokenSource interface {
	Token(ctx context.Context) (Credential, error)
}
```

**Constraints**: credentials are HTTP-transport only; stdio deployments obtain credentials
from the environment and MUST NOT require HTTP auth (FR-026).

---

### 17. Era

**Purpose**: the era selector enum described in entity 10 (`core.Era`; FR-051, R-004).
Listed separately because R-003 names it part of the shared interface/enum set the whole
SDK programs against. See entity 10 for the declaration.

---

## State transitions

### MRTR lifecycle (FR-006, FR-007)

`request → input_required → client supplies inputs → retry → complete`

| Step | Actor | Message | `resultType` | Notes |
|------|-------|---------|--------------|-------|
| 1 | client → server | original request (e.g. `tools/call`) | — | request carries modern `_meta` (FR-002) |
| 2 | server → client | result with `inputRequests` + `requestState` | `input_required` | server cannot complete yet (FR-007) |
| 3 | client (internal) | collect `InputResponse`s from `inputRequests` | — | client may instead abandon the flow (edge case "MRTR interrupted") |
| 4 | client → server | retry of the original request with `inputResponses` + the returned `requestState` | — | (FR-007) |
| 5 | server → client | result (payload) | `complete` | server resumes from opaque `requestState` |
| 5' | server → client | another `input_required` | `input_required` | flows may repeat steps 2–4 |
| X | terminal | absent `resultType` decoded as `complete` | `complete` | FR-006; never an error |

### Legacy connection lifecycle (FR-052, FR-053)

`initialize → initialized → session established → requests carry the session id`

| Step | Direction | Method / message | State after | Notes |
|------|-----------|------------------|-------------|-------|
| 1 | client → server | `initialize` (protocolVersion, capabilities, clientInfo) | negotiating | the ONLY supported legacy revision is `2025-11-25` (FR-051) |
| 2 | server → client | `initialize` result (negotiated protocolVersion, capabilities, serverInfo, optional `sessionId`) | session established | disjoint revisions → typed negotiation error (FR-054) |
| 3 | client → server | `initialized` notification | ready | no further request before this completes (FR-052) |
| 4 | client → server | `tools/list` carrying the session identifier | validated | server validates the identifier (FR-053) |
| 5 | client → server | subsequent requests carrying the same session id | validated | invalid/missing id is rejected deterministically |
| F | terminal | legacy mode disabled + inbound `initialize` | rejected | typed error; server MUST NOT pretend to negotiate (User Story 5, scenario 4) |

### Modern connection lifecycle (contrast; FR-004, FR-005, FR-055)

`connect → server/discover → requests carry fresh _meta → no handshake, no session id`

| Step | Direction | Method / message | Notes |
|------|-----------|------------------|-------|
| 1 | client → server | `server/discover` carrying `_meta` | advertises capabilities without prior `initialize` (FR-004) |
| 2 | server → client | discover result (capabilities) | no handshake, no session identifier (FR-055) |
| 3 | client → server | any operation, each carrying fresh `_meta` | each request self-contained (FR-003) |
| X | server → client | `UnsupportedProtocolVersionError` | client retries with a mutually supported revision or surfaces the typed error (FR-005) |

---

## Relationships

Compact reference list (an entity references the entities it points at):

- `Request` / `Notification` → `Meta` (modern), `Method`, `RequestID`
- `Meta` → `CapabilitySet`, protocol revision constant
- `CapabilitySet` → `ToolsCapability`, `ResourcesCapability`, `PromptsCapability`, `ElicitationCapability`
- `Session` → `Era`, `CapabilitySet`, `Implementation`, legacy `SessionID`
- `VersionNegotiation` → `Era`, revision constants
- `ResultEnvelope` → `ResultType`, `InputRequest`(s), `RequestState`
- `InputResponse` → `InputRequest` (by `ID`), optional `Error`
- `ToolDefinition` / `ResourceDefinition` / `PromptDefinition` → `JSONSchema` (bounded)
- `client.Client` → `Session`, `Transport`, `Hook` chain, optional `TokenSource`
- `server.Server` → registrations (`ToolDefinition`, `ResourceDefinition`, `PromptDefinition`), `Hook` chain, optional `TokenValidator`, `CapabilitySet`
- `JWKSValidator` implements `TokenValidator`; `auth` also supplies `TokenSource` implementations
- `transport.Stdio` / `transport.HTTP` implement `Transport`
- `middleware` chains implement `Hook`; every component emits through `Logger`

```text
   client.Client ──owns──> Session ──> Era + negotiated Revision (+ legacy SessionID)
        │
        │ sends Request/Notification via core.Transport (injected)
        ▼
   core.Transport  <──implements──  transport.Stdio | transport.HTTP
        ▲
        │
   server.Server ──registers──> ToolDefinition | ResourceDefinition | PromptDefinition
        │  dispatches through Hook chain (middleware)
        │  returns ResultEnvelope ──may contain──> InputRequest(s) + RequestState
        ▼
   client MRTR driver ──> InputResponse(s) ──retry──> server.Server

   core.TokenValidator  <──implements── auth.JWKSValidator
   core.TokenSource     <──implements── auth (outbound)
   core.Hook            <──implements── middleware.Chain / recovery / logging / auth
   core.Logger          <──supplied by caller (slog); silent by default
```

---

## Validation rules

Consolidated rules that MUST be enforced, each with its requirement source.

| # | Entity | Rule | Source |
|---|--------|------|--------|
| V1 | JSON-RPC Message | `jsonrpc` MUST be `"2.0"`; malformed bodies are rejected and never dispatched; `Encode` rejects an envelope whose `jsonrpc` is not `"2.0"` instead of normalising it | FR-001, FR-018; decision 0002 |
| V2 | JSON-RPC Message | `Response` carries exactly one of `result`/`error`; `Encode` rejects a `Response` that carries both or neither | FR-001; decision 0002 |
| V3 | Request Metadata | a request MUST carry `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities`; missing → `-32602` (HTTP 400 where applicable) | FR-002, FR-018 |
| V4 | Request Metadata | metadata is fresh per request; MUST NOT be inherited from a prior request | FR-002, FR-003 |
| V5 | Capability Set | an operation whose capability was not advertised is not dispatched; unknown/unadvertised method → `-32601` | FR-014, FR-018 |
| V6 | Tool Definition | `name` MUST satisfy MCP tool name rules; `name` unique per server; violation fails at registration with a typed error without shadowing/replacing | FR-013, SC-015 |
| V7 | Resource Definition | exactly one of `uri` / `uriTemplate`; identifier unique per server; violation fails at registration with a typed error | FR-013, SC-015 |
| V8 | Prompt Definition | `name` MUST satisfy MCP prompt name rules; `name` unique per server; violation fails at registration with a typed error | FR-013, SC-015 |
| V9 | Result Envelope | absent `resultType` ⇒ `complete` (never an error); `input_required` ⇒ non-empty `inputRequests` | FR-006, FR-007 |
| V10 | MRTR trio | each `inputResponse.id` matches an `inputRequest.id`; `requestState` is opaque and byte-preserving | FR-007 |
| V11 | Session | modern `sessionId` MUST be empty; a legacy id on a modern request (or modern `_meta`-only request in legacy mode) is rejected | FR-051, FR-055 |
| V12 | Protocol Era | era is caller-selected and never inferred; only `2025-11-25` is accepted from the legacy era | FR-051 |
| V13 | Protocol Era | the requested revision MUST be supported, else negotiate or return `UnsupportedProtocolVersionError` with `supported` and `requested` | FR-005 |
| V14 | Protocol Era | disjoint supported sets MUST surface a typed negotiation error listing both sets; never guess or downgrade | FR-054 |
| V15 | JSON Schema | validation is bounded (depth, subschema count, pattern evaluations, per-validation deadline); external `$ref` disabled by default | FR-008, NFR-007, R-007 |
| V16 | Bearer Token / Resource | signature, issuer, audience, expiry, and RFC 8707 `resource` MUST be validated; credential never logged/returned | FR-025, FR-027, SC-007 |
| V17 | Token Validator | algorithm MUST be on the allowlist (`RS256/384/512`, `PS256/384/512`, `ES256/384/512`, `EdDSA`); `none` rejected; unknown `kid` triggers one refresh | FR-025, R-008 |
| V18 | Hook | a hook may reject before dispatch; a handler panic becomes an error (no exported identity; decision 0011); hooks MUST NOT implicitly mutate `_meta` | FR-017, FR-024, R-009 |
| V19 | Logging Contract | silent by default; no diagnostics to stdout/stderr — stdio protocol channel stays clean | FR-057, NFR-011 |
| V20 | Transport | framing is bounded (max message sizes); goroutines are owned and released on close/cancellation | FR-020, FR-021, R-016, R-017 |

---

## Errors

Typed and sentinel errors from R-018, FR-005, FR-018, and FR-054. All are usable with
`errors.Is`/`errors.As` and are wrapped with `%w` (NFR-005); auth errors never embed
credential material (FR-027).

```go
// Sentinel errors, usable with errors.Is. This set is exactly the exported set in
// contracts/core-api.md; nothing may be added here without changing that contract
// (NFR-005, Principle VII — one sentinel per condition a caller acts on, not one per code).
var (
	ErrTransport      = errors.New("core: transport failure")
	ErrValidation     = errors.New("core: schema validation failure")
	ErrAuth           = errors.New("core: authorization failure")
	ErrRegistration   = errors.New("core: registration failure")
	ErrMethodNotFound = errors.New("core: method not found")
)

// Wire error codes (FR-018). These are conditions on the wire, not sentinels: the SDK
// exports the code a condition maps to, and callers branch on the sentinel or typed error.
const (
	CodeParseError         = -32700 // the frame is not valid JSON
	CodeInvalidRequest     = -32600 // valid JSON, but not a JSON-RPC 2.0 request shape
	CodeMethodNotFound     = -32601 // ErrMethodNotFound
	CodeInvalidParams      = -32602 // ErrValidation, or a missing/incomplete required _meta key
	CodeInternalError      = -32603 // any other handler error
	CodeUnsupportedVersion = -32022 // UnsupportedProtocolVersionError (MCP 2026-07-28; T007)
	CodeNegotiationFailure = -32022 // NegotiationError (same version-mismatch code; T007)
)

// UnsupportedProtocolVersionError is returned when a requested protocol version is not
// supported (FR-005).
type UnsupportedProtocolVersionError struct {
	Supported []string // the local supported revision set
	Requested string   // what the peer asked for
}

// NegotiationError reports a failed era/revision negotiation, including disjoint supported
// sets (FR-054). An era boundary violation — a legacy session id on a modern request, or a
// _meta-only request in legacy mode — is reported as this same type, with Era naming the
// offending era (FR-051, FR-055). There is deliberately no separate era-mismatch type: the
// two conditions differ in who is at fault, not in what the caller does about it.
type NegotiationError struct {
	Era    Era
	Local  []string
	Remote []string
}

// AuthError reports an authorization failure without embedding the token (FR-025, FR-027).
type AuthError struct {
	Reason string // e.g. "expired", "wrong_audience", "resource_mismatch", "unknown_kid"
}

// RegistrationError reports a name-rule or uniqueness violation at registration time (FR-013).
type RegistrationError struct {
	Kind   string // "tool" | "resource" | "prompt"
	Name   string // the caller-supplied name, unchanged: never normalized or case-folded
	Reason string // "invalid name" | "duplicate name"
}
```

**Transport and validation detail.** A transport failure (a closed stdio pipe, an interrupted
SSE stream, a dropped NATS reply) wraps `ErrTransport`; a bounded schema failure wraps
`ErrValidation`. Neither gets an exported payload type in this release: the failing operation
and the failing schema path/keyword ride on the wrapped cause, which `errors.Unwrap` and
`errors.As` reach. Adding typed payloads later is additive and non-breaking; inventing them
now would freeze a shape before the handlers that fill it exist (Principle VII).

| Error | Kind | Payload fields | Source |
|-------|------|----------------|--------|
| `UnsupportedProtocolVersionError` | typed → `CodeUnsupportedVersion` | `Requested string`, `Supported []string` | FR-005 |
| `NegotiationError` | typed → `CodeNegotiationFailure` | `Era`, `Local []string`, `Remote []string` | FR-054, FR-051, FR-055 |
| `AuthError` | typed → HTTP 401/403 before dispatch | `Reason` (never the token) | FR-025, FR-027 |
| `RegistrationError` | typed → returned from `Register*`, never a wire error | `Kind`, `Name`, `Reason` | FR-013 |
| `ErrMethodNotFound` | sentinel → `CodeMethodNotFound` | JSON-RPC error object | FR-018 |
| `ErrValidation` | sentinel → `CodeInvalidParams` | JSON-RPC error object + wrapped path/keyword | FR-002, FR-008, FR-018 |
| `ErrTransport` | sentinel → no wire code (the connection is gone) | wrapped cause only | R-018 |
| `ErrAuth` | sentinel → HTTP 401/403 before dispatch | wrapped `AuthError` | FR-025 |
| — (no sentinel; codes only) | wire code | `CodeParseError`, `CodeInvalidRequest`, `CodeInternalError` | FR-001, FR-018 |

Missing or incomplete required `_meta` shares `CodeInvalidParams` with a schema failure by
design: both mean "your params are wrong", and a caller separates them with
`errors.Is(err, ErrValidation)`. The three codes with no sentinel are wire-level outcomes a
handler never produces, so there is nothing for a caller to match on (FR-018).

---

## Era differences: `_meta` and session state

The two eras differ on exactly two protocol-level points the type system must keep
separate (FR-051, FR-055, R-004).

| Aspect | Modern era (`2026-07-28`, default) | Legacy era (`2025-11-25`, opt-in) |
|--------|-----------------------------------|-----------------------------------|
| Protocol context | per-request `_meta` on every request (FR-002) | no per-request `_meta` requirement; context comes from the handshake |
| Discovery | `server/discover`; no `initialize` (FR-004) | `initialize` / `initialized` handshake negotiates the revision (FR-052) |
| Session state | no session identifier; each request self-contained (FR-003, FR-055) | handshake-issued session identifier echoed and validated on subsequent requests (FR-053) |
| `resultType` | `complete` / `input_required`; absent ⇒ `complete` (FR-006) | legacy results may omit `resultType`; decoded as `complete` (FR-006) |
| Selection | default; no inference (FR-051) | explicitly selected; never inferred from traffic (FR-051) |
| Isolation | legacy state MUST NOT affect modern behaviour (FR-055, SC-013) | reuses the same codec/dispatch machinery, minus the `_meta` requirement (R-004) |

---

## Resolved design decisions

The three items this document raised were addressed rather than left open:

- **FR-013 identifier for resources → the URI.** `name` is a display label, is not required
  to be unique, and is not validated as an identifier. Tools and prompts are unique by
  `name`, which is also where FR-013's MCP name rules apply. Rationale: MCP addresses
  resources by URI, and two resources may legitimately share a display name. Settled in
  [research.md](./research.md) R-019 and recorded in
  [contracts/transport.md](./contracts/transport.md).
- **Nested-module count (FR-041 lists three; plan.md has five)** — justified in
  [plan.md](./plan.md) Complexity Tracking and forced by SC-002/SC-003, which Phase 0
  verified empirically. FR-041 enumerates the three *adapters*; `config` and `cmd` are an
  additional, separate consequence of the zero-require root rule (R-001), not a
  reinterpretation of FR-041.
- **gRPC interoperability reach** — a known consequence of the gRPC clarification answer
  (opaque envelopes, no project-owned schema), stated honestly in R-012 and in
  [contracts/transport.md](./contracts/transport.md). Peers must adopt the documented
  method-and-bytes contract. This is a documented limitation, not an unresolved question;
  it would only change if the gRPC clarification answer is revisited.
