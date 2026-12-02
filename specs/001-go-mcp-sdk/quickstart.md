# Quickstart: Independent Go MCP SDK (`001-go-mcp-sdk`)

**Feature**: `001-go-mcp-sdk` | **Era**: modern `2026-07-28` (default) | **Legacy**: `2025-11-25` (opt-in)

This is the developer-facing quickstart the finished SDK must support. It is a **design
target**, not a transcript of working code: every identifier below is exactly the surface
Phase 1 committed to in [contracts/core-api.md](./contracts/core-api.md),
[contracts/transport.md](./contracts/transport.md), and
[contracts/cli.md](./contracts/cli.md), with entity shapes from
[data-model.md](./data-model.md). The `tasks.md` work must make each snippet compile and
run; §9 lists the acceptance checks for this document.

Two rules shape every example:

- **Modern is the default.** You get the `2026-07-28` era unless you opt into legacy with
  an explicit era option. The era is never inferred from traffic (FR-051).
- **Nothing third-party is reachable from your binary unless you ask for it.** The root
  module is standard-library only; gRPC, NATS, the official-SDK bridge, YAML config, and
  the CLI each live in their own module (R-001).

---

## 1. Install

```bash
go get github.com/qi-lore/qi-mcp-sdk@latest
```

That is the whole dependency footprint for a server or a client. An adapter is a second
module you pull on purpose:

```bash
go get github.com/qi-lore/qi-mcp-sdk/adapters/nats@latest
```

Verify rather than trust it — this is exactly what CI asserts (SC-002):

```bash
go list -m all   # expect: your module and github.com/qi-lore/qi-mcp-sdk — nothing else
```

---

## 2. Server-only quickstart (SC-011 target)

Register one tool, serve it over stdio, get a valid response. This is the first thing a new
user does, and it must work on the first attempt from this document alone.

```go
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"github.com/qi-lore/qi-mcp-sdk/core"
	"github.com/qi-lore/qi-mcp-sdk/server"
	"github.com/qi-lore/qi-mcp-sdk/transport"
)

type echoInput struct {
	Message string `json:"message"`
}

func main() {
	// server.New does not fail: nothing is validated until registration or Serve.
	srv := server.New(
		server.WithImplementation(core.Implementation{Name: "echo", Version: "1.0.0"}),
	)

	// Registration validates the name against the MCP tool name rules and against
	// existing registrations. A violation returns a *core.RegistrationError and leaves
	// the server unchanged (FR-013, SC-015).
	err := srv.RegisterTool(
		core.ToolDefinition{
			Name:        "echo",
			Description: "Returns the message it was given.",
			InputSchema: &core.JSONSchema{Raw: json.RawMessage(`{
				"type": "object",
				"properties": {"message": {"type": "string"}},
				"required": ["message"]
			}`)},
		},
		func(ctx context.Context, call *core.ToolCall) (*core.ToolResult, error) {
			var in echoInput
			if err := json.Unmarshal(call.Arguments, &in); err != nil {
				// Typed error, not a panic; the server converts it to a JSON-RPC
				// invalid-params response (FR-018).
				return nil, core.ErrValidation
			}
			return &core.ToolResult{
				Content: []core.ContentBlock{core.TextContent("echo: " + in.Message)},
			}, nil
		},
	)
	if err != nil {
		log.Fatal(err)
	}

	// Modern era by default: no handshake, no session id, per-request _meta.
	if err := srv.Serve(context.Background(), transport.Stdio(os.Stdin, os.Stdout)); err != nil {
		log.Fatal(err)
	}
}
```

Notes that matter in production:

- **Standard output belongs to the protocol under stdio.** Diagnostics go through the
  injected `core.Logger`, silent by default and writing to standard error when enabled
  (NFR-011). Never `fmt.Println` in a stdio server.
- **Every blocking call takes `context.Context` first** (NFR-004); cancellation unwinds the
  serve loop and releases every goroutine the transport owns (R-017).
- **`Serve` returns when the connection ends.** The modern era is stateless at the protocol
  layer, so there is no global state to reset between runs.

Talk to it with any modern client — the SDK's own, or any peer that speaks `2026-07-28`:

```jsonc
// one line on stdin — a modern tools/call with the required per-request _meta (FR-002)
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{
  "name":"echo","arguments":{"message":"hello"},
  "_meta":{
    "io.modelcontextprotocol/protocolVersion":"2026-07-28",
    "io.modelcontextprotocol/clientCapabilities":{}
  }}}
```

```jsonc
// one line on stdout
{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"echo: hello"}]}}
```

A response omitting `resultType` means `complete` (FR-006); `input_required` is the only
other value in this release.

---

## 3. Client quickstart

