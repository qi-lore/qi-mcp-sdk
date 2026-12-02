---
description: "Task list for the independent Go MCP SDK (protocol 2026-07-28)"
---

# Tasks: Independent Go MCP SDK for Protocol 2026-07-28

**Feature**: `001-go-mcp-sdk`
**Input**: Design documents from `/specs/001-go-mcp-sdk/`
**Prerequisites**: [plan.md](./plan.md) (required), [spec.md](./spec.md) (required for user stories), [research.md](./research.md), [data-model.md](./data-model.md), `contracts/`, [quickstart.md](./quickstart.md)
**Progress reports**: [progress.md](./progress.md) — per-task execution reports (what changed, verification, judgement calls), moved out of the task lines below so this file stays a readable work queue. Task **state** remains the checkboxes here.

**Tests**: **REQUIRED, not optional.** FR-036 mandates unit tests for every package and integration tests for critical paths, and Constitution Principle II mandates test-first development: write the failing test, confirm it fails for the expected reason, then implement. Every implementation task below is preceded by the test task that drives it, as plan.md's G2 gate requires.

**Organization**: Tasks are grouped by user story so each story is independently implementable, testable, and deliverable. Story priorities come from spec.md (US1 and US2 are P1, US3–US5 are P2, US6 is P3).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with the other `[P]` tasks in the same phase — different files, no ordering dependency between them
- **[Story]**: maps the task to a user story (US1…US6). Setup, Foundational, and Polish tasks carry no story label
- Every task names an exact repository-relative file path

## Path Conventions

This is a **multi-module Go repository** (plan.md → "Project Structure"). Two path families appear:

- **Root module** `github.com/qi-lore/qi-mcp-sdk` — zero `require` directives — holds `core/`, `client/`, `server/`, `transport/`, `middleware/`, `auth/`, `internal/`. Each is a package directory with `.go` files and `_test.go` files beside them.
- **Nested modules** — each with its own `go.mod` — are `adapters/grpc/`, `adapters/nats/`, `adapters/officialsdk/`, `config/`, and `cmd/`.

Spec artifacts under `.specify/`, `.opencode/`, and `docs/` are deliberately untracked (R-002) and never appear in a published module zip. The specification set under `specs/` is tracked in git (FR-033, R-002), so it is reviewable as a diff and is carried in the module zip; it is not a task target either.

Every task states the binding constraint verbatim from a data-model.md validation rule (V1–V20) or a contract, so nothing important is left to implementation-time discretion.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Repository and toolchain scaffolding, and the three conformance verifications that MUST complete before the code depending on them is written.

- [x] T001 Create the root module manifest `go.mod` declaring `module github.com/qi-lore/qi-mcp-sdk` and `go 1.23` with **zero `require` directives** (FR-039, FR-040, NFR-001)
- [x] T002 Create the root package directories `core/`, `client/`, `server/`, `transport/`, `middleware/`, `auth/`, `internal/` and the nested module directories `adapters/grpc/`, `adapters/nats/`, `adapters/officialsdk/`, `config/`, `cmd/`, each root package carrying a `doc.go` package-comment stub (FR-031).
- [x] T003 [P] Add `go.work` naming every module **explicitly** — never `./...`, which would pick up unrelated directories — for local development only, and confirm it is not required by consumers (FR-044).
- [x] T004 [P] Add `.golangci.yml` enabling `go vet`, `staticcheck`, `gofmt`, `goimports`, and `errcheck` as the configured linter set (NFR-006)
- [x] T005 [P] Add `.github/workflows/ci.yml` running `go build ./...`, `go vet ./...`, the configured linter, and `go test -race ./...` on push and pull requests targeting `dev` and `main` (NFR-006, FR-038).
- [x] T006 [P] Add `.github/workflows/commit-conventions.yml` failing a pull request whose history is not Strictly Conventional Commits, single-line only, and whose base branch is not `dev` for a feature branch or `main` for the integration branch (FR-037, FR-038)
- [x] T007 Verify the JSON-RPC codes for unsupported-version and negotiation failure against the authoritative MCP `2026-07-28` revision and record the result in `specs/001-go-mcp-sdk/contracts/wire-protocol.md`, correcting `-32001`/`-32002` in place if the revision pins different values (G3, FR-005, FR-054; blocks T015 and T050)
- [x] T008 Verify the `server/discover` member names `supportedProtocolVersions`, `serverInfo`, and `instructions` against the authoritative MCP `2026-07-28` revision and record the result in `specs/001-go-mcp-sdk/contracts/wire-protocol.md`, correcting the names in place if they differ (G3, FR-004, FR-014; blocks T048 and T060)
- [x] T009 [P] Verify the HTTP status used for method-not-found (`404` asserted) against the MCP `2026-07-28` HTTP binding and record the result in `specs/001-go-mcp-sdk/contracts/transport.md`, correcting it in place if it differs (G3, FR-018, FR-021; blocks T037 and T053)
- [x] T010 [P] Confirm the FR-056 era decision record exists at `docs/decisions/0001-protocol-eras.md` and that spec.md's era boundary (FR-051–FR-056) matches it, before any era code is written (FR-056, Principle III; blocks T090 and T093)
- [x] T011 [P] Confirm `.gitignore` lists `specs/`, `.specify/`, `.opencode/`, and `docs/`, and add `.github/workflows/artifact-scope.yml` failing the build if any file under those four paths is tracked at the revision (FR-033, NFR-008, SC-006) — *superseded 2026-12-02 (branch `chore/track-specs`): `specs/` is now tracked, so the gate, the Makefile target, and `.gitignore` cover the remaining three paths only*

**Checkpoint**: toolchain scaffolding in place; the three provisional wire constants are either confirmed or corrected; era and artifact boundaries are recorded.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: the `core` contract every other package programs against, plus the two root-module transports and the middleware chain that US1, US2, US5, and US6 all consume.

**⚠️ CRITICAL**: no user story work can begin until this phase is complete.

### `core` — JSON-RPC envelope

