# Contract: Transport

**Feature**: `001-go-mcp-sdk` | **Interfaces**: `core` (only) | **Implementations**: `transport`, adapters

A transport is a bidirectional message channel between an MCP client and server. Every
transport implements the `core.Transport` interface; `client` and `server` program
against that interface and never against a concrete transport. Wire shapes are in
[wire-protocol.md](./wire-protocol.md); the Go surface is in [core-api.md](./core-api.md).

---

## 1. The `core.Transport` interface (FR-019)

`core` is the only package permitted to define this interface (R-003). It carries
whole, framed JSON-RPC envelopes as opaque bytes so that byte-preserving adapters need
no project-owned schema.

```go
// Transport is a bidirectional, framed channel carrying JSON-RPC envelopes. Only core
// may define this interface; client and server program against it and transport
// provides implementations. A Transport is safe for concurrent use: Send calls are
// serialized so frames cannot interleave, and Receive may be called from at most one
// goroutine at a time. Each transport owns its goroutines and releases them on Close
// or on context cancellation (R-017).
type Transport interface {
	// Send writes one complete JSON-RPC frame, blocking until it is accepted or ctx
	// is done. Concurrent calls MUST NOT interleave bytes within a frame.
	Send(ctx context.Context, frame []byte) error
	// Receive blocks until the next complete frame is available or ctx is done. After
	// the channel closes it returns a typed transport error (errors.Is(err,
	// core.ErrTransport)) rather than blocking forever.
	Receive(ctx context.Context) (frame []byte, err error)
	// Close releases resources and unblocks pending Send/Receive. It is idempotent
	// and safe to call concurrently with Send/Receive.
	Close() error
}
```

Rules binding on every implementation:

- `Send` and `Receive` MUST honour context cancellation promptly.
- After `Close`, further `Send`/`Receive` calls MUST return a typed transport error,
  and `Close` MUST NOT block.
- A transport that can no longer produce frames — after `Close`, or after an internal
  failure — MUST surface it as a typed transport error from `Receive` rather than block
  forever. Whether a failure is request-scoped or transport-wide is the implementation's
  choice; the HTTP dialer's is recorded in decision 0010.
- A transport MUST NOT write diagnostics to standard output (FR-057, NFR-011).

---

## 2. `transport` constructors

```go
// Stdio returns a Transport reading newline-delimited JSON-RPC frames from r and
// writing them to w (FR-020).
func Stdio(r io.Reader, w io.Writer, opts ...StdioOption) core.Transport

type StdioOption func(*stdioConfig)

// WithMaxLineBytes sets the maximum accepted line length. The default is 4 MiB.
func WithMaxLineBytes(n int) StdioOption

// HTTPHandler returns an http.Handler serving the Streamable HTTP binding for h,
// typically a *server.Server, without importing the server package (FR-021).
func HTTPHandler(h core.Handler, opts ...HTTPOption) http.Handler

type HTTPOption func(*httpConfig)

// WithMaxBodyBytes sets the maximum accepted request-body size. The default is 4 MiB.
func WithMaxBodyBytes(n int64) HTTPOption

// StreamableHTTPDial returns a client-side Transport over Streamable HTTP against one
// endpoint (FR-010, FR-021).
func StreamableHTTPDial(endpoint string, opts ...HTTPDialOption) (core.Transport, error)

type HTTPDialOption func(*dialConfig)

// WithHTTPClient sets the underlying *http.Client, for example one whose transport
// attaches a bearer token from a core.TokenSource.
func WithHTTPClient(c *http.Client) HTTPDialOption
```

---

## 3. stdio framing (FR-020, R-005)

- **Framing**: one JSON-RPC message per line, terminated by `\n` (a single newline is
  both separator and terminator). A message MUST NOT contain an unescaped newline;
  JSON strings escape newlines as `\n`.
- **Reads**: a `bufio.Reader` reads one line at a time. A line is bounded by the
  configured maximum line length (`WithMaxLineBytes`, default 4 MiB), and the read
  MUST enforce that bound without buffering the whole line: an overlong line is
  rejected as soon as the bound is exceeded, and the remainder of that line is
  discarded up to the next `\n`. The read MUST NOT rely on
  `(*bufio.Reader).ReadBytes`, which swallows `ErrBufferFull` and therefore does not
  enforce the bound; `ReadSlice` (whose `ErrBufferFull` is observable) or an explicit
  length accumulator is required (decision 0003). A line whose length **equals** the
  maximum is accepted; only a strictly longer line is rejected. A non-positive
  `WithMaxLineBytes` value leaves the 4 MiB default in place (decision 0004).
