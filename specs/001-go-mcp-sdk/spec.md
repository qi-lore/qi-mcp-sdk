# Feature Specification: Independent Go MCP SDK for Protocol 2026-07-28

**Feature Branch**: `001-go-mcp-sdk`

**Created**: 2026-11-20

**Status**: Draft

**Input**: User description: "Build an independent Go SDK for the Model Context Protocol targeting revision 2026-07-28 — stateless per-request metadata, `server/discover`, no `initialize` handshake, MRTR for `input_required` — with modular import paths (`core`, `client`, `server`, `transport`, `middleware`, `auth`, `adapters`), a dependency-free default import graph, stdio and Streamable HTTP transports, optional gRPC/NATS/official-SDK adapter modules, OAuth 2.1 resource-server primitives, configuration loading, a CLI entry point, and CI-enforced process discipline."

**Protocol Target**: MCP `2026-07-28` (primary and default era); legacy era `2025-11-25` (first-class, explicitly selected)

**Constitution**: `.specify/memory/constitution.md`

**Definitions**: *Core* — protocol types, JSON-RPC framing, error codes, version constants, capability types, shared interfaces. *Client* — the MCP client session and request API. *Server* — MCP server registration, routing, and response API. *Transport* — a bidirectional message channel between client and server. *Modern era* — protocol revision `2026-07-28` and later, using per-request metadata and no initialization handshake. *Legacy era* — the revision `2025-11-25`, which uses the `initialize` handshake; this is the only legacy revision the first release supports. *MRTR* — Multi Round-Trip Requests: a server returns `resultType: "input_required"` and the client retries with the requested input. *Official SDK* — `github.com/modelcontextprotocol/go-sdk/mcp`. *Spec artifacts* — the tracked `specs/` directory together with the untracked working directories `.specify/`, `.opencode/`, and `docs/`, and everything in them: specifications, plans, tasks, research, checklists, and decision records.

## Clarifications

### Session 2026-11-20

- Q: Should the first release also interoperate with the legacy-era handshake (`2025-11-25` and earlier), or is modern-only acceptable? → A: Legacy-era support is a first-class, explicitly selected feature; the modern era remains the primary and default era.
- Q: Should the CLI be a full MCP inspector/client/server runner, or a minimal configuration and diagnostic tool for the first release? → A: Minimal — configuration and diagnostics only (`serve`, `discover`, `invoke`); a full interactive inspector is out of scope.
- Q: Should the gRPC adapter use a generated protobuf schema owned by this project, or transport JSON-RPC envelopes as opaque bytes? → A: Transport JSON-RPC envelopes as opaque bytes; no project-owned or generated protobuf schema.
- Q: Which legacy protocol revisions must the first release actually support? → A: `2025-11-25` only; any other handshake revision is rejected with a typed negotiation error listing the supported revisions.
- Q: How must the `auth` module validate an inbound bearer token on an HTTP request? → A: A pluggable validator contract, plus a standard-library-only built-in JWKS/JWT validator used by default (signature, issuer, audience, expiry, then RFC 8707 `resource` matching).
- Q: What logging and observability behavior must the SDK provide by default? → A: An injected logging contract in `core` expressed in terms of the Go standard library's `log/slog`, silent by default; metrics and tracing out of scope for the first release.
- Q: What contract must the CLI follow for its output format and exit codes? → A: Human-readable output by default with a `--json` machine-readable mode, diagnostics on standard error, and exit codes `0` success / `1` operation failure / `2` usage or configuration error.
- Q: What identifier rules must the server enforce when tools, resources, and prompts are registered? → A: Enforce the MCP specification's name rules for each feature plus uniqueness within a server, failing at registration time with a typed error.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Server-only Go developer (Priority: P1)

A Go developer building an MCP server registers tools, resources, and prompts, exposes them over Streamable HTTP or stdio, and ships without importing the official SDK or any community SDK.

**Why this priority**: The server is the most common and most dependency-sensitive integration point. A dependency-free server path is the core value proposition and the smallest slice that can be shipped to a real user.

**Independent Test**: Build a server with one registered tool, expose it over stdio, send a hand-written `tools/call` and `tools/list` request, and assert the responses are valid `2026-07-28` JSON-RPC results. Delivers a working server without any client module.