- [x] T012 [P] Write failing unit tests in `core/codec_test.go`: `Encode`/`Decode` round-trip for request/response/notification; "`jsonrpc` MUST be `\"2.0\"`"; "`Response` carries exactly one of `result`/`error`" (V1, V2); a notification carries no `id`; a malformed body is rejected rather than decoded (FR-001, FR-018).
- [x] T013 Implement `core/codec.go`: the `Request`, `Response`, `Error`, and `Notification` types, the `ID` alias, `Encode(v any) ([]byte, error)`, and `Decode(frame []byte) (any, error)` returning `any` holding `*Request` or `*Response` (FR-001, V1, V2). `Encode` is validating and never normalises: it reports an error and returns no frame bytes for an envelope whose `jsonrpc` is not `"2.0"`, or for a `Response` carrying both or neither of `result`/`error` (decision 0002, `docs/decisions/0002-codec-validation.md`)
- [x] T014 [P] Write failing unit tests in `core/errors_test.go`: each sentinel is matchable with `errors.Is` through a `%w` wrap, each typed error with `errors.As`, and no `Error()` string embeds credential material (FR-018, FR-054, NFR-005).
- [x] T015 Implement `core/errors.go`: sentinels `ErrTransport`, `ErrValidation`, `ErrAuth`, `ErrRegistration`, `ErrMethodNotFound`; codes `CodeParseError` = `-32700`, `CodeInvalidRequest` = `-32600`, `CodeMethodNotFound` = `-32601`, `CodeInvalidParams` = `-32602`, `CodeInternalError` = `-32603`, plus `CodeUnsupportedVersion` and `CodeNegotiationFailure` at the values confirmed by T007; typed `UnsupportedProtocolVersionError{Requested, Supported}`, `NegotiationError{Era, Local, Remote}`, `RegistrationError{Kind, Name, Reason}`, `AuthError{Reason}` (FR-005, FR-054, FR-018, R-018).
- [x] T016 [P] Write failing unit tests in `core/era_test.go`: the zero value of `Era` is the modern era; `SupportedVersions(EraModern)` returns exactly `{ProtocolVersionModern}`; `SupportedVersions(EraLegacy)` returns exactly `{ProtocolVersionLegacy}`; `Era` is never inferred from traffic (FR-005, FR-051, V12, V13).
- [x] T017 Implement `core/era.go`: `Era` with `EraModern` as the zero value and `EraLegacy`, the `String()` method returning `"modern"`/`"legacy"`, the constants `ProtocolVersionModern` = `"2026-07-28"` and `ProtocolVersionLegacy` = `"2025-11-25"`, `SupportedVersions(era Era) []string`, and the `VersionNegotiation` record (FR-005, FR-051).

### `core` — request metadata, capabilities, results, MRTR

- [x] T018 [P] Write failing unit tests in `core/meta_test.go`: both `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities` are required, and a request missing either is rejected with a validation error carrying `CodeInvalidParams` (V3); metadata is never inherited from a prior request (V4) (FR-002, FR-003).
- [x] T019 Implement `core/meta.go`: the `MetaKeyProtocolVersion` and `MetaKeyClientCapabilities` constants, the `RequestMeta` type, and the missing-key validation path returning an error matchable with `errors.Is(err, ErrValidation)` (FR-002, FR-003, V3, V4).
- [x] T020 [P] Write failing unit tests in `core/capabilities_test.go`: capability objects round-trip; an absent member means the feature is not offered; sub-capability flags `listChanged` and `subscribe` are additive (FR-014, V5).
- [x] T021 Implement `core/capabilities.go`: `Implementation`, `ElicitationCapability`, `ClientCapabilities`, `ToolsCapability`, `ResourcesCapability`, `PromptsCapability`, `ServerCapabilities` (FR-014).
- [x] T022 [P] Write failing unit tests in `core/result_test.go`: an absent `resultType` decodes to `"complete"` and is never an error (V9); `input_required` with an empty `inputRequests` is rejected (V9) (FR-006).
- [x] T023 Implement `core/result.go`: `ResultType`, `ResultComplete` = `"complete"`, `ResultInputRequired` = `"input_required"`, and `ResultEnvelope` with the absent-means-complete decode rule (FR-006, V9).
- [x] T024 [P] Write failing unit tests in `core/mrtr_test.go`: each `inputResponse.id` must match an `inputRequest.id` (V10); `requestState` round-trips byte-for-byte and is never interpreted or mutated (V10) (FR-007).
- [x] T025 Implement `core/mrtr.go`: `InputRequest`, `InputResponse`, and the opaque byte-preserving `RequestState` (FR-007, V10).

### `core` — shared interfaces, schema validator, handler payloads

- [x] T026 [P] Write failing unit tests in `core/interfaces_test.go`: compile-time conformance for `Transport`, `Handler`, `Hook`, `TokenSource`, `TokenValidator`, and `Logger`; `SlogLogger` emits nothing when the wrapped logger is disabled, so the SDK is silent by default (R-003, FR-057, V19).
- [x] T027 Implement `core/interfaces.go`: the `Transport` interface (`Send(ctx, frame []byte) error`, `Receive(ctx) ([]byte, error)`, `Close() error`), `Handler`, `Hook` (`Intercept(next Handler) Handler`), `TokenSource`, `TokenValidator`, `Logger` (`Enabled`, `Log`), and `SlogLogger(*slog.Logger) Logger`, with `context.Context` as the first parameter of every blocking method (FR-019, FR-024, FR-025, FR-057, NFR-004, R-003).
- [x] T028 [P] Write failing unit tests in `core/schema_test.go`: the R-007 keyword subset validates correctly, unknown keywords are ignored rather than rejected, local `$ref` into `$defs` resolves with cycle detection, external `$ref` is disabled by default, and the depth, subschema-count, pattern-count, and per-validation-deadline budgets are each enforced on a crafted document (FR-008, NFR-007, V15).
- [x] T029 Implement `core/schema.go`: `ValidateSchema(ctx context.Context, schema, value json.RawMessage) error` returning an error matchable with `errors.Is(err, ErrValidation)`, plus the `JSONSchema` type holding `Raw json.RawMessage` with `MarshalJSON`/`UnmarshalJSON` that keep the document verbatim (FR-008, NFR-007, V15).
- [x] T030 [P] Write failing unit tests in `core/payload_test.go`: `ToolCall`/`ToolResult`/`ContentBlock`/`ResourceRead`/`PromptGet` JSON shapes match data-model.md §6b; `TextContent` produces `{"type":"text","text":...}`; a `ToolResult` carries at least one content block (FR-013, FR-015)
- [x] T031 Implement `core/payload.go`: `ToolCall`, `ToolResult`, `ContentBlock`, `TextContent(text string) ContentBlock`, `ResourceRead`, `PromptGet` (FR-013, FR-015)

### `transport` — stdio, SSE, Streamable HTTP