- **Malformed line**: a line that is not valid JSON, or that exceeds the maximum
  length, produces a JSON-RPC parse error (`-32700`) that the transport **emits on
  its writer** — serialized with `Send` under the same lock — and the line is
  discarded: it is never delivered to `Receive` and never echoed. The response is
  `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,…}}` (a parse error has no id),
  and the read loop continues without terminating (edge case "Malformed JSON-RPC
  envelope"; decision 0003).
- **Validation scope**: the transport validates framing only — JSON validity and the
  length bound. A line that is valid JSON but is not a JSON-RPC request is delivered
  verbatim to `Receive`; the `-32600` invalid-request class belongs to the codec
  (decision 0002) and the server, not the transport (decision 0003). This rule is
  **stdio-scoped**: the Streamable HTTP handler differs, because it must build a typed
  `*core.Request` to dispatch at all (Section 4, decision 0008).
- **Writes**: `Send` serializes writes under an internal lock so that two concurrent
  calls cannot interleave bytes within a line; each `Send` emits exactly one
  newline-terminated frame.
- **Lifecycle**: `Close` closes the reader `r` when it implements `io.Closer` — the
  mechanism that releases a read goroutine parked in a blocking read (R-017) — and does
  **not** close the writer, which the caller owns; `Close` is idempotent and
  non-blocking (decision 0004).
- **EOF**: closing the read side of the pipe surfaces as a typed transport error from
  `Receive`, not a panic. End of the read side is a terminal read condition, not a
  close: the transport is not closed and `Send` remains usable, because a peer that
  half-closes its write side has not closed the transport (decision 0004).
- stdio carries the protocol on standard output; the transport writes nothing else to
  standard output and takes no HTTP auth (FR-026). No session identifier is used
  (modern mode).

---

## 4. Streamable HTTP (FR-021, R-005)

- **Single endpoint**: all MCP traffic targets one URL. Requests are HTTP `POST`. Any other
  method is answered `405 Method Not Allowed` (with `Allow: POST`) and is never dispatched —
  this includes `GET` and `DELETE`, the legacy stream and session termination this revision
  removed (decision 0007).
- **Client dialer (decisions 0009, 0010)**: `StreamableHTTPDial` maps one `Send` to exactly one HTTP
  `POST` to the endpoint, carrying the frame as the request body, and exposes the frames of
  that response body through `Receive` — a `Content-Type: application/json` body is one frame,
  a `Content-Type: text/event-stream` body is one frame per event delivered as the stream
  produces them (streamed, not buffered; R-016), and an empty body (the `202` a notification
  receives) contributes no frame. The client sends `Content-Type: application/json` and
  `Accept: application/json, text/event-stream`, and no session-identifier header in modern
  mode. The constructor validates the endpoint and returns a typed error
  (`errors.Is(err, core.ErrTransport)`) for a string that is not a usable URL, rather than
  deferring the failure to the first `Send`. `Send`'s context bounds the request only until the
  response header arrives; the response body is read under the transport's own lifetime, which
  `Close` cancels, so a streamed body is not aborted by a `Send` context that has already ended
  (decision 0010). A body that ends normally (EOF) contributes no further frames and is not an
  error; a body that fails to read, or exceeds the 4 MiB bound (R-019), is a terminal transport
  failure — every later `Send` and `Receive` returns a typed error
  (`errors.Is(err, core.ErrTransport)`) rather than `Receive` blocking forever (decision 0010,
  R-017).
- **Accept negotiation**: the client sends
  `Accept: application/json, text/event-stream`. The server chooses the response body
  shape:
  - **JSON body** (`Content-Type: application/json`) for a single JSON-RPC response.
  - **SSE body** (`Content-Type: text/event-stream`) for multi-part responses and for
    server-initiated traffic, including notifications and `input_required` follow-ups.

  This SDK's handler answers with a JSON body when the request's `Accept` includes
  `application/json`, and with an SSE body otherwise, since a `core.Handler` returns one
  response and multi-part traffic is not reachable from it. A response carried on SSE is the
  `data` of a data-only event — no `event:` field — so it keeps the SSE default `message`
  type, and the stream is flushed after it (decision 0007).
- **Notifications**: a `POST` whose body is a JSON-RPC notification is answered with
  `202 Accepted` and an empty body.
- **Errors**: JSON-RPC errors are returned with the HTTP status in
  wire-protocol.md Section 6.1. The status asserted there for method-not-found
  (`-32601`) is **`404 Not Found`**, confirmed by T009 against the MCP `2026-07-28`
  HTTP binding (verification note below).
- **Envelope validation (decision 0008)**: unlike stdio (Section 3), the handler decodes
  the request body itself, because `core.Handler.Handle` takes a typed `*core.Request` and
  a malformed or incomplete request MUST NOT be dispatched (wire-protocol.md Section 6.1,
  FR-018). It reuses `core.Decode` rather than re-implementing the codec (decision 0002): a
  body that is not valid JSON is answered `-32700` (`400 Bad Request`) with `id` `null`, and
  valid JSON that is not exactly one JSON-RPC request — a wrong or missing `jsonrpc`, a
  client-sent response, a batch, or a non-object — is answered `-32600` (`400 Bad Request`).
  Neither is ever dispatched. Section 3's "framing only / the `-32600` class belongs to the
  server" rule is stdio-scoped; the HTTP divergence is recorded in decision 0008.
- **Auth rejection**: a handler rejection carrying `*core.AuthError`, or one satisfying
  `errors.Is(err, core.ErrAuth)`, is answered `401 Unauthorized` or `403 Forbidden` — never
  a JSON-RPC internal error — and the two stay distinct only in the typed error
  (data-model.md error table, FR-025; decision 0007).
- **Required request headers (recorded deviation)**: the binding requires
  `MCP-Protocol-Version`, `Mcp-Method`, and `Mcp-Name` on every request, and requires a
  server that processes the body to reject a mismatch with `400 Bad Request` and `-32020`
  (`HeaderMismatch`). **This release does not implement that validation** — see decision
  0007 and the deferred tasks T126–T127. A deployment relying on an intermediary to route or
  rate-limit by those headers is therefore unprotected against a header/body mismatch until
  that work lands.
- **No session header in modern mode**: modern requests carry no session-identifier
  header; all protocol context is in per-request `_meta` (FR-003, FR-055). A legacy
  session identifier is handled only in legacy mode (wire-protocol.md Section 9).
- **Bounds**: request and response bodies are bounded by `WithMaxBodyBytes` (default
  4 MiB) and by the SSE bounds in Section 5; responses are streamed rather than fully
  buffered where the binding permits (R-016). A body over the bound is rejected with a 4xx
  status and never dispatched (FR-018); Section 6.1 fixes no code and status for that
  condition, so the specific status is not contractual — `413` is the conventional choice
  (decision 0007).
- **Shutdown**: cancelling the request context or closing the transport aborts the
  in-flight HTTP request and releases the response body.

**T009 verification (MCP `2026-07-28` Streamable HTTP binding).** The method-not-found
HTTP status asserted in wire-protocol.md Section 6.1 (`404 Not Found` for `-32601`) is
**confirmed correct** against the authoritative revision, so no value changed here. The
binding's "Protocol Version Header" subsection states that a server which does not
implement the requested RPC method **MUST** respond with `404 Not Found` and a JSON-RPC
error with code `-32601` (`Method not found`), and that the JSON-RPC error body
distinguishes this case from the bare `404` a legacy HTTP+SSE server returns when it does
not host the modern MCP endpoint. The *(provisional)* marker is therefore removed in
[wire-protocol.md](./wire-protocol.md) Section 6.1.

Source: `https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http.md`
("Request Metadata" → "Protocol Version Header"; corroborated by the "Sending Messages"
notification rule and the Backward Compatibility fallback list, both of which treat `404`
alongside `400`/`405` as a modern-server response carrying a JSON-RPC error body).

---

## 5. SSE reader and writer bounds (R-006)

The standard library has no SSE support and the zero-dependency rule forbids a library,
so `transport` ships a bounded, hand-written implementation over `bufio`.

**Surface** (decision 0005). The reader and writer are internal to `transport` — their
only consumers are the Streamable HTTP handler (`http.go`) and dialer (`httpdial.go`),
both in-package — so the surface is unexported and is documented here rather than added
to the public constructor list in Section 2:

```go
// sseEvent is one decoded server-sent event.
type sseEvent struct {
	Event string // "event" field; "" is the default "message" type
	Data  string // the event's "data" fields joined with "\n"
	ID    string // the most recent "id" field
	Retry int    // the "retry" field in milliseconds; 0 when absent
}

func newSSEReader(r io.Reader, opts ...sseOption) *sseReader
func (r *sseReader) Next() (sseEvent, error)

func newSSEWriter(w io.Writer, opts ...sseOption) *sseWriter
func (w *sseWriter) Write(ev sseEvent) error

type sseOption func(*sseConfig)

// withMaxEventBytes bounds a single event's size for both the reader and the writer.
// A non-positive value leaves the 4 MiB default in place (R-019, decision 0004).
func withMaxEventBytes(n int) sseOption
```

Reader rules:

- Parses the `event`, `data`, `id`, and `retry` fields; joins multiple `data` lines of
  one event with `\n`; ignores comment lines beginning with `:`.
- Enforces a maximum event size and bounded read buffering (default 4 MiB per event).
  An event that exceeds the bound is a typed transport error and terminates only that
  stream, not the session.
- An incomplete final event at EOF is discarded: the partial event is never yielded, and
  `Next` reports `io.EOF`. Turning end-of-stream into a typed transport error is the
  enclosing transport's responsibility (Section 1), not the reader's.
- A blank line that closes a block carrying no `data` field (for example a run of comment
  lines) dispatches nothing; `Next` advances to the next event or to `io.EOF`.
- A terminal condition is **sticky** (decision 0006). Once `Next` has reported `io.EOF`, or
  a typed error because an event exceeded the bound, the reader is exhausted: every later
  `Next` returns that same error and reads nothing further from the underlying stream. After
  a bound error the reader does not resume mid-stream — the remainder of the oversized event
  is discarded, never parsed as new events.

Writer rules:

- Emits well-formed events, flushing after each one so a consumer receives an event as
  soon as it is produced. The flush is issued through `interface{ Flush() }` — the shape
  `http.Flusher` satisfies — so an `http.ResponseWriter` is streamed immediately while a
  plain `io.Writer` is written unflushed.
- Enforces a maximum write size per event and returns a typed error on overflow.
- Field order on the wire is not normative; the canonical minimal event (a lone `data`
  field) is emitted as `data: <value>\n\n`, with no line for a zero `event`, `id`, or
  `retry`, and every event round-trips through the reader unchanged.

Both sides are safe for concurrent use; the writer's emissions are serialized so
events cannot interleave.

---

## 6. Adapter transports

The two adapter transports live in separate nested modules (FR-041) and are described
here from each adapter's own documentation standpoint. Neither is imported by `core`,
`client`, or `server` (FR-022, FR-023).

### 6.1 gRPC adapter (`adapters/grpc`)

*From the adapter's documentation standpoint, this is the wire contract a gRPC peer
must adopt:*

- **Payload**: each JSON-RPC envelope is transported as **opaque bytes**. The adapter
  uses a custom `grpc.Codec` handling `[]byte` — no protobuf message is generated or
  owned by this project.
- **Service path**: a single documented, versioned service path (for example
  `/mcp.rpc.v1.McpRPC/`) hosts both methods.
- **Method set**:
  - a **unary** method (`Call`) carrying one request envelope and returning one
    response envelope;
  - a **server-streaming** method (`Stream`) carrying notifications and multi-part
    traffic from server to client.
- **No project-owned schema**: the project generates and owns no `.proto` file
  (FR-022).
- **Interoperability consequence (stated honestly)**: because no schema is published,
  gRPC interoperability is limited to peers that adopt this exact documented
  method-and-bytes contract — in practice this SDK's own client and server, or a third
  party that reads this documentation. Interoperating with independent gRPC peers
  would require a shipped schema, which the specification excludes.

The adapter is an implementation of `core.Transport`, so a `client` or `server`
consumes it without knowing it is gRPC.

### 6.2 NATS adapter (`adapters/nats`)

*From the adapter's documentation standpoint:*

- **Subject model** (R-013), with a configurable prefix:
  - requests: `<prefix>.<method>` using NATS request/reply;
  - notifications: `<prefix>.notification.<method>` for subscribers;
  - a single inbound subscription dispatches server-bound requests.
- **Correlation**: replies are correlated by the JSON-RPC `id`.
- **Payload**: the JSON-RPC envelope is carried verbatim as the NATS message payload.
- **Consequence**: MCP and JSON-RPC semantics are preserved end-to-end; no encoding
  layer is introduced.

The adapter implements `core.Transport` and is imported only by binaries that opt into
it.

---

## 7. Requirement → transport rule mapping

| Requirement | Contract rule |
|---|---|
| FR-019 | Section 1: `core.Transport` is the interface independent of any implementation |
| FR-020 | Section 3: stdio is newline-delimited JSON-RPC over stdin/stdout |
| FR-021 | Section 4: Streamable HTTP as the primary HTTP binding — single endpoint, `POST`, JSON and SSE bodies |
| FR-022 | Section 6.1: gRPC is an optional nested-module adapter carrying opaque envelopes with no project-owned schema |
| FR-023 | Section 6.2: NATS is an optional nested-module adapter |
| FR-010 | Sections 3, 4: the client supports both stdio and Streamable HTTP |
| FR-016 | Sections 3, 4: the server supports both stdio and Streamable HTTP |

---

## Resolved design decisions

Both items this document previously left open were settled in
[research.md](../research.md) (R-019):

- **Default byte budgets**: 4 MiB, configurable per transport, applied uniformly as the
  stdio maximum line length, the HTTP body limit, the bound on a single SSE event, and the
  `requestState` size bound. One bound, applied consistently, is what makes the R-016
  bounded-work invariant testable.
- **Adapter method names**: `Call` (unary, request/response) and `Stream` (server-streaming,
  notifications and multi-part traffic) on the documented example service path are
  normative. They are adapter-local constants, not MCP protocol surface, so naming them here
  freezes nothing that a protocol revision could contradict — but changing them after
  release is a breaking change to the adapter's public contract, which is why they are
  recorded now rather than at implementation time.
- **Resource uniqueness key** (raised in [data-model.md](../data-model.md)): the **URI**;
  `name` is a display label. See R-019.

Separately, the stdio framing mechanisms this document previously left implicit were
resolved while writing the T032 tests and are recorded in
[decision 0003](../../../docs/decisions/0003-stdio-framing.md): the transport emits the
`-32700` parse error on its writer and discards the line, validates framing only (never
JSON-RPC semantics), and enforces the maximum line length with a bounded read (`ReadSlice`,
not `ReadBytes`). The stdio lifecycle and bound-boundary points — a non-positive
`WithMaxLineBytes` leaves the default, a maximum-length line is accepted, `Close` closes a
closable reader but not the writer, and EOF is not `Close` — are recorded in
[decision 0004](../../../docs/decisions/0004-stdio-lifecycle-and-bound.md). The SSE reader
and writer surface this document previously left undeclared — the unexported
`sseEvent`/`newSSEReader`/`Next`/`newSSEWriter`/`Write`/`withMaxEventBytes` surface, the
`io.EOF` end-of-stream signal, the "a data-less block dispatches nothing" rule, and the
`interface{ Flush() }` flushing mechanism — is recorded in
[decision 0005](../../../docs/decisions/0005-sse-surface.md) and stated in Section 5 above.
The SSE reader's terminal-error behaviour — that a terminal condition (`io.EOF` or a bound
error) is **sticky**, so later `Next` calls return the same error and never resume mid-stream
— is recorded in [decision 0006](../../../docs/decisions/0006-sse-terminal-error.md) and
stated in Section 5 above.

