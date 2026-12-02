# Contract: Wire Protocol

**Feature**: `001-go-mcp-sdk` | **Era**: modern `2026-07-28` (primary) | **Legacy**: `2025-11-25`

This document is the on-the-wire contract the SDK implements and any interoperating
peer may rely on. It describes message shapes and sequencing only; Go types live in
[core-api.md](./core-api.md) and framing lives in [transport.md](./transport.md).
The authoritative sources are the MCP `2026-07-28` specification (modern era) and the
MCP `2025-11-25` specification (legacy era); where they are silent, this contract is
the project's record.

**Normative status.** Items marked *(provisional)* are the project's chosen value pending
confirmation against the authoritative MCP `2026-07-28` revision. Constitution Principle III
forbids inventing protocol behaviour, so a conformance-verification task (recorded in
[plan.md](../plan.md), Constitution Check G3) MUST confirm or correct each provisional value
*before* the code depending on it is written. All three items this document once marked
*(provisional)* are now verified against the revision: the SDK error codes `-32001`/`-32002`
(T007) — see [Section 6](#6-reserved-and-sdk-error-codes); the `server/discover` member names
(T008) — see [Section 3](#3-serverdiscover-fr-004-fr-014); and the HTTP status used for
method-not-found (T009), confirmed as `404 Not Found` — see
[Section 6.1](#61-http-status-accompaniment-fr-018-fr-021). No *(provisional)* marker remains.
Everything else is either fixed by the specification or is a project-level choice recorded in
[research.md](../research.md) (R-019).

---

## 1. JSON-RPC 2.0 envelopes (FR-001)

Every message is a single JSON object with a `jsonrpc` member whose value is the
string `"2.0"`. Four shapes exist: **request**, **response**, **error**, and
**notification**. A response and an error both carry the request `id` and are
mutually exclusive; a notification carries neither `id` nor response members.

The SDK's codec enforces these rules in both directions: it rejects a violating
frame on receipt, and `core.Encode` reports an error instead of emitting an envelope
whose `jsonrpc` is not exactly `"2.0"`, or a response carrying both or neither of
`result`/`error` (`docs/decisions/0002-codec-validation.md`; V1, V2).

### 1.1 Request

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "echo",
    "arguments": {"text": "hello"},
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {"elicitation": {}}
    }
  }
}
```

- `id` is a string or a number and is chosen by the sender.
- `params` is optional for methods that take no parameters. For the methods in this
  contract, `params._meta` is mandatory (Section 2).

### 1.2 Response (success)

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "resultType": "complete",
    "content": [{"type": "text", "text": "hello"}]
  }
}
```