- [x] T032 [P] Write failing unit tests in `transport/stdio_test.go`: one JSON-RPC frame per newline-terminated line; a malformed line yields `-32700` and the read loop continues; a line exceeding the maximum is rejected without tearing down the loop; concurrent `Send` calls cannot interleave bytes within a line; EOF surfaces as an error matchable with `errors.Is(err, core.ErrTransport)` rather than a panic (FR-020, V20, R-005)
- [x] T033 Implement `transport/stdio.go`: `Stdio(r io.Reader, w io.Writer, opts ...StdioOption) core.Transport` and `WithMaxLineBytes(n int) StdioOption` with a default of 4 MiB, writing nothing other than protocol frames to the writer (FR-020, FR-019, R-005)
- [x] T034 [P] Write failing unit tests in `transport/sse_test.go`: the reader parses `event`/`data`/`id`/`retry`, joins multi-line `data` with newlines, ignores `:` comment lines, discards an incomplete final event at EOF, and enforces the maximum event size; the writer emits well-formed events and serializes concurrent emissions (R-006, V20)
- [x] T035 Implement `transport/sse.go`: the bounded hand-written SSE reader and writer over `bufio`, with a default 4 MiB per-event bound and a typed error on overflow (R-006, FR-021)
- [x] T036 [P] Write failing unit tests in `transport/http_test.go`: a single endpoint accepting HTTP `POST`; `Accept: application/json, text/event-stream` negotiation; a single response as a JSON body and multi-part or server-initiated traffic as SSE; a notification POST answered `202 Accepted` with an empty body; each JSON-RPC error code returned with the HTTP status fixed in wire-protocol.md §6.1 — including the T009-confirmed status for `-32601`; `WithMaxBodyBytes` enforced (FR-021, FR-018, V20, R-005)
- [x] T037 Implement `transport/http.go`: `HTTPHandler(h core.Handler, opts ...HTTPOption) http.Handler` and `WithMaxBodyBytes(n int64) HTTPOption`, dispatching to a `core.Handler` without importing `server` (FR-021, FR-018)
- [x] T038 [P] Write failing unit tests in `transport/httpdial_test.go`: `StreamableHTTPDial` sends the `Accept` header, parses a JSON body and an SSE body, sets no session-identifier header in modern mode, and honours `WithHTTPClient` (FR-010, FR-021, R-005)
- [x] T039 Implement `transport/httpdial.go`: `StreamableHTTPDial(endpoint string, opts ...HTTPDialOption) (core.Transport, error)` and `WithHTTPClient(c *http.Client) HTTPDialOption`, streaming rather than fully buffering where the binding permits (FR-010, FR-021, R-016)

### `middleware` and cross-cutting bounds

- [x] T040 [P] Write failing unit tests in `middleware/chain_test.go`: request hooks run outermost-first and response hooks in reverse; an empty chain is a pass-through; a hook that returns an error short-circuits before the handler; a panic in a downstream handler becomes an error instead of propagating; no hook mutates request `_meta` (FR-017, FR-024, V18, R-009)
- [x] T041 Implement `middleware/chain.go`: `Chain(hooks ...core.Hook) core.Hook`, `Recovery() core.Hook`, and `Logging(l core.Logger) core.Hook`, where `Logging` writes only through the injected logger and never to standard output or standard error (FR-017, FR-024, FR-057, R-009)
- [x] T042 [P] Write `transport/leak_test.go`: a goroutine-leak test asserting each transport releases every goroutine it owns on `Close` and on context cancellation, and that `Close` is idempotent and does not block (R-016, R-017, V20)

**Checkpoint**: `core`, `transport`, and the middleware chain compile and pass their tests; no user story depends on more than this.

---

## Phase 3: User Story 1 — Server-only Go developer (Priority: P1) 🎯 MVP

**Goal**: register tools, resources, and prompts, expose them over stdio or Streamable HTTP, and ship without importing the official SDK or any community SDK.

**Independent Test**: build a server with one registered tool, expose it over stdio, send hand-written `tools/call` and `tools/list` requests, and assert the responses are valid `2026-07-28` JSON-RPC results — with no client module involved.

### Tests and implementation for User Story 1

- [x] T043 [P] [US1] Write failing unit tests in `server/register_test.go`: a name violating the MCP tool/prompt name rules fails with `*core.RegistrationError` whose `Reason` is `"invalid name"`; a duplicate fails with `Reason` `"duplicate name"`; for a resource "exactly one of `uri` / `uriTemplate`" must be set and uniqueness is keyed by the URI, not by `name`; in every failure case the previously registered feature remains registered and unchanged (FR-013, V6, V7, V8, SC-015)
- [x] T044 [US1] Implement `server/server.go` and `server/register.go`: `Server`, `New(opts ...Option) *Server`, the options `WithEra`, `WithHooks`, `WithLogger`, `WithImplementation`, and `RegisterTool`/`RegisterResource`/`RegisterPrompt`, enforcing the MCP name rules per feature plus uniqueness and never rewriting, normalizing, or case-folding a caller-supplied name (FR-013, FR-014)
- [x] T045 [P] [US1] Write failing unit tests in `server/dispatch_test.go`: `tools/list`, `tools/call`, `resources/list`, `resources/read`, `prompts/list`, and `prompts/get` each route to their registered handler and return a typed result; a call to a feature the server does not offer yields `-32601` (FR-015, V5). **Scope (user-approved, 2026-12-02):** the dispatch router's unserved-method default only; the capability-gating half of V5 is T048/T049 — see the "Phase 3 `-32601` scope decision" under Dependencies & Execution Order.
- [x] T046 [US1] Implement `server/dispatch.go`: routing and dispatch for the six methods, converting a handler's non-nil error into a JSON-RPC error response (FR-015, V5)
- [ ] T047 [P] [US1] Write failing unit tests in `server/discover_test.go`: `server/discover` advertises capabilities derived from the current registrations, plus the T008-confirmed member names for the supported revision set and server identity, plus the required cache members `ttlMs`/`cacheScope`, with no prior `initialize` exchange (FR-004, FR-014)
- [ ] T048 [US1] Implement `server/discover.go`: `Capabilities() core.ServerCapabilities` derived from registrations, and the `server/discover` handler (FR-004, FR-014)
- [ ] T049 [P] [US1] Write failing unit tests in `server/validate_test.go`: a body that is not valid JSON yields `-32700`; a structurally invalid envelope yields `-32600`; a request missing either required `_meta` key yields `-32602`; an unknown or unadvertised method yields `-32601`; an unexpected handler failure yields `-32603`; a `_meta` protocol version that is not supported yields `CodeUnsupportedVersion` with `data.requested` and `data.supported`; and none of these is ever dispatched (FR-002, FR-005, FR-018, V1, V3). **Owns (user-approved, 2026-12-02):** the V5 capability-gating half (a feature the server does not offer → `-32601`), with T048 — see the "Phase 3 `-32601` scope decision" under Dependencies & Execution Order.
- [ ] T050 [US1] Implement `server/validate.go`: malformed-request rejection with the correct JSON-RPC code, the required-`_meta` check before dispatch, and the unsupported-version answer carrying `requested` and `supported` (FR-002, FR-005, FR-018)
- [ ] T051 [US1] Implement `server/serve.go`: `Handle(ctx context.Context, req *core.Request) (*core.Response, error)` satisfying `core.Handler`, and `Serve(ctx context.Context, t core.Transport) error` running the middleware chain from `WithHooks` on each request (FR-015, FR-016, FR-017)
- [ ] T052 [P] [US1] Write the SC-011/SC-001 server-half integration test in `server/integration_test.go`: one registered tool served over `transport.Stdio`, driven by hand-written `tools/list` and `tools/call` frames, asserting valid `2026-07-28` JSON-RPC results (SC-011, SC-001, US1 Independent Test)
- [ ] T053 [P] [US1] Write the Streamable HTTP server integration test in `server/http_integration_test.go`: the same server served through `transport.HTTPHandler` over `net/http/httptest`, asserting a JSON response body, an SSE response body, and the full error-status table from wire-protocol.md §6.1 (FR-021, FR-018, SC-001)
- [ ] T054 [P] [US1] Write the NFR-011/FR-057 test in `server/logging_test.go`: with no logger configured the server and its transports emit nothing at all, and with a logger configured nothing is written to standard output, so a stdio session's protocol channel stays clean (NFR-011, FR-057)