**Acceptance Scenarios**:

1. **Given** a server with one registered tool, **When** a client sends a valid `tools/call` request with `_meta` containing protocol version and capabilities, **Then** the server dispatches the request and returns a JSON-RPC result with `resultType: "complete"`.
2. **Given** a request missing required `_meta` fields, **When** the server receives it, **Then** the server rejects it with JSON-RPC `-32602` and HTTP 400 when applicable.
3. **Given** a `tools/list` request, **When** the server responds, **Then** the result contains the registered tools and the response is valid JSON-RPC 2.0.
4. **Given** a `server/discover` request, **When** the server responds, **Then** the result advertises the server's capabilities without any prior `initialize` exchange.

---

### User Story 2 - Client-only Go developer (Priority: P1)

A Go developer building an MCP client connects over Streamable HTTP or stdio and calls tools, reads resources, fetches prompts, and completes MRTR flows without writing protocol plumbing.

**Why this priority**: Clients are the other half of every integration. Together with Story 1 these two stories form the minimum end-to-end slice that proves the protocol implementation is real.

**Independent Test**: Point a client at a stub server, exercise each typed operation, and assert that outgoing requests carry the required `_meta` and that inbound responses are decoded into typed results. Delivers a usable client without any server module.

**Acceptance Scenarios**:

1. **Given** a remote server, **When** the client sends a request, **Then** it includes required per-request `_meta` fields and uses JSON-RPC 2.0.
2. **Given** a server that supports a different version, **When** the client receives `UnsupportedProtocolVersionError`, **Then** the client can select a mutually supported version from `supported` and retry, or surface a typed error.
3. **Given** a tool that requires additional input, **When** the server returns `resultType: "input_required"`, **Then** the client can process the `inputRequests`, collect responses, and retry the original request with `inputResponses` and `requestState`.
4. **Given** a server that returns a legacy result with no `resultType`, **When** the client decodes it, **Then** the client treats the result as `complete`.

---

### User Story 3 - Platform integrator using optional transports (Priority: P2)

A platform integrator uses gRPC or NATS transport adapters in existing event-driven or RPC-based architectures without forcing those dependencies on server-only or client-only users.

**Why this priority**: Optional transports unlock a second class of deployment, but they must not compromise the dependency-free promise that Stories 1 and 2 depend on.

**Independent Test**: Build a binary that imports only `server` plus stdio, run dependency analysis, and assert the module graph contains no gRPC or NATS dependency; then build a NATS adapter binary and assert a round-tripped request preserves JSON-RPC and MCP semantics.

**Acceptance Scenarios**:

1. **Given** a build that imports only `server` and the stdio transport, **When** dependency analysis runs, **Then** the module graph contains no gRPC or NATS dependency.
2. **Given** a NATS adapter build, **When** a request is published and a reply is received, **Then** the JSON-RPC message and MCP semantics are preserved.
3. **Given** a gRPC adapter build, **When** a request round-trips through the adapter, **Then** the JSON-RPC message and MCP semantics are preserved.

---

### User Story 4 - Developer migrating from the official SDK (Priority: P2)

A developer with existing code built on `modelcontextprotocol/go-sdk/mcp` bridges tools, resources, prompts, capabilities, and errors between the two SDKs without rewriting the whole integration.

**Why this priority**: Interoperability lowers adoption cost, but it is an optional bridge rather than part of the core protocol promise.

**Independent Test**: Convert representative official-SDK definitions in both directions and assert that the observable fields and error codes survive the round trip.

**Acceptance Scenarios**:

1. **Given** an official-SDK tool definition, **When** converted through the adapter, **Then** the resulting SDK tool definition preserves name, description, input schema, and output schema where present.
2. **Given** an SDK error, **When** converted to the official SDK shape, **Then** the error code and message are preserved.
3. **Given** a conversion in either direction, **When** the value is converted back, **Then** the round trip yields an equivalent definition (round-trip identity for the fields the official SDK supports).

---

### User Story 5 - Legacy-era interoperability (Priority: P2)

