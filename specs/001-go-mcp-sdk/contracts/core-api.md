# Contract: Core API (root module)

**Feature**: `001-go-mcp-sdk` | **Module**: `github.com/qi-lore/qi-mcp-sdk`

This document is the public Go contract of the root module packages: `core`,
`client`, `server`, `transport`, `middleware`, and `auth`. Signatures carry doc
comments stating their intent; there are no function bodies. Wire shapes are in
[wire-protocol.md](./wire-protocol.md) and transport behaviour in
[transport.md](./transport.md).

## Dependency direction (binding)

- `core` MUST NOT import `client`, `server`, `transport`, `middleware`, or `auth`.
- `client` and `server` MUST import `core` **only**. All other collaborators —
  transports, middleware, token validators, loggers — are `core` interfaces injected
  by the caller (R-003, Constitution IV).
- `transport`, `middleware`, and `auth` MAY import `core` and provide implementations
  of its interfaces. They MUST NOT import `client` or `server`.
- The root module MUST NOT require any third-party module (R-001, FR-040).

## Conventions

- Every blocking public function and method takes `context.Context` as its first
  parameter (NFR-004).
- Every exported type documents its concurrency safety, ownership, and lifecycle
  (NFR-003, R-017, Constitution VIII). Unless a doc comment says otherwise, a type is
  **not** safe for concurrent use and the caller owns its lifetime.
- Errors are wrapped with `fmt.Errorf("...: %w", err)`; `core` sentinel and typed
  errors are inspectable with `errors.Is`/`errors.As` (NFR-005, R-018). Library code
  never panics for a recoverable condition.
- Every site that installs a logger defaults to silence: with no logger, the SDK
  emits no diagnostics at all (FR-057).

## Stability