**Checkpoint**: User Story 1 works end to end on its own — a dependency-free server answering hand-written modern-era requests over stdio and over HTTP.

---

## Phase 4: User Story 2 — Client-only Go developer (Priority: P1)

**Goal**: connect over Streamable HTTP or stdio and call tools, read resources, fetch prompts, and complete MRTR flows without writing protocol plumbing.

**Independent Test**: point the client at a stub `core.Transport` server, exercise each typed operation, and assert outgoing requests carry the required `_meta` and inbound responses decode into typed results — with no server module involved.

### Tests and implementation for User Story 2

- [ ] T055 [P] [US2] Write failing unit tests in `client/session_test.go`: `New(t core.Transport, opts ...Option)` accepts every option (`WithEra`, `WithClientCapabilities`, `WithHooks`, `WithLogger`, `WithTokenSource`, `WithResource`), the default era is modern, no handshake is performed in modern mode, and `Close` is idempotent (FR-009, FR-010, FR-012)
- [ ] T056 [US2] Implement `client/session.go`: `Session`, `New`, the `Option` type and every option setter from contracts/core-api.md (FR-009, FR-010, FR-011, FR-012)
- [ ] T057 [P] [US2] Write failing unit tests in `client/meta_test.go`: every outgoing request carries fresh `_meta` containing both required keys, and no request ever reuses a previous request's `_meta` (FR-002, FR-003, V3, V4)
- [ ] T058 [US2] Implement `client/dispatch.go`: the request-correlation loop (one goroutine reading `Receive`, an in-flight id-to-channel map, a reply for an unknown id handled deterministically) and `_meta` injection on every send, with no mutable protocol context shared between concurrent in-flight requests (FR-002, FR-003, V4; edge cases "concurrent requests" and "duplicate/serializing request id")
- [ ] T059 [P] [US2] Write failing unit tests in `client/ops_test.go`: `Discover`, `ToolsList`, `ToolsCall`, `ResourcesList`, `ResourcesRead`, `PromptsList`, and `PromptsGet` each send the correct method and decode into the typed params/result types, with `DiscoverResult` carrying `SupportedVersions`, `Capabilities`, `ServerInfo`, `Instructions`, and the cache members `ttlMs`/`cacheScope` (FR-009)
- [ ] T060 [US2] Implement `client/ops.go`: the seven typed operation methods and their params/result types (FR-009)
- [ ] T061 [P] [US2] Write failing unit tests in `client/notify_test.go`: `OnNotification(method, h)` dispatches by method, the returned function unregisters, and an inbound notification is never answered (FR-009)
- [ ] T062 [US2] Implement `client/notify.go`: `NotificationHandler`, `OnNotification`, and notification routing, safe to call concurrently (FR-009)
- [ ] T063 [P] [US2] Write failing unit tests in `client/mrtr_test.go`: `Session.Call` loops while the result is `input_required`, matches each `inputResponse` to an `inputRequest` by id, echoes `requestState` verbatim on a **new** request id, and a resolver error abandons the flow without corrupting a later request (FR-007, V9, V10, SC-005, wire-protocol.md §5)
- [ ] T064 [US2] Implement `client/mrtr.go`: the `InputResolver` interface and `Session.Call` performing the MRTR loop (FR-007, SC-005)
- [ ] T065 [P] [US2] Write failing unit tests in `client/result_test.go`: a result with an absent `resultType` is reported as `core.ResultComplete` and not as an error (FR-006); an inbound `UnsupportedProtocolVersionError` is surfaced with `Requested` and `Supported` intact (FR-005, US2 acceptance scenarios 2 and 4)
- [ ] T066 [US2] Implement `client/result.go`: result decoding including the absent-means-complete rule, and typed-error surfacing for version and negotiation failures (FR-006, FR-005)
- [ ] T067 [P] [US2] Write failing unit tests in `client/token_test.go`: `WithTokenSource` supplies a credential for HTTP transport requests via the injected `core.TokenSource`, `WithResource` sets the RFC 8707 resource passed to it, and a stdio session requires no HTTP auth (FR-011, FR-026)
- [ ] T068 [US2] Implement `client/token.go`: wiring `WithTokenSource` and `WithResource` into the outbound HTTP request path using only the injected `core.TokenSource` (FR-011, FR-026)
- [ ] T069 [P] [US2] Write the US2 integration test in `client/integration_test.go` against a **stub** `core.Transport` server: exercise each typed operation and assert required `_meta` on the wire and typed decoding of every response, including an MRTR round trip (SC-005, US2 Independent Test)

**Checkpoint**: User Stories 1 and 2 both work independently — a real server, a real client, and an MRTR flow, each testable without the other.

---

## Phase 5: User Story 3 — Platform integrator using optional transports (Priority: P2)

**Goal**: gRPC and NATS adapters in their own nested modules, usable in existing event-driven or RPC architectures, without forcing those dependencies on server-only or client-only users.

**Independent Test**: build a binary that imports only `server` plus stdio, run dependency analysis, and assert the module graph contains no gRPC or NATS dependency; then build a NATS adapter binary and assert a round-tripped request preserves JSON-RPC and MCP semantics.

### Dependency-graph enforcement

- [ ] T070 [P] [US3] Write `internal/depcheck/depcheck_test.go`: build temporary consumer modules and run `go list -m all` there with `GOWORK=off`, asserting a `core`-only consumer reports the root module and nothing else (SC-002) and that a `server`+stdio consumer reports the same (SC-003) (FR-032, NFR-002, R-015)
- [ ] T071 [US3] Add `.github/workflows/dependency-graph.yml` running the `go list -deps` assertions that `core`, `client`, and `server` never pull gRPC, NATS, or the official SDK, failing the build on violation (SC-008, FR-029, FR-032, FR-040)
- [ ] T072 [US3] Extend `internal/depcheck/manifest_test.go`: assert the root `go.mod` has zero `require` directives (FR-040, NFR-002), that no published module contains a `replace` directive (FR-043), that no nested-adapter dependency appears in a consumer of root-module packages (SC-009, NFR-009), and that a nested adapter may depend on the root module while the root never depends on an adapter (FR-042)

### NATS adapter (`adapters/nats`)

- [ ] T073 [US3] Create the nested module `adapters/nats/go.mod` for `github.com/qi-lore/qi-mcp-sdk/adapters/nats` requiring `github.com/nats-io/nats.go`, with no `replace` directive, and add `use ./adapters/nats` to `go.work` (FR-023, FR-041, FR-042, FR-043, FR-044)
- [ ] T074 [P] [US3] Write failing unit tests in `adapters/nats/nats_test.go`: requests publish to `<prefix>.<method>` over NATS request/reply, notifications publish to `<prefix>.notification.<method>`, replies are correlated by the JSON-RPC `id`, and the payload is the JSON-RPC envelope verbatim (R-013, FR-023)
- [ ] T075 [US3] Implement `adapters/nats/nats.go`: the adapter as a `core.Transport` with a configurable subject prefix and URL (FR-023, R-013)
- [ ] T076 [P] [US3] Write the NATS round-trip integration test in `adapters/nats/integration_test.go`: a request published and replied to preserves the JSON-RPC message and MCP semantics (US3 acceptance scenario 2, SC-009)