A developer who must interoperate with an existing MCP deployment on the legacy era — an SDK client connecting to a legacy-era server, or an SDK server serving legacy-era clients — selects legacy mode explicitly and gets the `initialize` handshake, version negotiation, and session-identifier handling without leaving the SDK.

**Why this priority**: The modern era is the reason this SDK exists, but a large share of deployed MCP endpoints speak the legacy era. First-class legacy support is what makes the SDK adoptable in mixed estates; it is nevertheless secondary to the modern-era promise, so it follows the P1 stories.

**Independent Test**: Start an SDK server in legacy mode, drive it with an SDK client in legacy mode through `initialize`, `initialized`, and `tools/call`, and assert the handshake, negotiated revision, and session identifier behave correctly; then assert the same server with legacy mode disabled rejects the handshake.

**Acceptance Scenarios**:

1. **Given** an SDK client in legacy mode and a server that requires `initialize`, **When** the client connects, **Then** it completes the `initialize`/`initialized` handshake and negotiates a mutually supported revision before issuing any other request.
2. **Given** a negotiated legacy session, **When** the client issues further requests, **Then** it carries the session identifier the server issued and the server validates it.
3. **Given** an SDK server in legacy mode and a legacy-era client, **When** the client completes the handshake, **Then** `tools/list` and `tools/call` succeed using legacy-era message shapes.
4. **Given** an SDK server with legacy mode disabled, **When** a legacy-era client sends `initialize`, **Then** the server rejects it with a typed error and does not pretend to negotiate.
5. **Given** a client and a server whose supported revisions are disjoint, **When** negotiation runs, **Then** the SDK surfaces a typed negotiation error listing both supported sets.
6. **Given** a modern-era client, **When** it connects while legacy support is enabled, **Then** it still uses `server/discover` and per-request `_meta` with no handshake and no session identifier.

---

### User Story 6 - Operator securing an HTTP deployment (Priority: P3)

An operator protects Streamable HTTP endpoints with OAuth 2.1 resource-server primitives and middleware instead of building authorization from scratch.

**Why this priority**: Security is essential for production HTTP deployments but is orthogonal to the core protocol slice, so it follows the P1 stories.

**Independent Test**: Enable auth middleware on a test endpoint and assert that missing, malformed, wrong-audience, and expired tokens are rejected before MCP dispatch while a valid token proceeds.

**Acceptance Scenarios**:

1. **Given** a request without a bearer token, **When** auth middleware is enabled, **Then** the request is rejected before MCP dispatch.
2. **Given** a valid bearer token with the required audience, **When** the request reaches the server, **Then** the MCP request proceeds.
3. **Given** a token with the wrong audience, **When** the request is evaluated, **Then** it is rejected.
4. **Given** an authorization failure, **When** it is logged or returned, **Then** the token value does not appear in the log or the error message.

---

### Edge Cases