Public APIs follow semantic versioning. A breaking change to `core`, `client`, or
`server` requires a major-version increment and a migration note; pre-1.0 breaks are
permitted but MUST be recorded in `plan.md` and the changelog (Constitution, "API
Compatibility").

---

## Package `core`

*Protocol types, JSON-RPC framing codec, version constants, capability types, result
envelopes, MRTR types, error taxonomy, bounded JSON Schema validation, and the shared
interface set every other package programs against.*

### Protocol era and version constants (FR-005, FR-051)

```go
// Era selects the protocol era for a session. Selection is explicit and is never
// inferred from observed traffic. The zero value is the modern era.
type Era int

const (
	// EraModern selects MCP 2026-07-28: per-request _meta, server/discover, and no
	// initialize handshake or session identifier.
	EraModern Era = iota
	// EraLegacy selects MCP 2025-11-25: the initialize/initialized handshake and a
	// server-issued session identifier.
	EraLegacy
)

// String returns "modern" or "legacy".
func (e Era) String() string

// Protocol revisions supported by this release.
const (
	// ProtocolVersionModern is the primary and default revision.
	ProtocolVersionModern = "2026-07-28"
	// ProtocolVersionLegacy is the single supported legacy revision.
	ProtocolVersionLegacy = "2025-11-25"
)

// SupportedVersions returns the revisions this SDK accepts for an era. For EraModern
// it returns {ProtocolVersionModern}; for EraLegacy it returns {ProtocolVersionLegacy}.
func SupportedVersions(era Era) []string
```

### JSON-RPC envelope types (FR-001)

```go
// ID is a JSON-RPC request identifier: a JSON string or number.
type ID = json.RawMessage

// Request is a decoded JSON-RPC 2.0 request.
type Request struct {
	JSONRPC string          // always "2.0"
	ID      ID              // nil for a notification
	Method  string
	Params  json.RawMessage
}

// Response is a decoded JSON-RPC 2.0 response. Exactly one of Result and Error is set.
type Response struct {
	JSONRPC string
	ID      ID
	Result  json.RawMessage
	Error   *Error
}

// Error is a JSON-RPC 2.0 error object.
type Error struct {
	Code    int
	Message string
	Data    json.RawMessage
}

// JSON-RPC 2.0 error codes used by the SDK (wire-protocol.md Section 6).
const (
	CodeParseError         = -32700
	CodeInvalidRequest     = -32600
	CodeMethodNotFound     = -32601
	CodeInvalidParams      = -32602
	CodeInternalError      = -32603
	CodeUnsupportedVersion = -32022
	CodeNegotiationFailure = -32022
)

// Encode marshals a request, response, or notification to a single JSON frame. It is
// validating rather than lenient: an envelope whose jsonrpc member is not exactly "2.0",
// or a Response that does not carry exactly one of result/error, is reported as an error
// and no frame bytes are returned. Nothing is normalised — the caller-supplied version is
// never rewritten (V1, V2; docs/decisions/0002-codec-validation.md).
func Encode(v any) ([]byte, error)

// Decode parses one JSON frame into a Request or Response. reserved reports whether
// the frame is one the caller does not handle.
func Decode(frame []byte) (msg any, err error)
```

### Required per-request metadata (FR-002, FR-003)

```go
// MetaKeyProtocolVersion is the _meta key carrying the selected revision.
const MetaKeyProtocolVersion = "io.modelcontextprotocol/protocolVersion"

// MetaKeyClientCapabilities is the _meta key carrying the client's capabilities.
const MetaKeyClientCapabilities = "io.modelcontextprotocol/clientCapabilities"

// RequestMeta is the per-request context that replaces connection state. It is
// supplied fresh on every request and is never inherited from a previous request.
type RequestMeta struct {
	ProtocolVersion    string             `json:"io.modelcontextprotocol/protocolVersion"`
	ClientCapabilities *ClientCapabilities `json:"io.modelcontextprotocol/clientCapabilities"`
}
```

### Capability and implementation types (FR-002, FR-014)

```go
// Implementation identifies a client or server.
type Implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Title   string `json:"title,omitempty"`
}

// ElicitationCapability advertises client support for elicitation.
type ElicitationCapability struct{}

// ClientCapabilities is the client's declared feature set (FR-002).
type ClientCapabilities struct {
	Elicitation *ElicitationCapability `json:"elicitation,omitempty"`
}

// ToolsCapability, ResourcesCapability, and PromptsCapability describe server
// sub-capabilities. An absent capability member means the feature is not offered.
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

// ServerCapabilities is the server's advertised feature set (FR-014).
type ServerCapabilities struct {
	Tools     *ToolsCapability     `json:"tools,omitempty"`
	Resources *ResourcesCapability `json:"resources,omitempty"`
	Prompts   *PromptsCapability   `json:"prompts,omitempty"`
}
```

### Result envelope and MRTR types (FR-006, FR-007)

```go
// ResultType discriminates a result envelope. An absent value means "complete".
type ResultType string

const (
	ResultComplete      ResultType = "complete"
	ResultInputRequired ResultType = "input_required"
)

// InputRequest is one item the server needs from the client during MRTR.
type InputRequest struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// InputResponse is the client's answer to one InputRequest, matched by ID.
type InputResponse struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
}
```

### Shared interfaces (R-003)

```go
// Transport is a bidirectional, framed channel carrying JSON-RPC envelopes. Only
// core may define this interface; client and server program against it and
// transport provides implementations. A Transport is safe for concurrent use:
// Send calls are serialized so frames cannot interleave, and Receive may be called
// from at most one goroutine at a time. The transport owns its internal goroutines
// and releases them on Close or on context cancellation.
type Transport interface {
	// Send writes one complete JSON-RPC frame, blocking until it is accepted or ctx
	// is done.
	Send(ctx context.Context, frame []byte) error
	// Receive blocks until the next complete frame is available or ctx is done. It
	// returns a typed transport error after the channel is closed.
	Receive(ctx context.Context) (frame []byte, err error)
	// Close releases resources and unblocks pending Send/Receive. It is idempotent.
	Close() error
}

// Handler processes one decoded request and produces a response or a typed error.
// A non-nil error is converted to a JSON-RPC error response by the caller.
type Handler interface {
	Handle(ctx context.Context, req *Request) (*Response, error)
}

// Hook is one ordered middleware stage. Hooks receive the next Handler and return a
// Handler, so a chain composes by nesting. A Hook may reject by returning a typed
// error without calling next, which short-circuits dispatch (FR-024, R-009). Hooks
// MUST NOT implicitly mutate request _meta. A nil-safe, stateless Hook is safe for
// concurrent use.
type Hook interface {
	// Intercept wraps next. Request-side logic runs before next; response-side logic
	// runs after it returns.
	Intercept(next Handler) Handler
}

// TokenSource supplies a bearer token for outbound HTTP requests (FR-011). It is
// safe for concurrent use. resource is the RFC 8707 resource the token is scoped to.
type TokenSource interface {
	Token(ctx context.Context, resource string) (string, error)
}

// TokenValidator validates an inbound bearer token for an endpoint (FR-025). It is
// safe for concurrent use. The returned error is a typed auth error; implementations
// MUST NOT include the token value in it (FR-027).
type TokenValidator interface {
	Validate(ctx context.Context, token string, resource string) error
}

// Logger is the injected diagnostics contract, expressed in terms of log/slog
// (FR-057). The SDK is silent unless a Logger is supplied, and never writes
// diagnostics directly to standard output or standard error. Implementations MUST
// be safe for concurrent use and MUST NOT receive credential material.
type Logger interface {
	// Enabled reports whether a record at level would be emitted.
	Enabled(ctx context.Context, level slog.Level) bool
	// Log emits record.
	Log(ctx context.Context, record slog.Record)
}

// SlogLogger adapts a *slog.Logger to the Logger contract.
func SlogLogger(l *slog.Logger) Logger
```

### JSON Schema validation (FR-008, R-007)

```go
// ValidateSchema validates value against schema using the documented bounded subset
// (R-007). Validation has bounded nesting depth, bounded subschema count, and a
// cooperative per-validation deadline; external $ref resolution is disabled by
// default. It returns a validation error (errors.Is(err, ErrValidation)) on failure.
func ValidateSchema(ctx context.Context, schema, value json.RawMessage) error
```

### Error taxonomy (FR-005, FR-054, FR-018, R-018)

```go
// Sentinel errors, usable with errors.Is.
var (
	ErrTransport      = errors.New("core: transport failure")
	ErrValidation     = errors.New("core: schema validation failure")
	ErrAuth           = errors.New("core: authorization failure")
	ErrRegistration   = errors.New("core: registration failure")
	ErrMethodNotFound = errors.New("core: method not found")
)

// UnsupportedProtocolVersionError reports that a peer requested a revision the local
// side does not support (FR-005).
type UnsupportedProtocolVersionError struct {
	Requested string   // the revision the peer asked for
	Supported []string // revisions this side supports
}

func (e *UnsupportedProtocolVersionError) Error() string

// NegotiationError reports that era or version negotiation could not select a
// mutually supported revision (FR-054).
type NegotiationError struct {
	Era    Era
	Local  []string
	Remote []string
}

func (e *NegotiationError) Error() string

// RegistrationError reports a name-rule violation or a duplicate registration. The
// previously registered feature is left unchanged (FR-013).
type RegistrationError struct {
	Kind   string // "tool", "resource", or "prompt"
	Name   string
	Reason string // for example "invalid name" or "duplicate name"
}

func (e *RegistrationError) Error() string

// AuthError reports an authorization failure without embedding the token (FR-027).
type AuthError struct {
	Reason string // for example "expired", "wrong audience", "unknown key"
}

func (e *AuthError) Error() string
```

---

## Package `client`

*The MCP client session and its typed request API, including notification handling and
the MRTR driver.*

```go
// Session is a client-side MCP session over one Transport. It is safe for concurrent
// use: multiple goroutines may issue requests and register notification handlers.
// Close releases the session and its transport.
type Session struct{ /* unexported */ }

// New creates a client session over t. It does not perform any handshake in modern
// mode; in legacy mode the session performs initialize on first use.
func New(t core.Transport, opts ...Option) (*Session, error)

// Option configures a Session.
type Option func(*config)

// WithEra selects the protocol era. The default is core.EraModern.
func WithEra(e core.Era) Option

// WithClientCapabilities sets the client capabilities sent in every request's _meta.
func WithClientCapabilities(c core.ClientCapabilities) Option

// WithHooks installs middleware hooks, applied request-outermost-first (FR-012).
func WithHooks(h ...core.Hook) Option

// WithLogger installs the diagnostics sink. Without it the session is silent.
func WithLogger(l core.Logger) Option

// WithTokenSource supplies bearer tokens for HTTP transports (FR-011).
func WithTokenSource(ts core.TokenSource) Option

// WithResource sets the RFC 8707 resource used for token and validation matching.
func WithResource(resource string) Option

// Discover calls server/discover and returns the server's descriptor (FR-004).
func (s *Session) Discover(ctx context.Context) (*DiscoverResult, error)

// ToolsList calls tools/list.
func (s *Session) ToolsList(ctx context.Context, params *ToolsListParams) (*ToolsListResult, error)

// ToolsCall calls tools/call.
func (s *Session) ToolsCall(ctx context.Context, params *ToolsCallParams) (*ToolsCallResult, error)

// ResourcesList calls resources/list.
func (s *Session) ResourcesList(ctx context.Context, params *ResourcesListParams) (*ResourcesListResult, error)

// ResourcesRead calls resources/read.
func (s *Session) ResourcesRead(ctx context.Context, params *ResourcesReadParams) (*ResourcesReadResult, error)

// PromptsList calls prompts/list.
func (s *Session) PromptsList(ctx context.Context, params *PromptsListParams) (*PromptsListResult, error)

// PromptsGet calls prompts/get.
func (s *Session) PromptsGet(ctx context.Context, params *PromptsGetParams) (*PromptsGetResult, error)

// NotificationHandler handles one inbound server notification.
type NotificationHandler func(ctx context.Context, n *core.Request) error

// OnNotification registers h for notifications with the given method and returns a
// function that unregisters it. It is safe to call concurrently.
func (s *Session) OnNotification(method string, h NotificationHandler) (cancel func())

// InputResolver collects the client's answers to an MRTR input_required result.
// Returning an error abandons the flow without corrupting subsequent requests.
type InputResolver interface {
	Resolve(ctx context.Context, inputs []core.InputRequest) ([]core.InputResponse, error)
}

// Call drives one logical request to completion, transparently performing the MRTR
// loop: while the server returns resultType "input_required", it calls resolve and
// retries with the collected inputResponses and the echoed requestState (FR-007).
func (s *Session) Call(ctx context.Context, req *core.Request, resolve InputResolver) (*core.Response, error)

// Close closes the session and its transport. It is idempotent.
func (s *Session) Close() error
```

The typed params/results mirror the wire shapes; each embeds the operation payload
plus a `ResultType core.ResultType`. `DiscoverResult` carries `SupportedVersions
[]string`, `Capabilities core.ServerCapabilities`, `ServerInfo core.Implementation`,
and `Instructions`, together with the cache members `ttlMs` and `cacheScope` that
every cacheable result requires. On the wire the revision names the versions member
`supportedVersions`, nests server identity at
`result._meta["io.modelcontextprotocol/serverInfo"]`, and requires `ttlMs`/`cacheScope`;
there is no top-level `protocolVersion` result member (wire-protocol.md Section 3;
T008). A result with an absent `resultType` is reported as `core.ResultComplete`
(FR-006).

---

## Package `server`

*MCP server registration with name rules and uniqueness, capability advertisement,
request routing and dispatch, and middleware-chain execution.*

```go
// Server is an MCP server. Registration is not safe for concurrent mutation once
// serving starts; Serve may run while handlers execute concurrently. The server
// owns no goroutines beyond those a transport provides.
type Server struct{ /* unexported */ }

// New constructs a server.
func New(opts ...Option) *Server

// Option configures a Server.
type Option func(*config)

// WithEra selects the protocol era. The default is core.EraModern. Legacy mode adds
// the initialize handshake and session-identifier validation (FR-051–FR-055).
func WithEra(e core.Era) Option

// WithHooks installs middleware hooks, applied request-outermost-first (FR-017).
func WithHooks(h ...core.Hook) Option

// WithLogger installs the diagnostics sink. Without it the server is silent.
func WithLogger(l core.Logger) Option

// WithImplementation sets the serverInfo advertised by server/discover.
func WithImplementation(i core.Implementation) Option

// Server implements core.Handler so a transport can dispatch to it.
func (s *Server) Handle(ctx context.Context, req *core.Request) (*core.Response, error)

// ToolHandler, ResourceHandler, and PromptHandler are typed registration handlers.
type ToolHandler func(ctx context.Context, call *ToolCall) (*ToolResult, error)
type ResourceHandler func(ctx context.Context, read *ResourceRead) (*ResourceResult, error)
type PromptHandler func(ctx context.Context, get *PromptGet) (*PromptResult, error)

// RegisterTool registers a tool. It returns a *core.RegistrationError if the name
// violates the MCP tool name rules or is already registered; the previously
// registered tool is left unchanged (FR-013). It is not safe to call after Serve.
func (s *Server) RegisterTool(def ToolDefinition, h ToolHandler) error

// RegisterResource registers a resource or resource template under the MCP name
// rules, returning a *core.RegistrationError on a violation or duplicate (FR-013).
func (s *Server) RegisterResource(def ResourceDefinition, h ResourceHandler) error

// RegisterPrompt registers a prompt under the MCP name rules, returning a
// *core.RegistrationError on a violation or duplicate (FR-013).
func (s *Server) RegisterPrompt(def PromptDefinition, h PromptHandler) error

// Capabilities returns the capabilities advertised in server/discover results,
// derived from the current registrations (FR-014).
func (s *Server) Capabilities() core.ServerCapabilities

// Serve dispatches messages from t until ctx is cancelled or t is closed. It
// dispatches tools/call, tools/list, resources/list, resources/read, prompts/list,
// and prompts/get (FR-015) and rejects malformed requests with the correct JSON-RPC
// code and HTTP status (FR-018).
func (s *Server) Serve(ctx context.Context, t core.Transport) error
```

### Name rules and uniqueness (FR-013, SC-015)

Registration validates each caller-supplied name against the MCP specification's
rules for its feature and against the server's existing registrations:

- A name that violates the rule for its feature fails with a
  `*core.RegistrationError` whose `Reason` is `"invalid name"`.
- A name already registered for that feature fails with a `*core.RegistrationError`
  whose `Reason` is `"duplicate name"`.
- In both cases the existing registration is unchanged; the SDK does not rewrite,
  normalize, or case-fold caller-supplied names.

---

## Package `transport`

*Concrete implementations of `core.Transport`: stdio and Streamable HTTP. See
[transport.md](./transport.md) for the behavioural contract; the exported surface is:*

```go
// Stdio returns a Transport that reads newline-delimited JSON-RPC frames from r and
// writes them to w (FR-020). It owns no goroutines until Receive is called; Close
// releases them and unblocks pending calls. Close closes r when it implements
// io.Closer — how a read parked in a blocking read is released — but never w, which
// the caller owns (decision 0004). Reaching EOF is a terminal read condition, not a
// close: Send remains usable after the reader ends.
func Stdio(r io.Reader, w io.Writer, opts ...StdioOption) core.Transport

type StdioOption func(*stdioConfig)

// WithMaxLineBytes sets the maximum accepted line length. The default is 4 MiB; a line
// whose length equals the maximum is accepted, and a non-positive value leaves the
// default in place (decision 0004).
func WithMaxLineBytes(n int) StdioOption

// HTTPHandler returns an http.Handler serving the Streamable HTTP binding for h,
// typically a *server.Server (FR-021). The returned handler is safe for concurrent
// use.
func HTTPHandler(h core.Handler, opts ...HTTPOption) http.Handler

type HTTPOption func(*httpConfig)

// WithMaxBodyBytes sets the maximum accepted request-body size.
func WithMaxBodyBytes(n int64) HTTPOption

// StreamableHTTPDial returns a client-side Transport over Streamable HTTP against a
// single endpoint (FR-010, FR-021). Each Send is one HTTP POST carrying the frame as the
// request body; the response body's frames are read through Receive — one frame for a
// JSON body, one frame per event for an SSE body, streamed as it arrives (decision 0009).
// Send's context bounds the request only until the response header arrives; the body is
// streamed under the transport's own lifetime, which Close cancels. A body that fails to
// read, or exceeds the 4 MiB bound, is a terminal transport failure: every later Send and
// Receive returns a typed error rather than Receive blocking forever (decision 0010). It
// returns an error, matchable with errors.Is(err, core.ErrTransport), when endpoint is not
// a usable URL: the failure is reported here, not deferred to the first Send.
func StreamableHTTPDial(endpoint string, opts ...HTTPDialOption) (core.Transport, error)

type HTTPDialOption func(*dialConfig)

// WithHTTPClient sets the underlying *http.Client (for example one carrying a
// core.TokenSource transport).
func WithHTTPClient(c *http.Client) HTTPDialOption
```

---

## Package `middleware`

*Chain construction and ready-made cross-cutting hooks (recovery, logging bridge, auth
bridge) that reject before dispatch.*

```go
// Chain composes hooks into one core.Hook. Request hooks run outermost-first and
// response hooks run in reverse order. An empty chain is a pass-through (FR-024,
// R-009).
func Chain(hooks ...core.Hook) core.Hook

// Recovery returns a hook that converts a panic in a downstream handler into an error
// instead of propagating it (FR-017). The error has no exported identity: it is reported
// as an internal failure (-32603 / HTTP 500) by the default branch every layer applies to
// an unclassified error. Recovery takes no logger, so it writes nowhere itself; the error
// carries the panic value for a logger-owning caller to emit, and the panic never reaches
// the wire (decision 0011).
func Recovery() core.Hook

// Logging returns a hook that emits request/response diagnostics through l. It never
// writes to standard output or standard error (FR-057).
func Logging(l core.Logger) core.Hook

// Auth returns a hook that validates inbound bearer tokens through v before dispatch
// and rejects with a typed auth error on failure (FR-025). The token value never
// appears in the error or any log entry (FR-027).
func Auth(v core.TokenValidator, resource string) core.Hook
```

---

## Package `auth`

*The default resource-server bearer-token validator, plus the primitives for RFC 8707
`resource` matching. Implementations of `core.TokenValidator`.*

```go
// DefaultValidator returns the standard-library JWKS/JWT validator: it verifies the
// signature against the issuer's published keys (fetched over HTTP and cached),
// checks issuer, audience, and expiry, then matches the RFC 8707 resource against the
// endpoint (FR-025, R-008). It is safe for concurrent use.
func DefaultValidator(opts ...Option) (core.TokenValidator, error)

// Option configures the default validator.
type Option func(*config)

// WithIssuer sets the required iss value.
func WithIssuer(issuer string) Option

// WithAudience sets the required aud value.
func WithAudience(audience string) Option

// WithResource sets the endpoint's canonical resource for RFC 8707 matching.
func WithResource(resource string) Option

// WithClockSkew sets the tolerance applied to exp and nbf. The default is one minute.
func WithClockSkew(d time.Duration) Option

// WithHTTPClient sets the client used to fetch published keys.
func WithHTTPClient(c *http.Client) Option

// WithKeyCacheTTL bounds how long fetched keys are cached before a refresh.
func WithKeyCacheTTL(d time.Duration) Option

// WithAlgorithms overrides the default algorithm allowlist
// (RS256/384/512, PS256/384/512, ES256/384/512, EdDSA). Any algorithm outside the
// configured set, including "none", is rejected.
func WithAlgorithms(alg ...string) Option
```

---

## Resolved design decisions

- **`Transport` frame type**: `[]byte` JSON-RPC frames are normative, not tentative. They
  are what let the gRPC and NATS adapters forward envelopes verbatim (R-012, R-013) and
  what keeps the transport interface free of any message-typing decision. A typed-message
  interface would force every adapter to re-encode.
- **`core.Decode` return type**: returns `any` holding `*Request` or `*Response`, chosen
  because the JSON-RPC envelope is genuinely a union and the legacy and modern paths share
  the same decoder (R-004). Callers use a type switch; a discriminated result type would add
  a wrapper without removing that switch.
- **Codec validation is symmetric**: `Encode` refuses to emit an envelope that violates V1 or
  V2 instead of normalising it, and returns no frame bytes alongside its error. Normalising
  would silently rewrite the caller's explicit `jsonrpc`, and a marshal-only `Encode` would
  let the SDK put `"jsonrpc":""` on the wire — a V1 violation every conformant peer rejects.
  Settled in `docs/decisions/0002-codec-validation.md`.
- **The recovered-panic error has no identity**: `Recovery` returns a plain error, not a
  typed error or a sentinel, and it maps to `-32603` / `500` through the default
  unclassified-error branch, with a generic message and the panic emitted only through the
  injected logger. The enumerated error taxonomy already reserves `-32603` as "— (no
  sentinel; codes only)", so a public type would contradict it and freeze a shape with no
  consumer (Principle VII). Settled in
  `docs/decisions/0011-recovery-error-identity.md`.