### gRPC adapter (`adapters/grpc`)

- [ ] T077 [US3] Create the nested module `adapters/grpc/go.mod` for `github.com/qi-lore/qi-mcp-sdk/adapters/grpc` requiring `google.golang.org/grpc`, with no `replace` directive and no generated protobuf, and add `use ./adapters/grpc` to `go.work` (FR-022, FR-041, FR-043, FR-044)
- [ ] T078 [P] [US3] Write failing unit tests in `adapters/grpc/grpc_test.go`: a custom `grpc.Codec` handling `[]byte` carries each JSON-RPC envelope as opaque bytes; the unary method `Call` carries one request and one response; the server-streaming method `Stream` carries notifications and multi-part traffic; the documented versioned service path hosts both (R-012, FR-022)
- [ ] T079 [US3] Implement `adapters/grpc/grpc.go`: the adapter as a `core.Transport` over the raw `[]byte` codec and the documented method set, owning no `.proto` file (FR-022, R-012)
- [ ] T080 [P] [US3] Write the gRPC round-trip integration test in `adapters/grpc/integration_test.go`: a request round-trips through the adapter with the JSON-RPC message and MCP semantics preserved (US3 acceptance scenario 3)

**Checkpoint**: optional transports work and are provably absent from the dependency graph of a `core`-only or `server`+stdio consumer.

---

## Phase 6: User Story 4 — Developer migrating from the official SDK (Priority: P2)

**Goal**: bridge tools, resources, prompts, capabilities, implementation metadata, and errors between this SDK and `github.com/modelcontextprotocol/go-sdk/mcp` without rewriting an existing integration.

**Independent Test**: convert representative official-SDK definitions in both directions and assert the observable fields and error codes survive the round trip.

### Tests and implementation for User Story 4

- [ ] T081 [US4] Create the nested module `adapters/officialsdk/go.mod` for `github.com/qi-lore/qi-mcp-sdk/adapters/officialsdk`, pinning one **exact** official-SDK version and documenting the supported range, with no `replace` directive, and add `use ./adapters/officialsdk` to `go.work` (R-014, FR-028, FR-041, FR-044)
- [ ] T082 [P] [US4] Write failing round-trip tests in `adapters/officialsdk/roundtrip_test.go`: a tool definition preserves name, description, input schema, and output schema where present (US4 scenario 1); each conversion returning to its origin yields an equivalent definition (US4 scenario 3); a field the other SDK cannot express is reported as a named lossy case rather than silently dropped (FR-028, FR-030)
- [ ] T083 [P] [US4] Implement tool conversion in `adapters/officialsdk/tools.go`, in both directions (FR-028)
- [ ] T084 [P] [US4] Implement resource conversion in `adapters/officialsdk/resources.go`, in both directions, preserving URI/URI template, name, description, and media type (FR-028)
- [ ] T085 [P] [US4] Implement prompt conversion in `adapters/officialsdk/prompts.go`, in both directions, preserving name, description, and arguments (FR-028)
- [ ] T086 [P] [US4] Implement capability and implementation-metadata conversion in `adapters/officialsdk/capabilities.go`, in both directions (FR-028)
- [ ] T087 [US4] Implement error conversion in `adapters/officialsdk/errors.go`, preserving the error code and message in both directions (FR-028, US4 scenario 2)
- [ ] T088 [US4] Extend `adapters/officialsdk/roundtrip_test.go` to the SC-004 bar: at least three tool definitions, three resource definitions, three prompt definitions, and error conversion, all round-tripping in both directions (SC-004, FR-030)

**Checkpoint**: an official-SDK user can migrate incrementally, with every lossy conversion named rather than silent.

---

## Phase 7: User Story 5 — Legacy-era interoperability (Priority: P2)

**Goal**: a developer interoperating with an existing MCP deployment on the legacy era selects legacy mode explicitly and gets the `initialize` handshake, version negotiation, and session-identifier handling without leaving the SDK.

**Independent Test**: start an SDK server in legacy mode, drive it with an SDK client in legacy mode through `initialize`, `initialized`, and `tools/call`, and assert the handshake, negotiated revision, and session identifier behave correctly; then assert the same server with legacy mode disabled rejects the handshake.

### Server side

- [ ] T089 [P] [US5] Write failing unit tests in `server/legacy_test.go`: an `initialize` proposing `2025-11-25` succeeds and negotiates that revision; any other proposed revision yields `*core.NegotiationError` listing `["2025-11-25"]` and is answered with `CodeNegotiationFailure`; disjoint supported sets surface a typed negotiation error listing **both** sets; a legacy peer is never silently downgraded and no revision is ever guessed (FR-051, FR-053, FR-054, V12, V13, V14, SC-012, wire-protocol.md §7.2)
- [ ] T090 [US5] Implement `server/legacy.go`: the server-side `initialize`/`initialized` handshake, revision negotiation limited to `2025-11-25`, session-identifier issue, and validation of that identifier on subsequent requests of the same session (FR-052, FR-053, V11)
- [ ] T091 [US5] Implement the disabled-legacy path in `server/legacy.go`: with legacy mode off, an inbound `initialize` is rejected with a typed error and the server does not pretend to negotiate (US5 acceptance scenario 4, FR-051)
- [ ] T092 [US5] Implement the era-boundary rejection in `server/legacy.go`: a legacy session identifier presented on a modern request, or a modern `_meta`-only request arriving in legacy mode, is rejected deterministically with a `*core.NegotiationError` naming the offending era rather than being half-honored (FR-051, FR-055, V11; edge case "era boundary violation")

### Client side

- [ ] T093 [P] [US5] Write failing unit tests in `client/legacy_test.go`: `client.WithEra(core.EraLegacy)` performs `initialize` then `initialized` on first use and issues no other request before `initialized` completes; the session identifier the server issues is carried on every subsequent request; a disjoint supported set surfaces a typed negotiation error (FR-052, FR-054, SC-012)
- [ ] T094 [US5] Implement `client/legacy.go`: the client handshake, negotiated-revision storage, and session-identifier carriage on subsequent requests (FR-052)
- [ ] T095 [US5] Enforce era isolation in `client/session.go` and `server/serve.go`: a modern session never carries a session identifier and never consults legacy handshake state, and enabling legacy support changes no modern interchange (FR-003, FR-055, V11)

### Integration and regression

- [ ] T096 [P] [US5] Write the SC-012 integration test in `server/legacy_integration_test.go`: an SDK legacy client and an SDK legacy server complete `initialize`, a revision negotiation, and a `tools/call` round trip using legacy-era message shapes (SC-012, US5 acceptance scenario 3)
- [ ] T097 [P] [US5] Write the SC-013 regression test in `server/modern_isolation_test.go`: run the modern-era integration suite from T052 and T053 twice — once with legacy support enabled and once with it disabled — and assert byte-identical results (FR-055, SC-013)
- [ ] T098 [US5] Extend `client/legacy_test.go` with the legacy handshake-failure test: a peer that rejects `initialize` or proposes a revision the local side does not support produces a typed negotiation error, and the connection is never silently downgraded to modern or retried as modern (FR-054; edge case "legacy handshake failure")