### 1.3 Response (error)

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "error": {
    "code": -32602,
    "message": "invalid params: missing io.modelcontextprotocol/protocolVersion",
    "data": {"field": "io.modelcontextprotocol/protocolVersion"}
  }
}
```

### 1.4 Notification

```json
{
  "jsonrpc": "2.0",
  "method": "notifications/tools/list_changed"
}
```

A notification MUST NOT contain `id`, `result`, or `error`. A sender MUST NOT expect
a reply to a notification; a receiver MUST NOT reply to one.

---

## 2. Required per-request metadata (FR-002, FR-003)

Modern-era requests are self-contained. Connection state MUST NOT be used to fill in
any missing protocol context (FR-003). Every modern-era request MUST carry both keys
under `params._meta`:

| Key | Value | Notes |
|---|---|---|
| `io.modelcontextprotocol/protocolVersion` | the selected revision, e.g. `"2026-07-28"` | restated on **every** request |
| `io.modelcontextprotocol/clientCapabilities` | client capability object | `{}` when the client offers no optional features |

`_meta` is a member of `params`. This placement, and the prompt key spellings in
RFC 8707 style, are the project's record of an MCP-2026-07-28 detail and are frozen by
this contract.

Worked request (note the absence of any connection-level handshake):

```json
{
  "jsonrpc": "2.0",
  "id": 42,
  "method": "tools/list",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {"elicitation": {}}
    }
  }
}
```

A request that omits either key is rejected with `-32602` (Section 7). Servers MUST
NOT fall back to a previous request's `_meta`.

---

## 3. `server/discover` (FR-004, FR-014)

Modern-era operation never performs an `initialize` handshake. A client learns the
server's identity, revision support, and capabilities by calling `server/discover`.

### 3.1 Request

```json
{
  "jsonrpc": "2.0",
  "id": "disc-1",
  "method": "server/discover",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {}
    }
  }
}
```

### 3.2 Result

```json
{
  "jsonrpc": "2.0",
  "id": "disc-1",
  "result": {
    "resultType": "complete",
    "supportedVersions": ["2026-07-28"],
    "capabilities": {
      "tools": {"listChanged": true},
      "resources": {"subscribe": false, "listChanged": true},
      "prompts": {"listChanged": true}
    },
    "_meta": {
      "io.modelcontextprotocol/serverInfo": {"name": "echo-server", "version": "0.1.0"}
    },
    "instructions": "Optional human-readable usage hint.",
    "ttlMs": 3600000,
    "cacheScope": "public"
  }
}
```

Capability advertisement shape (FR-014): `capabilities` is an object with the members
`tools`, `resources`, and `prompts`, each either absent or an object. Sub-capability
flags are additive: `listChanged` on any of the three; `subscribe` on `resources`.
An absent member means the feature is not offered.

`supportedVersions` lists the revisions the server accepts. In the modern era this is
`["2026-07-28"]` unless a later revision is added. When legacy support is enabled the array
also lists `"2025-11-25"` (Section 9), but the modern path does not use any handshake to act
on it.

Server identity travels in the result's `_meta` as `io.modelcontextprotocol/serverInfo`
(an object with `name` and `version`), not as a top-level result member. `instructions`
is optional natural-language guidance.

`ttlMs` and `cacheScope` are **required** members of every cacheable result. `ttlMs` is a
non-negative number of milliseconds the client MAY cache the response for, analogous to HTTP
`Cache-Control: max-age` (`0` means immediately stale). `cacheScope` is `"public"` (cachable
across authorization contexts) or `"private"` (cachable only within the same authorization
context), analogous to `Cache-Control: public`/`private`. `server/discover` is cacheable; so
are, for example, `tools/list`, `resources/list`, `resources/read`, and `prompts/list`.

**T008 verification (MCP `2026-07-28`).** Confirmed against the authoritative revision
(`…/server/discover.md` and the schema's `DiscoverResult`):

- **`supportedVersions`, not `supportedProtocolVersions`.** The member carries the versions the
  server supports.
- **`serverInfo` is not a top-level result member.** Identity is
  `result._meta["io.modelcontextprotocol/serverInfo"]`; the revision defines no top-level
  `serverInfo` in the discover result.
- **`instructions`** is correct as asserted (optional).
- **`ttlMs` and `cacheScope` are required** (`DiscoverResult` extends `CacheableResult`), and
  the revision defines **no** top-level `protocolVersion` result member (version travels in
  request `_meta`).

These are corrections, not confirmations, and the *(provisional)* marker on the names is
removed.

---

## 4. Result envelope and `resultType` (FR-006)

Every successful response is a result envelope. `resultType` discriminates the
envelope:

| `resultType` | Meaning |
|---|---|
| `"complete"` | the operation finished; payload is final |
| `"input_required"` | the server needs more input before it can finish (MRTR, Section 5) |

Rules:

- A server MUST include `resultType: "complete"` on a terminal result.
- A client MUST treat an **absent** `resultType` as `"complete"`. This is required for
  legacy interoperability and MUST NOT be reported as an error.
- `resultType` is a member of the `result` object, sibling to the operation payload
  (for example `content`).

---

## 5. MRTR exchange (FR-007)

Multi Round-Trip Requests carry a three-part round trip: `inputRequests` (what the
server needs), `inputResponses` (the client's answers), and an opaque `requestState`
that lets the server resume. The exchange is a sequence of ordinary JSON-RPC
request/response pairs.

### 5.1 Step 1 — initial request

```json
{
  "jsonrpc": "2.0",
  "id": 7,
  "method": "tools/call",
  "params": {
    "name": "send_email",
    "arguments": {"to": "user@example.com", "body": "hi"},
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {"elicitation": {}}
    }
  }
}
```

### 5.2 Step 2 — server returns `input_required`

```json
{
  "jsonrpc": "2.0",
  "id": 7,
  "result": {
    "resultType": "input_required",
    "inputRequests": [
      {
        "id": "confirm-1",
        "method": "elicitation/create",
        "params": {
          "message": "Send this email?",
          "requestedSchema": {
            "type": "object",
            "properties": {"allow": {"type": "boolean"}},
            "required": ["allow"]
          }
        }
      }
    ],
    "requestState": "b3BhcXVlLXJlc3VtZS10b2tlbg"
  }
}
```

- Each entry of `inputRequests` has its own `id`, a `method`, and `params` whose shape
  depends on that method (for `elicitation/create`, a message plus a JSON Schema).
- `requestState` is opaque to the client and MUST be returned verbatim on the retry.
  Its size is bounded by the transport message limit (transport.md).

### 5.3 Step 3 — client retries with `inputResponses` and echoed `requestState`

```json
{
  "jsonrpc": "2.0",
  "id": 8,
  "method": "tools/call",
  "params": {
    "name": "send_email",
    "arguments": {"to": "user@example.com", "body": "hi"},
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {"elicitation": {}}
    },
    "inputResponses": [
      {"id": "confirm-1", "result": {"action": "accept", "content": {"allow": true}}}
    ],
    "requestState": "b3BhcXVlLXJlc3VtZS10b2tlbg"
  }
}
```

- The retry is a **new** request with a **new** `id`. Reusing an in-flight id is not
  permitted (a client must not have two in-flight requests with the same id).
- Each `inputResponses` entry is matched to an `inputRequests` entry by `id`.
- The client MUST echo `requestState` verbatim. A server MAY rely on it to resume.

### 5.4 Step 4 — completion

```json
{
  "jsonrpc": "2.0",
  "id": 8,
  "result": {
    "resultType": "complete",
    "content": [{"type": "text", "text": "sent"}]
  }
}
```

The loop repeats (steps 2–3) while results are `input_required`. A client that cannot
satisfy an `input_required` result MUST abandon the flow: it stops retrying and MAY
issue the same request again later with a fresh `requestState` absent. An abandoned
flow MUST NOT corrupt subsequent requests, because no connection state is retained.

---

## 6. Reserved and SDK error codes

| JSON-RPC `code` | Name | When |
|---|---|---|
| `-32700` | Parse error | the frame is not valid JSON |
| `-32600` | Invalid request | JSON is valid but not a JSON-RPC 2.0 request shape (bad/missing `jsonrpc`, both `result` and `error`, etc.) |
| `-32601` | Method not found | the method is unknown or is not advertised by this server |
| `-32602` | Invalid params | `params` or required `_meta` keys are missing or malformed (FR-002) |
| `-32603` | Internal error | the server failed unexpectedly while handling a dispatched request |
| `-32022` | Unsupported protocol version | the requested revision is not supported (FR-005). Also the code the SDK returns when a legacy handshake offers a revision other than `2025-11-25`, or when the two sides' supported sets are disjoint (FR-054): the revision defines one version-mismatch code, and the two conditions stay distinct only in the SDK's typed errors (below) |

**T007 verification (MCP `2026-07-28`).** Confirmed against the authoritative revision. It
repartitions JSON-RPC's `-32000`…`-32099` range: `-32000`…`-32019` is *legacy* —
implementation-defined, new implementations **SHOULD NOT** use it, and receivers **MUST NOT**
assign cross-implementation meaning to it — while `-32020`…`-32099` is *reserved for the MCP
specification*, and implementations **MUST NOT** emit any code there that the specification
does not define. The revision defines exactly one version-related code:

- **`-32022` — `UnsupportedProtocolVersion`** (`UNSUPPORTED_PROTOCOL_VERSION` in the schema),
  with `error.data = {supported: string[], requested: string}`.

Consequences the contract now reflects:

- **`-32001` was wrong.** It is in the legacy sub-range, which this revision never assigns a
  meaning to; the correct code for unsupported-version is `-32022`.
- **`-32002` must not be emitted.** The revision records `-32002` as *resource not found* for
  `2025-11-25` and earlier (replaced by `-32602`) and states that implementations of this
  version **MUST NOT** emit it. It is *not* a negotiation code.
- **There is no separate negotiation-failure code.** A version mismatch of any kind — unknown
  revision, unsupported revision, or disjoint supported sets — is signalled with `-32022`, so
  the SDK uses `-32022` for both the unsupported-version condition (FR-005) and era/version
  negotiation failure (FR-054). They remain distinct at the Go level via the typed
  `UnsupportedProtocolVersionError` and `NegotiationError` (core-api.md).

Sources: the MCP `2026-07-28` schema
(`https://modelcontextprotocol.io/specification/2026-07-28/schema` — `export const
UNSUPPORTED_PROTOCOL_VERSION = -32022`, the error-code partition comment, and the
`UnsupportedProtocolVersionError` definition) and
`https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning.md` (worked example
returning `"code": -32022`).

Library code never panics for these conditions; each is a typed error inspectable with
`errors.Is`/`errors.As` (core-api.md) — and the *typed error* is the stable contract, not the
numeric code.

### 6.1 HTTP status accompaniment (FR-018, FR-021)

For the Streamable HTTP binding, a JSON-RPC error response is returned with the HTTP
status in this table. Over stdio there is no HTTP status; only the JSON-RPC error is
emitted.

| Condition | JSON-RPC code | HTTP status |
|---|---|---|
| Malformed JSON body | `-32700` | `400 Bad Request` |
| Not a valid JSON-RPC request | `-32600` | `400 Bad Request` |
| Missing/incomplete `_meta` | `-32602` | `400 Bad Request` |
| Unknown/unadvertised method | `-32601` | `404 Not Found` |
| Internal failure | `-32603` | `500 Internal Server Error` |
| Unsupported protocol version | `-32022` | `400 Bad Request` |
| Negotiation failure | `-32022` | `400 Bad Request` |
| Notification accepted (no reply) | — | `202 Accepted` |
| Auth rejection before dispatch | — (typed, no JSON-RPC code) | `401 Unauthorized` / `403 Forbidden` |

**T009 verification (MCP `2026-07-28`).** The method-not-found status was confirmed against
the authoritative revision, not merely asserted: the Streamable HTTP binding states that a
server which does not implement the requested RPC method **MUST** respond with `404 Not
Found` and a JSON-RPC error with code `-32601`, and that the JSON-RPC error body
distinguishes this case from the bare `404` a legacy HTTP+SSE server returns when it does not
host the modern MCP endpoint. The asserted value was correct, so the table is unchanged and
the *(provisional)* marker is removed. Source:
`https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http.md`
("Protocol Version Header"). The same result is recorded in
[transport.md](./transport.md) Section 4.

A malformed or incomplete request MUST never be dispatched (FR-018, edge case
"Malformed JSON-RPC envelope").

---

## 7. Typed negotiation failure (FR-005, FR-054)

Two failures are first-class and carry machine-readable detail in `error.data`:

### 7.1 Unsupported protocol version

A modern request whose `io.modelcontextprotocol/protocolVersion` is not supported is
answered with `code: -32022` and:

```json
{
  "jsonrpc": "2.0",
  "id": 42,
  "error": {
    "code": -32022,
    "message": "Unsupported protocol version",
    "data": {
      "supported": ["2026-07-28"],
      "requested": "2026-06-01"
    }
  }
}
```

`data.supported` and `data.requested` are the members the MCP revision defines for this error;
over HTTP the accompaniment is `400 Bad Request` (Section 6.1), which the revision requires.
The client may retry with a mutually supported revision from `supported`, or surface the typed
`UnsupportedProtocolVersionError` unmodified.

### 7.2 Legacy peer offering any revision other than `2025-11-25`

A legacy handshake that requests a revision other than `2025-11-25` is answered with
`code: -32022` — the same version-mismatch code as Section 7.1, since the MCP `2026-07-28`
revision defines no other — and:

```json
{
  "jsonrpc": "2.0",
  "id": 0,
  "error": {
    "code": -32022,
    "message": "Unsupported protocol version",
    "data": {
      "era": "legacy",
      "supported": ["2025-11-25"],
      "requested": "2025-06-18"
    }
  }
}
```

The legacy-handshake rejection precedes and is out of scope of the modern-era revision, so
`data.era` is this contract's project-level addition; `supported` and `requested` match the
revision's `UnsupportedProtocolVersionError` data shape. The SDK never guesses a revision and
never silently downgrades an exchange from modern to legacy or vice versa. When the two sides'
supported sets are disjoint, the same `-32022` shape is returned with both `supported` sets
expressed in `data`.

---

## 8. Requirement → wire rule mapping

| Requirement | Wire rule imposed |
|---|---|
| FR-001 | Section 1: the four JSON-RPC 2.0 envelope shapes and their required members |
| FR-002 | Section 2: `_meta` carries `protocolVersion` and `clientCapabilities` on every request |
| FR-003 | Sections 2, 5: requests are self-contained; no connection-level fallback; MRTR resume uses `requestState`, not connection state |
| FR-004 | Section 3: `server/discover` is the modern entry point; no `initialize` in the modern path |
| FR-005 | Sections 6, 7.1: version constant `2026-07-28`; `-32022` carries `supported` and `requested` |
| FR-006 | Section 4: `resultType` values and absent-means-`complete` |
| FR-007 | Section 5: `input_required`, `inputRequests`, `inputResponses`, `requestState` |
| FR-008 | Section 2 schema in `requestedSchema` and error `data` are validated with the bounded validator (core-api.md); external `$ref` disabled |
| FR-018 | Sections 6, 6.1: malformed/incomplete rejection with the correct code and HTTP status |
| FR-051 | Sections 3, 9: modern is default; legacy is explicit; only `2025-11-25` accepted |
| FR-054 | Section 7: typed era/version negotiation failures, including disjoint sets and non-`2025-11-25` legacy revisions |

---

## 9. Legacy era (2025-11-25)

Legacy support is first-class but **explicitly selected** (a `core.Era` value; never
inferred from observed traffic — FR-051). The only supported legacy revision is
`2025-11-25`; a peer offering any other legacy revision is rejected with the typed
error in Section 7.2.

### 9.1 Handshake

**`initialize` (client → server).** The first request of a legacy session.

```json
{
  "jsonrpc": "2.0",
  "id": 0,
  "method": "initialize",
  "params": {
    "protocolVersion": "2025-11-25",
    "capabilities": {"elicitation": {}},
    "clientInfo": {"name": "legacy-client", "version": "0.1.0"}
  }
}
```

**`initialize` result (server → client).** Negotiates the revision and MAY issue a
session identifier.

```json
{
  "jsonrpc": "2.0",
  "id": 0,
  "result": {
    "protocolVersion": "2025-11-25",
    "capabilities": {"tools": {"listChanged": true}},
    "serverInfo": {"name": "legacy-server", "version": "0.1.0"}
  }
}
```

When a session identifier is issued, it is carried in the HTTP response header:

```text
Mcp-Session-Id: 1f0c2a94-3c1e-4e2d-9a7b-0b9b2f6e5a11
```

**`initialized` (client → server notification).** Signals the handshake is complete;
no other request may be issued before it.

```json
{"jsonrpc": "2.0", "method": "notifications/initialized"}
```

### 9.2 Session identifier carriage

After a successful handshake, the client MUST echo the issued identifier on every
subsequent HTTP request for that session:

```text
Mcp-Session-Id: 1f0c2a94-3c1e-4e2d-9a7b-0b9b2f6e5a11
```

The server MUST validate it on subsequent requests of the same session (FR-053). A
legacy session identifier presented on a modern request, or a modern `_meta`-only
request arriving in legacy mode, is rejected deterministically rather than
half-honored (edge case "Era boundary violation").

### 9.3 Legacy result tolerance

Legacy results may omit `resultType`; a client MUST treat that as `complete`
(Section 4). A legacy server MAY also omit the modern `_meta` requirements.

### 9.4 Modern path is unaffected

The modern path never uses the `initialize`/`initialized` handshake and never carries
or relies on a session identifier (FR-004, FR-055). Enabling legacy support MUST NOT
alter any modern-era interchange: a modern client still calls `server/discover` and
still sends per-request `_meta`, whether or not legacy mode is enabled on either side.

---

## Provisional items (conformance verification complete)

Every item this document once marked *(provisional)* depended on the authoritative MCP
`2026-07-28` revision and became a verification task (Constitution Check G3 in
[plan.md](../plan.md)) completed *before* the code depending on it was written. All are now
resolved and no *(provisional)* marker remains. The typed errors in
[core-api.md](./core-api.md) remain the stable contract regardless of the numeric values
finally chosen.

Resolved:

- **HTTP status for `-32601`.** Verified by T009 against the `2026-07-28` Streamable HTTP
  binding: `404 Not Found` is correct for method-not-found, and the JSON-RPC error body
  distinguishes it from the bare `404` a legacy HTTP+SSE server returns when it does not host
  the modern MCP endpoint. The asserted value was correct, so it is unchanged and the
  *(provisional)* marker is removed (Section 6.1).
- **`server/discover` member names.** Verified by T008 against the `2026-07-28` revision: it
  uses `supportedVersions` (not `supportedProtocolVersions`), and carries server identity at
  `result._meta["io.modelcontextprotocol/serverInfo"]` with no top-level `serverInfo`;
  `instructions` was already correct. Two further `DiscoverResult` facts were folded in at the
  same time: the required cache members `ttlMs`/`cacheScope`, and the absence of any top-level
  `protocolVersion` member. Corrected in Section 3 and the *(provisional)* marker removed.
- **JSON-RPC codes `-32001` / `-32002`.** Verified by T007 against the `2026-07-28` revision:
  it defines `-32022` (`UnsupportedProtocolVersion`) and forbids emitting `-32002`. The
  contract now uses `-32022` throughout and the *(provisional)* markers are removed (Section 6).
- **`requestState` size bound** is the transport maximum message size (default 4 MiB,
  configurable), fixed in [transport.md](./transport.md).