```go
ctx := context.Background()

sess, err := client.New(transport.Stdio(os.Stdin, os.Stdout),
	client.WithClientCapabilities(core.ClientCapabilities{}),
)
if err != nil {
	return err
}
defer sess.Close()

// server/discover advertises the revision set and capabilities (FR-014).
disc, err := sess.Discover(ctx)
if err != nil {
	return err
}
log.Println("server:", disc.ServerInfo.Name, "protocol:", disc.ProtocolVersion)

tools, err := sess.ToolsList(ctx, nil)
if err != nil {
	return err
}
_ = tools

call, err := sess.ToolsCall(ctx, &client.ToolsCallParams{
	Name:      "echo",
	Arguments: json.RawMessage(`{"message":"hi"}`),
})
if err != nil {
	return err
}
```

A session is safe for concurrent use, and the client fills in the required per-request
`_meta` for you, so you never hand-write it. Typed operations exist for `server/discover`,
`tools/list`, `tools/call`, `resources/list`, `resources/read`, `prompts/list`,
`prompts/get`, plus notification handling (FR-009):

```go
cancel := sess.OnNotification("notifications/tools/list_changed", func(ctx context.Context, n *core.Request) error {
	return nil
})
defer cancel()
```

### Streamable HTTP instead of stdio

```go
t, err := transport.StreamableHTTPDial("https://example.com/mcp")
if err != nil {
	return err
}

sess, err := client.New(t,
	client.WithTokenSource(myTokenSource),        // FR-011
	client.WithResource("https://example.com/mcp"), // RFC 8707 matching
)
```

One endpoint, `POST`, a JSON body for a single response and SSE for multi-part or
server-initiated traffic; no session-identifier header in modern mode (FR-021, R-005).

---

## 4. MRTR (mid-request tool round trip, FR-006/FR-007)

`sess.Call` drives one logical request to completion, performing the MRTR loop for you: while
the server returns `resultType: "input_required"`, it calls your resolver and retries with the
collected `inputResponses` and the echoed `requestState`.

```go
res, err := sess.Call(ctx,
	&core.Request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "tools/call", Params: params},
	resolverFunc(func(ctx context.Context, reqs []core.InputRequest) ([]core.InputResponse, error) {
		out := make([]core.InputResponse, 0, len(reqs))
		for _, r := range reqs {
			out = append(out, core.InputResponse{
				ID:     r.ID,
				Result: json.RawMessage(`{"content":[{"type":"text","text":"confirmed"}]}`),
			})
		}
		return out, nil
	}),
)
```

`requestState` is opaque: echo it back verbatim and never interpret it. It is capped at the
transport's maximum message size (4 MiB by default, R-019), so a peer cannot make you buffer
without bound. Returning an error from the resolver abandons the flow without corrupting
subsequent requests.

If you want the raw exchange, use the typed operations and inspect
`ResultType`/`InputRequests`/`RequestState` on the result yourself — the driver is a
convenience over the same public types.

---

## 5. Middleware and auth

Middleware is an ordered chain: request hooks run outermost-first, response hooks in reverse.
A hook may reject, which short-circuits **before** dispatch and yields a typed error plus the
appropriate HTTP status (FR-017, FR-024, R-009).

```go
srv := server.New(
	server.WithLogger(core.SlogLogger(slog.Default())),
	server.WithHooks(
		middleware.Chain(
			middleware.Recovery(), // a panic in a handler becomes an error (-32603/500)
			middleware.Logging(core.SlogLogger(slog.Default())),
		),
	),
)
```

OAuth 2.1 on the HTTP transport, using the standard-library default validator:

```go
v, err := auth.DefaultValidator(
	auth.WithIssuer("https://auth.example.com"),
	auth.WithAudience("https://example.com/mcp"),
	auth.WithResource("https://example.com/mcp"), // RFC 8707 resource must match (FR-026)
	auth.WithClockSkew(30*time.Second),
	auth.WithKeyCacheTTL(10*time.Minute),
)
if err != nil {
	return err
}

srv := server.New(server.WithHooks(middleware.Auth(v, "https://example.com/mcp")))
```

The default validator uses only the standard library: an explicit algorithm allowlist
(`none` and unlisted `alg` values are rejected), issuer/audience/expiry/nbf checks with the
configured skew, and published keys cached and re-fetched once on an unknown `kid` so
rotation needs no restart (R-008). **Token text never appears in an error or a log line**
(FR-027, SC-007). Need RFC 7662 introspection or an internal authorizer? Implement
`core.TokenValidator` and inject it — the contract is in `core`, the implementation is yours
(FR-025). The SDK supplies no OAuth authorization server.

---

## 6. Legacy era (`2025-11-25`), explicitly selected

Legacy support is first-class but never implicit. Opt in at construction; everything after
that reuses the same types.