**Checkpoint**: both eras work from the same SDK and the same types, and the modern path is provably untouched by legacy support.

---

## Phase 8: User Story 6 — Operator securing an HTTP deployment (Priority: P3)

**Goal**: protect Streamable HTTP endpoints with OAuth 2.1 resource-server primitives and middleware instead of building authorization from scratch.

**Independent Test**: enable auth middleware on a test endpoint and assert that missing, malformed, wrong-audience, and expired tokens are rejected before MCP dispatch while a valid token proceeds.

### Tests and implementation for User Story 6

- [ ] T099 [P] [US6] Write failing unit tests in `auth/validator_test.go`: every option from contracts/core-api.md is settable (`WithIssuer`, `WithAudience`, `WithResource`, `WithClockSkew`, `WithHTTPClient`, `WithKeyCacheTTL`, `WithAlgorithms`); the default algorithm allowlist is `RS256/384/512`, `PS256/384/512`, `ES256/384/512`, `EdDSA`; and any algorithm outside the configured set — **including `none`** — is rejected (FR-025, R-008, V17)
- [ ] T100 [US6] Implement `auth/validator.go`: `DefaultValidator(opts ...Option) (core.TokenValidator, error)` and its option set, verifying a compact JWS/JWT against the issuer's published keys fetched over HTTP, cached with a bounded TTL, and re-fetched **once** on an unknown `kid` so rotation needs no restart (FR-025, R-008)
- [ ] T101 [P] [US6] Write failing unit tests in `auth/validate_test.go`: an expired token, a not-yet-valid token, a wrong issuer, a wrong audience, an unknown issuer, a token whose `kid` is absent from the published keys (causing exactly one refresh, then a typed rejection if still unknown), and a token whose RFC 8707 `resource` does not match the endpoint are each rejected with an `*AuthError` whose `Reason` is set and whose message contains **no** token material (FR-025, FR-027, V16, SC-007)
- [ ] T102 [US6] Implement `auth/validate.go`: the claim checks (`iss`, `aud`/`azp`, `exp`, `nbf`, with the configured clock skew, default one minute) and RFC 8707 `resource` matching against the endpoint's canonical resource (FR-025)
- [ ] T103 [P] [US6] Write failing unit tests in `middleware/auth_test.go`: `middleware.Auth` rejects before dispatch with a typed error plus the appropriate HTTP status, and the token value appears in neither the returned error nor any record passed to the injected logger (FR-024, FR-027, SC-007)
- [ ] T104 [US6] Implement `middleware/auth.go`: `Auth(v core.TokenValidator, resource string) core.Hook`, short-circuiting before the handler and redacting the credential (FR-024, FR-025, FR-027)
- [ ] T105 [P] [US6] Write failing unit tests in `auth/tokensource_test.go`: the outbound `TokenSource` implementations supply a credential for HTTP transports and are safe for concurrent use, and a stdio deployment obtains credentials from the environment without requiring HTTP auth (FR-011, FR-026)
- [ ] T106 [US6] Implement `auth/tokensource.go`: the outbound `core.TokenSource` implementations (FR-011, FR-026)
- [ ] T107 [US6] Write the SC-007 integration test in `middleware/auth_integration_test.go`: with `middleware.Auth` enabled on an `httptest` endpoint, a request with no token, a malformed token, a wrong-audience token, and an expired token are each rejected **before** MCP dispatch, a valid token proceeds, and the token text appears in no produced log or error (SC-007, FR-027, US6 Independent Test)

**Checkpoint**: an HTTP deployment can be secured with the default validator or an operator-supplied `core.TokenValidator`, and no failure path leaks the credential.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: the configuration and CLI surfaces (FR-034, FR-035, FR-058), plus the verification passes that span every story.

### Configuration (`config` nested module)

- [ ] T108 Create the nested module `config/go.mod` for `github.com/qi-lore/qi-mcp-sdk/config`, requiring `gopkg.in/yaml.v3` as the only newly proposed dependency, confined to this module, and add `use ./config` to `go.work` (FR-034, R-011, FR-041, FR-044)
- [ ] T109 [P] Write failing unit tests in `config/config_test.go`: YAML and JSON are both accepted, the format is selected by file extension (`.yaml`, `.yml`, `.json`) and by content sniffing when the extension is inconclusive, and precedence is exactly flags > environment > file > defaults with `QI_MCP_`-prefixed environment variables (FR-034, R-011, cli.md §4)
- [ ] T110 Implement `config/config.go`: `Load` parsing YAML and JSON and resolving the precedence order (FR-034, R-011)
- [ ] T111 Implement the configuration types in the root module at `internal/config/types.go`, decoded from JSON there, so the root module never imports a YAML parser (FR-034, cli.md §4, FR-040)

### CLI (`cmd` nested module)

- [ ] T112 Create the nested module `cmd/go.mod` for `github.com/qi-lore/qi-mcp-sdk/cmd` and the binary entry point `cmd/main.go`, and add `use ./cmd` to `go.work` (FR-035, FR-044, FR-058)
- [ ] T113 [P] Write failing unit tests in `cmd/cli_test.go`: the global flags `--config`, `--json`, `--version`, `-h`/`--help` are accepted; the subcommands `serve`, `discover`, `invoke` each parse their own flags in one `flag.FlagSet`; `--arguments` has no short alias; and `serve --transport stdio --json` is refused with exit code `2` (FR-035, FR-058, R-019, cli.md §1)
- [ ] T114 Implement `cmd/main.go`: the global flags, per-subcommand `flag.FlagSet` construction, and subcommand dispatch (FR-035, R-010)
- [ ] T115 Implement `cmd/serve.go`: `serve` for `--transport stdio|http` with `--listen`, writing only protocol frames to standard output under stdio and all status to standard error (FR-035, FR-058, cli.md §2)
- [ ] T116 Implement `cmd/discover.go` and `cmd/invoke.go` using the `client` module, where `invoke` surfaces an `input_required` result in the requested format and exits `1` rather than driving MRTR (FR-035, FR-058, R-019, cli.md §5)
- [ ] T117 Implement `cmd/output.go`: human-readable output by default, structured JSON under `--json`, all diagnostics on standard error, exit codes `0` success / `1` operation failure / `2` usage or configuration error, and never a partial structured document on standard output in a failure case (FR-058, cli.md §2, §3)
- [ ] T118 [P] Write the SC-014 integration test in `cmd/exitcodes_test.go`: a successful `--json discover` exits `0` with parseable structured output on standard output; an unreachable server exits `1`; an unknown flag and a malformed configuration each exit `2`; and in every failure case standard output carries no partial structured output (SC-014, FR-058)

### Cross-cutting verification