- **Malformed JSON-RPC envelope**: a request body that is not valid JSON, or that has a missing/incorrect `jsonrpc` field, is rejected with the appropriate JSON-RPC error and HTTP status; it must never be dispatched.
- **Missing or incomplete `_meta`**: a request lacking `io.modelcontextprotocol/protocolVersion` or `io.modelcontextprotocol/clientCapabilities` is rejected with `-32602`, since no connection state may be used to fill the gap.
- **Unsupported protocol version**: the server responds with `UnsupportedProtocolVersionError` carrying the requested version and the set of supported versions; the client may retry with a mutually supported version or surface the typed error.
- **Absent `resultType`**: treated as `complete` for legacy interoperability (never an error).
- **MRTR interrupted**: a client that cannot satisfy an `input_required` response must be able to abandon the flow without corrupting subsequent requests; `requestState` is treated as an opaque, round-tripped value the server can rely on when it resumes.
- **Unregistered method**: a request for an unknown or unadvertised method returns a typed "method not found" JSON-RPC error, not a panic.
- **Duplicate or malformed registration**: registering two tools, resources, or prompts with the same name, or registering one whose name violates the MCP name rules for its feature, fails at registration time with a typed error rather than silently shadowing or replacing the existing entry.
- **Hostile JSON Schema**: a deeply nested or oversized schema, or one relying on external `$ref`, must be handled within bounded work and must not cause unbounded resource use; external `$ref` resolution is disabled by default.
- **Transport failure mid-stream**: an interrupted SSE stream, a closed stdio pipe, or a dropped NATS reply surfaces as a typed transport error and releases the associated resources.
- **Concurrent requests on one connection**: concurrent in-flight requests must not share mutable protocol context; each remains self-contained.
- **Duplicate/serializing request id**: a client reusing an in-flight JSON-RPC id, or a reply for an unknown id, is handled deterministically rather than mis-associating responses.
- **Auth edge cases**: an expired or not-yet-valid token, a token signed by an unknown issuer, a token whose key id is absent from the issuer's published keys (causing a refresh, and a typed rejection if still unknown), and a token whose `resource` (RFC 8707) does not match the endpoint are all rejected.
- **Adapter conversion of unsupported fields**: converting a definition that carries fields the other SDK cannot express drops them explicitly and documents the loss rather than failing the whole conversion.
- **Legacy handshake failure**: in legacy mode, a peer that rejects `initialize` or proposes a revision the local side does not support produces a typed negotiation error; the connection is never silently downgraded or retried as modern.
- **Disjoint supported revisions**: when the two sides share no common revision, the SDK surfaces a typed error listing both supported sets instead of guessing one.
- **Era boundary violation**: a legacy session identifier presented on a modern request, or a modern `_meta`-only request arriving in legacy mode, is rejected deterministically rather than half-honored.
- **Unsupported legacy revision**: a legacy peer that presents any handshake revision other than `2025-11-25` is rejected with a typed negotiation error listing the supported revisions; the SDK neither guesses nor silently downgrades.
- **Diagnostics on the protocol channel**: any library diagnostic written to standard output would corrupt the stdio transport, where standard output carries the protocol. Because the logger is silent by default and the SDK never writes diagnostics to standard output directly, a stdio session stays protocol-clean even when the caller supplies a logger.
- **CLI failure modes**: a usage or configuration error exits `2` and a runtime failure exits `1`, and in both cases the reason is written to standard error with no partial structured output left on standard output.

## Requirements *(mandatory)*

### Functional Requirements

**Protocol and Core**

- **FR-001**: The SDK MUST implement JSON-RPC 2.0 request, response, error, and notification shapes as required by MCP `2026-07-28`.
- **FR-002**: Requests MUST carry required per-request metadata in `_meta`, including `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities`.
- **FR-003**: Servers MUST NOT rely on prior requests over the same connection to establish protocol context. Each request MUST be self-contained.
- **FR-004**: Servers MUST implement `server/discover`. The SDK MUST NOT require the `initialize` handshake for modern-era operation.
- **FR-005**: The core MUST define version constants for `2026-07-28` and MUST provide a typed `UnsupportedProtocolVersionError` carrying `supported` and `requested` fields.
- **FR-006**: Result responses MUST support `resultType` with at least `complete` and `input_required`. Clients MUST treat an absent `resultType` as `complete` for legacy interoperability.
- **FR-007**: The SDK MUST support MRTR: `input_required` results, `inputRequests`, `inputResponses`, and `requestState` round-tripping.
- **FR-008**: The core MUST provide shared JSON Schema validation helpers with bounded validation and external `$ref` resolution disabled by default.

**Client Module**

- **FR-009**: The client MUST expose typed operations for at least: `server/discover`, `tools/list`, `tools/call`, `resources/list`, `resources/read`, `prompts/list`, `prompts/get`, and notification handling.
- **FR-010**: The client MUST support Streamable HTTP and stdio transports.
- **FR-011**: The client MUST support OAuth 2.1 bearer-token flows through the `auth` module for HTTP-based transports.
- **FR-012**: The client MUST expose a middleware hook for request/response interception.

**Server Module**

- **FR-013**: The server MUST allow registration of tools, resources, and prompts with typed handlers, and MUST enforce the MCP specification's name rules for each feature together with uniqueness within the server. Any violation MUST fail at registration time with a typed error rather than shadowing or replacing an existing registration.
- **FR-014**: The server MUST advertise capabilities in `server/discover` results.
- **FR-015**: The server MUST dispatch `tools/call`, `tools/list`, `resources/list`, `resources/read`, `prompts/list`, and `prompts/get` requests.
- **FR-016**: The server MUST support Streamable HTTP and stdio transports.
- **FR-017**: The server MUST expose middleware hooks for request handling, authentication, logging, and recovery.
- **FR-018**: The server MUST reject malformed requests with the appropriate JSON-RPC error code and HTTP status where applicable.