```go
srv := server.New(server.WithEra(core.EraLegacy))
```

```go
sess, err := client.New(t, client.WithEra(core.EraLegacy)) // performs initialize on first use
```

What changes, and only this:

| | Modern `2026-07-28` (default) | Legacy `2025-11-25` (opt-in) |
|---|---|---|
| Connection setup | none — stateless | `initialize` → `initialized` handshake |
| Revision carriage | per-request `_meta` | negotiated once in the handshake |
| Session | none | server-issued session identifier on subsequent requests |
| Per-request `_meta` | required (FR-002) | not required |

Only `2025-11-25` is accepted from the legacy era; a handshake offering any other revision is
answered with a typed negotiation error naming the supported revisions
(`*core.UnsupportedProtocolVersionError`, `*core.NegotiationError` — FR-005, FR-054). A legacy
session id on a modern request, or a `_meta`-only request in legacy mode, is rejected
deterministically rather than half-honoured. The boundary is recorded in
[`docs/decisions/0001-protocol-eras.md`](../../docs/decisions/0001-protocol-eras.md) as
Principle III and FR-056 require.

Enabling legacy support must not change modern behaviour — that is SC-013, asserted by
running the modern integration suite twice, with legacy on and off.

---

## 7. Adapters (separate modules)

Each adapter is its own Go module, so importing one never widens the dependency graph of
someone importing only `core`, `client`, or `server` (FR-041, SC-009). The constructor names
below are illustrative; the gRPC method-and-bytes contract is normative in
[contracts/transport.md](./contracts/transport.md), and the NATS subject model in R-013.

```go
// go get github.com/qi-lore/qi-mcp-sdk/adapters/nats@latest
srv.Serve(ctx, nats.New(nats.Config{
	URL:           "nats://127.0.0.1:4222",
	SubjectPrefix: "mcp", // requests on <prefix>.<method>, notifications on <prefix>.notification.<method>
}))
```

```go
// go get github.com/qi-lore/qi-mcp-sdk/adapters/officialsdk@latest
// Bridge an existing official-SDK tool definition into this SDK.
tool, err := officialsdk.FromOfficialTool(officialTool) // lossy fields are reported by name, never dropped (FR-030)
```

Honest limits, both decided rather than discovered:

- **gRPC** carries opaque JSON-RPC envelopes over a custom raw codec (`[]byte`) with a
  documented method set (`Call`, `Stream`) and **no project-owned protobuf schema**. Peers
  must adopt that documented method-and-bytes contract; this SDK's own client and server do
  (R-012).
- **Official-SDK bridge** pins one official-SDK version in its own `go.mod`, so round-trip
  results stay reproducible (R-014).

---

## 8. CLI

```bash
# Serve the configured server (default transport: stdio).
qi-mcp serve --config ./mcp.yaml

# Ask a server what it supports; --json for machine-readable output.
qi-mcp discover --transport http --url https://example.com/mcp --json

# Make one call and print the result.
qi-mcp invoke --transport http --url https://example.com/mcp \
  --tool echo --arguments '{"message":"hi"}'
```

```jsonc
// qi-mcp discover --json — structured output on stdout, exit 0
{
  "serverInfo": {"name": "echo", "version": "1.0.0"},
  "protocolVersion": "2026-07-28",
  "supportedVersions": ["2026-07-28", "2025-11-25"],
  "capabilities": {"tools": {"listChanged": false}}
}
```

If the server is unreachable, stdout stays empty, the diagnostic goes to stderr, and the exit
code is `1`. An invalid flag or malformed configuration exits `2`. Never a half-written JSON
document on stdout (FR-058, SC-014).

Configuration precedence: **flags > environment > file > defaults**, with `QI_MCP_`-prefixed
environment variables, and YAML and JSON both accepted. `serve --transport stdio --json` is
refused with exit `2`, because stdout carries the protocol (R-019). `invoke` surfaces an
`input_required` result rather than driving MRTR, and exits `1` (R-019).

---

## 9. What you should verify before trusting this document

These are the acceptance walkthroughs for the quickstart, and they become integration tests:

1. **SC-011** — a developer who has never seen the SDK completes §2 in one pass: register a
   tool, serve over stdio, get a valid `tools/call` response.
2. **SC-014** — §8's exit codes and stdout/stderr separation hold for the success,
   unreachable-server, and bad-flag cases.
3. **SC-002 / SC-003** — §1's `go list -m all` prints nothing beyond the root module, for a
   `core`-only consumer and a `server`+stdio consumer.
4. **SC-013** — §6's "nothing else changes" guarantee holds with legacy on and off.

Anything in this document that those checks cannot demonstrate is a documentation defect,
not a nuance.