- [ ] T119 [P] Add Go doc comments to `core/doc.go`, `client/doc.go`, `server/doc.go`, `transport/doc.go`, `middleware/doc.go`, and `auth/doc.go` documenting concurrency safety, ownership, and lifecycle for every exported type, marking types not safe for concurrent use as such (NFR-003, R-017, Constitution VIII)
- [ ] T120 [P] Add the R-016 bounded-work regression tests in `transport/bounds_test.go`: no unbounded message buffering in any transport, an oversize request body and an oversize SSE event each rejected as a typed transport error, and the `requestState` size bound equal to the transport maximum message size — one bound applied consistently (R-016, NFR-007, V20)
- [ ] T121 [P] Run `go test -race ./...` across the root module and every nested module, wire the run into `.github/workflows/ci.yml`, and fix any reported data race (NFR-003, NFR-006)
- [ ] T122 [P] Write the SC-001 SDK-to-SDK end-to-end test in `client/e2e_test.go`: a reference echo server and client exchange a valid `2026-07-28` `tools/call` request and response over Streamable HTTP and over stdio (SC-001, quickstart.md §2–§3)
- [ ] T123 [P] Add `examples/server/main.go` and `examples/client/main.go` mirroring quickstart.md §2 and §3 as compilable programs, so the quickstart surface is continuously checked (SC-011)
- [ ] T124 [P] Add `CHANGELOG.md` recording the initial public API surface and the pre-1.0 break policy that the constitution's "API Compatibility" section requires (Constitution, "API Compatibility")
- [ ] T125 Run the `quickstart.md` §9 acceptance walkthroughs end to end — SC-011, SC-014, SC-002/SC-003, and SC-013 — and record each result, treating any check they cannot demonstrate as a documentation defect (`quickstart.md` §9)

**Checkpoint**: every success criterion is asserted by an executable check, and the CLI and configuration surfaces behave exactly as cli.md specifies.

---

### Deferred work (user-directed, 2026-11-20 — decision 0007)

These two depend on T037 and are **not** part of the 125 planned tasks: they close a recorded
deviation (the binding's required request headers and `-32020` validation, which no earlier
artifact stated), not a missing step of the plan. They do not block the Phase 9 checkpoint
until scheduled.

- [ ] T126 [P] Write failing unit tests in `transport/headers_test.go`: `MCP-Protocol-Version`, `Mcp-Method`, and `Mcp-Name` are required on every modern POST; a missing, malformed, or body-disagreeing header is rejected `400 Bad Request` with JSON-RPC error `-32020` (`HeaderMismatch`, pinned as a new `core.CodeHeaderMismatch`); a Base64-sentinel `Mcp-Name` is decoded before comparison; a conforming request is dispatched unchanged; and an `Mcp-Session-Id` header is neither echoed nor required (FR-018, FR-021, V20, decision 0007)
- [ ] T127 Implement the header validation in `transport/http.go` and add `core.CodeHeaderMismatch = -32020` with its `wire-protocol.md` §6 row and `transport.md` §4 rule, rejecting before dispatch when a required header is missing, malformed, or disagrees with the body (FR-018, FR-021, decision 0007); once green, remove the deviation note from `transport.md` §4 and decision 0007

---

## Dependencies & Execution Order

### Phase dependencies

- **Setup (Phase 1)**: no dependencies — starts immediately. T007, T008, and T009 are **hard gates**: the code they verify must not be written first.
- **Foundational (Phase 2)**: depends on Setup. Nothing in Phase 2 depends on a user story, and no user story may start before Phase 2 completes.
- **User Stories (Phase 3–8)**: each depends on Phase 2 only. After the checkpoint, US1, US2, US3, US4, US5, and US6 can proceed in parallel if staffed, or sequentially in priority order.
- **Polish (Phase 9)**: depends on every story whose surface it exercises — the `config`/`cmd` work (T108–T118) needs `client` (US2) and `server` (US1), and the cross-cutting passes (T119–T125) need all of them.

### Phase 2 `core` ordering exception (T018–T021)

`meta_test.go` (T018) and `meta.go` (T019) reference `RequestMeta.ClientCapabilities`, whose type
is declared in `capabilities.go` (T021). `RequestMeta`'s field type is fixed by
`contracts/core-api.md` and cannot be made self-contained, so implementing T019 before T021
leaves `core` uncompilable (`undefined: ClientCapabilities`) until T021 also lands.