**Transport Layer**

- **FR-019**: The SDK MUST define a transport interface that is independent of any concrete transport implementation.
- **FR-020**: stdio transport MUST be implemented using newline-delimited JSON-RPC messages over standard input and standard output.
- **FR-021**: Streamable HTTP transport MUST be implemented as the primary HTTP binding, using HTTP POST to a single MCP endpoint and supporting JSON and SSE response bodies as required by the binding.
- **FR-022**: gRPC transport MUST be provided as an optional adapter in a separate module. Importing `core`, `client`, or `server` MUST NOT import the gRPC adapter or its dependencies. The adapter MUST transport JSON-RPC envelopes as opaque payloads and MUST NOT require a project-owned or generated protobuf schema, so that MCP semantics are preserved directly and no wire contract beyond MCP is owned.
- **FR-023**: NATS transport MUST be provided as an optional adapter in a separate module. Importing `core`, `client`, or `server` MUST NOT import the NATS adapter or its dependencies.

**Middleware and Auth**

- **FR-024**: Middleware MUST support chaining and MUST allow a request to be rejected before dispatch.
- **FR-025**: Auth middleware MUST validate bearer tokens and MUST support RFC 8707 `resource` parameter handling for HTTP authorization. Validation MUST be expressed as a pluggable validator contract, and the SDK MUST ship a default validator implemented using only the Go standard library that verifies the token signature against the issuer's published keys, checks issuer, audience, and expiry, and then matches the RFC 8707 `resource` against the endpoint.
- **FR-026**: stdio transport MUST NOT require HTTP auth; credentials SHOULD be read from the environment.
- **FR-027**: Auth failures MUST NOT leak tokens in logs or error messages.

**Adapters for Official SDK**

- **FR-028**: The adapter module MUST convert tools, resources, prompts, capabilities, implementation metadata, and errors between this SDK and `github.com/modelcontextprotocol/go-sdk/mcp`.
- **FR-029**: The adapter module MUST be optional. No core module may import the official SDK.
- **FR-030**: Adapter conversions MUST be covered by round-trip tests.

**Modularity, Build, and Artifacts**

- **FR-031**: The repository MUST provide independent import paths for `core`, `client`, `server`, `transport`, `middleware`, `auth`, and `adapters`.
- **FR-032**: Importing `core` alone MUST NOT import `client`, `server`, concrete transports, middleware, auth, or adapters.
- **FR-033**: The specification set under `specs/` MUST be tracked in git, so it is reviewable as a repository diff, and is consequently carried in the published Go module zip. The remaining SpecKit artifacts — `.specify/`, `.opencode/`, and `docs/` — MUST remain untracked and MUST be listed in the repository `.gitignore` so they cannot enter the module zip, and no build, packaging, or release step may re-add them.
- **FR-034**: The SDK MUST provide YAML and JSON configuration loading for CLI and server startup.
- **FR-035**: The SDK MUST provide a CLI entry point scoped to configuration and diagnostics: serving, discovery, and tool invocation. A full interactive MCP inspector, generic client runner, or session-browsing tool is out of scope for the first release.
- **FR-036**: The project MUST provide unit tests for every package and integration tests for critical paths.

**Git and Process**