The Streamable HTTP choices Section 4 left implicit — the `Accept`-based response-shape rule
(JSON when accepted, otherwise a flushed data-only SSE event), `405` for a non-`POST` method,
the unpinned status for an over-bound body, the `401`/`403` accompaniment of an auth
rejection, and the recorded deviation for the binding's required request headers and `-32020`
validation — are recorded in
[decision 0007](../../../docs/decisions/0007-http-response-shape.md) and stated in Section 4
above.

The HTTP handler's envelope-validation split — that the handler, not the server, produces
`-32700` and `-32600` and reuses the codec rather than duplicating it, because it must build a
typed `*core.Request` and a malformed request must never be dispatched, while Section 3's
"framing only" rule stays stdio-scoped — is recorded in
[decision 0008](../../../docs/decisions/0008-http-envelope-validation.md) and stated in
Sections 3 and 4 above.

The client dialer's half of the Streamable HTTP binding — that `Send` is one `POST` and
`Receive` yields the response body's frames (one frame for a JSON body, one per SSE event,
streamed; none for a `202`), the request `Content-Type`, and the constructor's up-front
endpoint validation — is recorded in
[decision 0009](../../../docs/decisions/0009-streamable-http-dialer.md) and stated in
Section 4 above.

The client dialer's context lifetime and response-body failure model — that `Send`'s context
bounds only the request/response-header exchange while the body is read under the transport's
own lifetime, that a normal EOF is not an error, and that a read failure or an over-bound body
is a terminal transport failure surfaced through both `Send` and `Receive` — are recorded in
[decision 0010](../../../docs/decisions/0010-streamable-http-dialer-failure.md) and stated in
Sections 1 and 4 above.