**Decision (user-approved, 2026-11-20): implement `capabilities.go` before `meta.go`.** The
execution order in this block is **T020 → T021 → T019**: write the capabilities test (T020),
land `capabilities.go` (T021), then land `meta.go` (T019). The already-written red in
`core/meta_test.go` (T018) stays attributable to T019 throughout — after T021 it fails on the
four `meta.go` symbols alone. This supersedes the plain "ascending id within a phase" rule for
T019 **only**: no task is renumbered, and no prerequisite placeholder is introduced (contrast
T015's `type Era int` in `era.go`, deliberately avoided here). Test writing is unaffected:
T018 and T020 are still `[P]` and can be authored concurrently.

### Phase 2 `core` ordering exception (T022–T025)

`core/result.go` (T023) declares `ResultEnvelope`, whose `InputRequests []InputRequest` and
`RequestState *RequestState` fields (data-model.md §7) are types owned by `core/mrtr.go`
(T025), which does not exist yet. `result.go` therefore cannot compile until T025 lands, and
the already-written red in `core/result_test.go` (T022) cannot show the dependency because the
compiler stops at `ResultEnvelope` before resolving its fields.

**Decision (user-approved, 2026-11-20): implement the MRTR trio before the result envelope.**
The execution order in this block is **T024 → T025 → T023**: write the MRTR test (T024), land
`mrtr.go` (T025), then land `result.go` (T023) against the real types. This supersedes the
plain "ascending id within a phase" rule for T023 **only**: no task is renumbered, and no
prerequisite placeholder is introduced (the T018–T021 precedent is followed; contrast T015's
`type Era int` in `era.go`, deliberately avoided). T024 stays `[P]` and is unaffected.

### Phase 3 `-32601` scope decision (T045 / T048 / T049)

T045 ("a call to a feature the server does not offer yields `-32601`", FR-015, V5) and T049 ("an
unknown or unadvertised method yields `-32601`") describe the same `-32601` outcome from two
layers — the dispatch router and the pre-dispatch validate surface — while leaving V5's other
clause, "an operation whose capability was not advertised is not dispatched", unassigned between
them. That overlap blocked acceptance of T045: it was unclear whether the *capability*-gating half
of V5 — a request for a feature the server does not offer *at all* (no prompts registered, so
`prompts/get` and `prompts/list` are unadvertised; or `tools/call` naming an unregistered tool) —
belongs to the dispatch router (T045/T046) or to the validate layer (T049).

**Decision (user-approved, 2026-12-02): the dispatch layer pins only the unserved-method default;
capability gating belongs to T048 and T049.** T045's tests pin the router's default for a method it
has no handler for — reported with the typed `core.ErrMethodNotFound`, which is the stable contract
(`-32601` is only its wire mapping, wire-protocol.md Section 6). V5's capability-gating clause is
owned by **T048** (`Capabilities()`, derived from the current registrations) and **T049** (the
validate surface that rejects an unknown or unadvertised method *before* dispatch). **T046 therefore
implements the router default only and MUST NOT gate on advertised capabilities.** No task is
renumbered; T045's scope is narrowed to its dispatch-layer half, and the affected task lines carry
a pointer to this note.

### User story dependencies

| Story | Depends on | Independent because |
|---|---|---|
| US1 (P1) | Phase 2 | Its test drives the server with hand-written JSON-RPC frames; no client package is involved |
| US2 (P1) | Phase 2 | Its test drives the client against a stub `core.Transport`; no server package is involved |
| US3 (P2) | Phase 2 | Adapters implement `core.Transport` and are exercised through a `core.Handler`; the dependency checks inspect modules, not code paths |
| US4 (P2) | Phase 2 | The official-SDK module is pinned independently; conversions are pure functions over `core` types |
| US5 (P2) | US1, US2 for its integration tests (T096, T097, T098) | The handshake logic itself (T089–T095) depends only on `core`; only the SDK-to-SDK integration test needs both stories |
| US6 (P3) | Phase 2 | Auth is a `core.TokenValidator` plus a `core.Hook`, tested against an `httptest` endpoint |

### Cross-story tasks (deliberately scheduled late)

- T122 (SC-001 SDK-to-SDK echo) exercises US1 and US2 together, which is why it sits in Polish rather than in either story's phase.
- T097 (SC-013) deliberately re-runs US1's tests, so it belongs with the legacy story that could plausibly break them.

### Within each story

1. Tests first, and they MUST fail for the expected reason before implementation (Principle II).
2. `core` types before the packages that consume them.
3. Registration before dispatch; dispatch before the serve loop.
4. Handlers before the integration test that drives them.

### Parallel opportunities

- Phase 1: T003, T004, T005, T006 run together. T009, T010, T011 run together. T007 and T008 both edit `contracts/wire-protocol.md`, so they are **not** parallel.
- Phase 2: every `[P]` test task is a separate `_test.go` file, so the eight `core` test files (T012, T014, T016, T018, T020, T022, T024) and the four `transport` test files (T032, T034, T036, T038) can be written concurrently; T040 and T042 likewise.
- Phases 3–8: once Phase 2 completes, whole stories run concurrently. Inside a story, all `[P]` test tasks can be written in one pass, then the implementation tasks.
- Phase 6 is the most parallel: T083, T084, T085, and T086 are four independent files.
- Phase 9: T119, T120, T121, T122, T123, T124 are independent of each other.

---

## Parallel Example: User Story 2

```bash
# Write the story's test files together (all [P], different files):
Task: "client/session_test.go — options, default era, no modern handshake (T055)"
Task: "client/meta_test.go — fresh _meta on every request (T057)"
Task: "client/ops_test.go — the seven typed operations (T059)"
Task: "client/notify_test.go — notification dispatch and unregister (T061)"
Task: "client/mrtr_test.go — MRTR loop, id matching, verbatim requestState (T063)"
Task: "client/token_test.go — TokenSource and resource wiring (T067)"

# Then implement, again in parallel where the files differ:
Task: "client/session.go (T056)"
Task: "client/dispatch.go + client/result.go (T058, T066)"
```

## Parallel Example: User Story 3

```bash
# The NATS and gRPC adapter modules are independent modules:
Task: "adapters/nats/go.mod then adapters/nats/nats_test.go (T073, T074)"
Task: "adapters/grpc/go.mod then adapters/grpc/grpc_test.go (T077, T078)"

# The dependency checks are independent of both adapters and of each other:
Task: "internal/depcheck/depcheck_test.go (T070)"
Task: ".github/workflows/dependency-graph.yml (T071)"
Task: "internal/depcheck/manifest_test.go (T072)"
```

---

## Implementation Strategy

### MVP first: User Story 1 only

1. Complete Phase 1 (Setup) — including the three G3 verifications, which must not be deferred.
2. Complete Phase 2 (Foundational) — `core`, the two transports, and the middleware chain.
3. Complete Phase 3 (US1).
4. **STOP and validate**: run T052 over stdio and T053 over HTTP with hand-written frames. This is a shippable server SDK.
5. Proceed only on an explicit instruction.

### Incremental delivery

1. Setup + Foundational → the contract is frozen and testable.
2. US1 → a dependency-free server (MVP).
3. US2 → a dependency-free client; US1 + US2 now prove the protocol end to end (T122).
4. US3 → optional transports, with dependency isolation under CI.
5. US4 → the official-SDK bridge.
6. US5 → legacy-era interoperability, with SC-013 proving modern behaviour is unchanged.
7. US6 → HTTP security.
8. Polish → configuration, CLI, and the cross-cutting verification passes.

### Iteration protocol (binding — FR-045, FR-046, FR-047, FR-048, FR-049, FR-050, NFR-010, Constitution "Task Iteration Protocol")

- Complete **exactly one** task per iteration, then stop (FR-045).
- After each task deliver a report covering the task identifier and outcome (done, blocked, or partially done), the changes made and why, the tests and checks run with their results, and any deviation, open question, or residual risk; keep it concise and free of boilerplate — restating the plan or the task description is not a report (FR-046, FR-050).
- Then **wait** for an explicit instruction: rework the task, create a pull request targeting `dev`, or proceed to the next task (FR-048). Do not begin the next task, open a pull request, or merge on your own initiative (FR-047).
- A task that cannot be completed is reported as **blocked** with the concrete blocker, and the executor stops rather than substituting scope (FR-049).
- The protocol applies identically to human and agent executors and depends on no tooling-specific behaviour (NFR-010).
- Each iteration's report is recorded in [progress.md](./progress.md) and summarised in the pull-request description (SC-010). Because `specs/` is now tracked (FR-033, R-002), progress.md is committed and the report is visible in the repository as well as in the PR thread.

---

## Notes

- `[P]` marks tasks that touch different files with no ordering dependency between them.
- Tests are mandatory here: FR-036 requires them and Principle II requires them to come first.
- Every tested behaviour quotes its source rule so the assertion is not open to interpretation — for example the R-007 budgets, the 4 MiB default bound, the algorithm allowlist, and the `"invalid name"` / `"duplicate name"` `RegistrationError` reasons.
- **Constitutional prerequisite**: G9's follow-up is open — the branch's existing commit `3bf3dd0 "change gitignore"` is not a Conventional Commit (FR-037, Principle IX). Reword it or squash it before it reaches `dev`; changing history needs explicit user approval first.
- **No `origin` remote is configured**, so FR-048's "create a pull request targeting `dev`" cannot execute until one exists.
- Three provisional wire constants (T007, T008, T009) are the only places this task list depends on an unverified external value; everything downstream depends on the typed errors instead.
- The `internal/` package is non-public by design: `internal/depcheck` (T070, T072) and `internal/config` (T111) are shared inside the root module and its nested modules only.