- **FR-037**: CI MUST enforce Conventional Commits on the default branch history.
- **FR-038**: CI MUST enforce the branching model and PR target rules where technically possible.
- **FR-039**: The repository MUST use one root Go module for `core`, `client`, `server`, transport interfaces, `middleware`, and `auth`.
- **FR-040**: The root module MUST NOT contain third-party runtime dependencies in the import graph of `core`, `client`, `server`, transport interfaces, `middleware`, or `auth`.
- **FR-041**: `adapters/grpc`, `adapters/nats`, and `adapters/officialsdk` MUST each be implemented as separate nested Go modules with their own `go.mod`.
- **FR-042**: A nested adapter module MAY depend on the root module, but the root module MUST NOT depend on any nested adapter module.
- **FR-043**: Published modules MUST NOT require `replace` directives to resolve adapter boundaries.
- **FR-044**: The project SHOULD provide a `go.work` file for local development across the root module and nested adapter modules. The `go.work` file MUST NOT be required by consumers of published modules.
- **FR-045**: Execution MUST proceed one task per iteration. An executor MUST complete exactly one task from the task list and then stop.
- **FR-046**: After each task the executor MUST provide a brief report covering the task identifier and outcome, the changes made, the tests and checks run with their results, and any deviation, open question, or risk.
- **FR-047**: After the report the executor MUST wait for an explicit user instruction and MUST NOT begin the next task, open a pull request, or merge on its own initiative.
- **FR-048**: Supported user instructions MUST include: rework the task, create a pull request targeting `dev`, and proceed to the next task.
- **FR-049**: A task that cannot be completed MUST be reported as blocked with the concrete blocker, and the executor MUST stop rather than substitute scope.
- **FR-050**: Task reports MUST be concise and free of boilerplate; restating the plan or the task description is not a report.

**Protocol Eras**

- **FR-051**: The SDK MUST implement the modern era (`2026-07-28`) as its primary and default protocol era, and MUST additionally support the legacy revision `2025-11-25` as a first-class mode that is explicitly selected and never inferred from observed traffic. No other legacy revision is supported: a peer offering any other handshake revision is rejected with a typed negotiation error listing the supported revisions.

**Legacy Era Interoperability**

- **FR-052**: In legacy mode the client MUST perform the `initialize` / `initialized` handshake and negotiate a mutually supported protocol revision before issuing any other request, then carry any session identifier the server issues on subsequent requests.
- **FR-053**: In legacy mode the server MUST accept the `initialize` handshake, negotiate a mutually supported protocol revision, MAY issue a session identifier, and MUST validate that identifier on subsequent requests of the same session.
- **FR-054**: The SDK MUST expose typed errors for era and version negotiation failure, including the cases where the two sides' supported revisions are disjoint and where a legacy peer offers a revision other than `2025-11-25`.
- **FR-055**: Modern-era behavior MUST NOT depend on legacy-era state. A modern connection MUST NOT require the handshake or a session identifier, and enabling legacy support MUST NOT alter modern-era interchange (FR-003, FR-004).
- **FR-056**: The boundary between the two eras MUST be recorded in a written decision record and reflected in this specification before implementation is merged.

**Observability**

- **FR-057**: The SDK MUST expose an injected logging contract in `core`, expressed in terms of the Go standard library's `log/slog`. The SDK MUST be silent by default — no log output at all unless the caller supplies a logger — and transports and middleware MUST emit diagnostics through this contract instead of writing to standard output or standard error directly.

**Command-Line Interface**

- **FR-058**: The CLI MUST write human-readable output to standard output by default and MUST support a `--json` mode that writes machine-readable output to standard output. Diagnostics MUST be written to standard error, never to standard output. Exit codes MUST be `0` for success, `1` for an operation or runtime failure, and `2` for a usage or configuration error.

**Non-Functional Requirements**

- **NFR-001**: Language version: Go 1.23 or later.
- **NFR-002**: The default import graph of `core`, `client`, `server`, transport interfaces, `middleware`, and `auth` MUST contain zero third-party modules.
- **NFR-003**: Public APIs MUST be concurrency-safe unless explicitly documented otherwise.
- **NFR-004**: All blocking public APIs MUST accept `context.Context`.
- **NFR-005**: Errors MUST be wrapped with context; core sentinel errors MUST be usable with `errors.Is`.
- **NFR-006**: The SDK MUST pass static analysis, the configured linter, and the race detector in CI.
- **NFR-007**: JSON Schema validation MUST have bounded depth, bounded subschema count, and a per-validation time budget.
- **NFR-008**: The published module zip MUST contain only the Go module's own sources, its top-level repository files, and the tracked specification set under `specs/`. It MUST NOT contain `.specify/`, `.opencode/`, `docs/`, or any other untracked spec artifact.
- **NFR-009**: A consumer that imports only `core`, `client`, `server`, `middleware`, `auth`, or transport interfaces MUST NOT receive gRPC, NATS, or official-SDK dependencies in its dependency manifest.
- **NFR-010**: The iteration protocol MUST apply uniformly to human and agent executors, and MUST NOT depend on tooling-specific behavior.
- **NFR-011**: The SDK MUST NOT write diagnostics to standard output, so the stdio transport's protocol channel is never corrupted; all diagnostics go through the injected logging contract (FR-057).

### Key Entities *(include if feature involves data)*

- **JSON-RPC Message**: The envelope carrying every exchange. Key attributes: protocol marker, method, correlation id, params, result or error, and notification form (no id).
- **Request Metadata (`_meta`)**: The per-request context that replaces connection state. Key attributes: protocol version, client capabilities, and any request-scoped extensions. Uniqueness rule: supplied fresh on every request; never inherited from a previous request.
- **Capability Set**: The declared features of a peer (server or client). Key attributes: which of tools, resources, prompts (server) and elicitation (client) are offered, with sub-capabilities.
- **Tool Definition**: A callable operation. Key attributes: unique name, description, input schema, optional output schema.
- **Resource Definition**: A readable data source. Key attributes: URI/URI template, name, description, media type.
- **Prompt Definition**: A reusable templated message. Key attributes: unique name, description, arguments.
- **Result Envelope**: The typed result of a request. Key attributes: `resultType` (`complete`, `input_required`), payload, and — for `input_required` — the requested inputs and opaque `requestState`.
- **Input Request / Input Response / Request State (MRTR)**: The three-part round trip. Key attributes: what the server needs, the client's supplied answers, and the opaque state enabling the server to resume. Lifecycle: request → `input_required` → client supplies inputs → retry → `complete`.
- **Session**: A client–server interaction context. Modern era: carries no protocol-level state; each request is self-contained. Legacy era: carries a session identifier established by the handshake and echoed on subsequent requests.
- **Protocol Era & Version Negotiation**: The revision governing an interchange. Key attributes: era (modern or legacy), the selected revision, the revisions supported on each side, and how the selection was made (`server/discover` for modern, the `initialize` handshake for legacy). Lifecycle: selected once per connection and, for modern, restated on every request in `_meta`.
- **Transport**: A bidirectional message channel. Key attributes: framing (newline-delimited, HTTP POST, SSE, adapter-specific), direction, and lifecycle.
- **Bearer Token / Authorization Resource**: The credential and the target it is scoped to. Key attributes: audience/resource, expiry, issuer, validation outcome.
- **Logging Contract**: The injected sink for SDK diagnostics. Key attributes: a standard-library `log/slog` logger supplied by the caller, silence by default, and ownership by the caller rather than the SDK.
- **Token Validator**: The contract that turns an inbound credential plus the endpoint's expected resource into a validation outcome (valid, or a typed failure reason). Implementations: the SDK's standard-library default validator, or an operator-supplied one.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A reference echo server and client exchange a valid `2026-07-28` `tools/call` request and response over Streamable HTTP and over stdio, verified by integration tests.
- **SC-002**: A module that imports only `core` reports zero third-party modules when its full module list is inspected.
- **SC-003**: The same is true for a module that imports only `server` and the stdio transport.
- **SC-004**: Adapter round-trip tests pass for at least three tool definitions, three resource definitions, three prompt definitions, and error conversion.
- **SC-005**: An MRTR flow with `input_required` completes end-to-end, including `inputResponses` and `requestState`.
- **SC-006**: An archive of any release tag lists no path under `.specify/`, `.opencode/`, or `docs/`, and no file under those paths is tracked at that tag; the tracked `specs/` tree is present in the archive.
- **SC-007**: OAuth 2.1 middleware rejects missing, malformed, wrong-audience, and expired tokens in integration tests, and the rejected token text never appears in the produced log or error.
- **SC-008**: A dependency-graph check fails CI if `core`, `client`, or `server` imports gRPC, NATS, or the official SDK.
- **SC-009**: Dependency-graph tests fail CI if the root module requires gRPC, NATS, or the official SDK, or if any nested-adapter dependency appears in a consumer module that imports only root-module packages.
- **SC-010**: Every recorded implementation task is accompanied by a report and a distinct user instruction authorizing the next step, visible in the issue or PR thread.
- **SC-011**: A developer can complete the server-only quickstart (register one tool, serve over stdio, receive a valid response) on the first attempt following only the project documentation.
- **SC-012**: An SDK client in legacy mode and an SDK server in legacy mode complete an `initialize` handshake, a version negotiation, and a `tools/call` round trip, verified by integration tests.
- **SC-013**: With legacy support enabled and with it disabled, the modern-era integration tests from SC-001 produce identical results, proving the two eras do not leak into one another.
- **SC-014**: CLI behavior is asserted in integration tests: a successful `discover` exits `0` and, in `--json` mode, emits parseable structured output on standard output; an unreachable server exits `1`; an invalid flag or malformed configuration exits `2`; and in every failure case standard output carries no partial structured output.
- **SC-015**: Registration validation is asserted in unit tests: a malformed name and a duplicate name each fail with a typed error, and the previously registered feature remains registered and unchanged afterwards.

## Assumptions

- **Consumer profile**: The primary consumers are Go developers integrating MCP into their own programs; they are comfortable with Go module tooling and the MCP specification. Documentation ships as Go doc comments plus small curated examples.
- **Protocol truth**: The MCP `2026-07-28` specification is authoritative for the modern era and the `2025-11-25` specification for the legacy era; both are externally fixed. Where a specification is silent or ambiguous the project records a decision record rather than inventing behavior.
- **Protocol eras**: The modern era (`2026-07-28`) remains the primary and default era and defines the stateless per-request model. Legacy-era support is first-class but explicitly selected, and never changes modern-era behavior (FR-051–FR-056). Only the `2025-11-25` revision is supported from the legacy era.
- **gRPC adapter**: The adapter transports JSON-RPC envelopes as opaque payloads because this preserves MCP semantics directly and avoids owning a wire contract that is not part of MCP. A project-owned protobuf schema would be a separate, later decision (FR-022).
- **NATS adapter default**: The NATS adapter carries JSON-RPC envelopes as payloads over request/reply subjects under a configurable subject prefix, correlating replies by the JSON-RPC id; MCP method semantics are preserved end-to-end.
- **CLI scope**: The first-release CLI is deliberately limited to configuration and diagnostics — `serve`, `discover`, `invoke` — rather than a full interactive inspector, and it follows the output and exit-code contract in FR-058 (FR-035).
- **Configuration**: Configuration is loaded from YAML and JSON, with command-line overrides taking precedence over file values.
- **Credentials**: stdio deployments obtain credentials from the environment; the SDK treats auth as an HTTP-transport concern and does not implement an authorization server.
- **Token validation**: The built-in validator uses only the Go standard library, fetches the issuer's published keys over HTTP, caches them, and re-fetches when it meets an unknown key id so that key rotation does not require a restart. Operators needing a different strategy — for example RFC 7662 introspection — supply their own validator through the pluggable contract (FR-025).
- **Observability**: Logging is the only observability contract in the first release. Metrics and distributed tracing are deferred and can be layered on later through the existing middleware hooks (FR-057).
- **Registration**: Names are validated against the MCP specification's rules for each feature and must be unique within a server; the SDK does not rewrite, normalize, or case-fold caller-supplied names (FR-013).
- **Environment**: CI runs on a platform supporting Go 1.23+, git, and the race detector; integration tests are runnable both locally and in CI without external services beyond a loopback listener (NATS/gRPC integration tests may be gated on service availability).
- **Existing project scaffolding**: `.specify/memory/constitution.md` already defines the binding principles this specification depends on (protocol fidelity, dependency minimalism, nested-module isolation, git and review discipline).

## Out of Scope for the Initial Release

- Full implementation of optional MCP extensions such as Tasks, Skills over MCP, or MCP Apps.
- A production-grade identity provider or authorization server. The `auth` module provides resource-server primitives and middleware, not a full OAuth authorization server.
- GUI tooling.
- A full interactive MCP inspector or session-browsing client.
- Performance benchmarking against other SDKs.
- A project-owned or generated protobuf schema for the gRPC adapter.
- Legacy protocol revisions other than `2025-11-25`.
- Metrics and distributed tracing; the first release ships the logging contract only.
