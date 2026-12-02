# Implementation Plan: Independent Go MCP SDK for Protocol 2026-07-28

**Branch**: `001-go-mcp-sdk` | **Date**: 2026-11-20 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-go-mcp-sdk/spec.md`

## Summary

Build an independent Go SDK for the Model Context Protocol that implements the modern
`2026-07-28` era as its primary, default protocol era, plus a first-class, explicitly
selected legacy mode for `2025-11-25`. The SDK ships as a **standard-library-only root
module** (`core`, `client`, `server`, `transport`, `middleware`, `auth`) with every
dependency-bearing or binary component in its own **nested module** (`adapters/grpc`,
`adapters/nats`, `adapters/officialsdk`, `config`, `cmd`).

The nested-module boundary is not stylistic — it is forced by SC-002/SC-003, verified
empirically during Phase 0: `go list -m all` in a consumer that imports only `core`
lists *every* module the root module `require`s, even ones no imported package uses.
A single third-party `require` in the root `go.mod` therefore breaks the zero-dependency
success criteria. The remaining SpecKit artifacts (`.specify/`, `.opencode/`, `docs/`) are kept
out of the published module zip by simply staying untracked: `.gitignore` lists them, and
`git archive` only archives tracked files. No marker modules, no packaging step, no CI gate
(R-002). The specification set under `specs/` is deliberately tracked and therefore ships in the
zip (FR-033, R-002).

Technical approach: a JSON-RPC 2.0 codec and a single shared interface set in `core`;
`client` and `server` depend on `core` alone and against interfaces, with the era chosen
once per session rather than inferred; transports implement the `core` `Transport`
interface; the legacy handshake is a self-contained layer that never touches the modern
per-request `_meta` path.

## Technical Context

**Language/Version**: Go 1.23 or later (NFR-001; Phase 0 validated against `go1.27.3 darwin/arm64`)

**Primary Dependencies**: Root module: **none** (standard library only). Nested modules:
`gopkg.in/yaml.v3` (`config`), `google.golang.org/grpc` (`adapters/grpc`),
`github.com/nats-io/nats.go` (`adapters/nats`),
`github.com/modelcontextprotocol/go-sdk` (`adapters/officialsdk`)

**Storage**: N/A — the modern protocol is stateless at the protocol layer and the SDK
persists nothing

**Testing**: Go `testing` with table-driven unit tests; integration tests over real
stdio pipes and loopback HTTP (`net/http/httptest`); MRTR and legacy-handshake end-to-end
tests; adapter round-trip tests; dependency-graph tests run in temporary consumer modules
with `GOWORK=off`; `go vet`, the configured linter, and `-race` (NFR-006)

**Target Platform**: cross-platform Go library plus a CLI binary (linux, darwin, windows)

**Project Type**: library (SDK) + CLI + optional transport adapters, organised as a
multi-module repository

**Performance Goals**: no numeric latency or throughput targets in this release
(benchmarking is explicitly out of scope in the spec). Instead the plan commits to
testable *bounded-work* invariants: streamed responses without unbounded buffering,
bounded JSON Schema validation (depth, subschema count, and per-validation time budget),
bounded per-request work, and no goroutine leaks.

**Constraints**: root `go.mod` must have zero `require` directives; no `replace`
directives in published modules; `context.Context` on every blocking public API;
race-detector clean; no diagnostics written to standard output; no third-party module in
the root module's import graph.

**Scale/Scope**: a server exposing hundreds of registered tools, resources, and prompts;
concurrent in-flight requests per connection; 6 Go modules; roughly 10 root-module
packages; 58 functional requirements, 11 non-functional requirements, 15 success criteria.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| # | Gate (constitution principle) | Status | Evidence / commitment |
|---|---|---|---|
| G1 | **Spec-first, artifact-driven** (I) | PASS | `spec.md`, this plan, and the Phase 1 artifacts exist; `tasks.md` follows in `/speckit.tasks`. They live under `specs/`, which is tracked in git (FR-033, R-002), so this set is reviewable as a repository diff; the remaining artifacts stay untracked (constitution) |
| G2 | **Test-first, integration tests on critical paths** (II) | PASS | `tasks.md` sequences a failing test before implementation in every task; integration tests cover Streamable HTTP, stdio, MRTR, the legacy handshake, and OAuth 2.1 |
| G3 | **Protocol fidelity; modern era primary; no invented behaviour** (III) | PASS | Legacy support is opt-in and isolated (FR-055); the FR-056 decision record now exists at [`docs/decisions/0001-protocol-eras.md`](../../docs/decisions/0001-protocol-eras.md). Phase 1 surfaced three *provisional* wire constants (JSON-RPC codes `-32001`/`-32002`, `server/discover` member names, the HTTP status for method-not-found). All three are now verified against the authoritative `2026-07-28` revision — the codes to `-32022` (T007), the discover member names to `supportedVersions` plus `_meta`-nested `serverInfo` (T008), and the HTTP status for method-not-found confirmed as `404 Not Found` (T009) — see "Post-Design Constitution Re-evaluation" |
| G4 | **Modularity and selective import** (IV) | PASS | All cross-package contracts are `core`-defined interfaces; `client` and `server` import `core` only (see R-003) |
| G5 | **Dependency minimalism** (V) | PASS | Root `go.mod` has no `require`; YAML is the only newly proposed dependency and is confined to `config` (R-011) |
| G6 | **Interoperability through optional adapters** (VI) | PASS | `adapters/officialsdk` nested module with round-trip tests (SC-004) |
| G7 | **Simplicity / SOLID / DRY / KISS / YAGNI** (VII) | PASS **with justification** | Six modules exceed the four named in FR-039/FR-041; forced by SC-002 and justified in Complexity Tracking. Phase 1 added no further modules |
| G8 | **Rigorous code quality** (VIII) | PASS | Uber Go Style Guide; `%w` wrapping; sentinel errors in `core`; no panics in library code; documented ownership and concurrency |
| G9 | **Git and review discipline** (IX) | PASS **with follow-up** | Branch `001-go-mcp-sdk` was cut from `main`, and `dev` now exists from `main` (`c5b1053`) as the PR target, resolving the previous ACTION. Follow-up: the branch's single commit `3bf3dd0 "change gitignore"` does not follow Conventional Commits (FR-037); reword it or squash before it reaches `dev` |
| G10 | **Security, auth, trust** (X) | PASS | Bounded schema validation with external `$ref` disabled by default; algorithm allowlist; token redaction (FR-027, SC-007) |
| G11 | **Optional dependency isolation via nested modules** (XI) | PASS | Root module is require-free; adapters and config/cmd are nested; no `replace` in published modules |

No gate violations require justification; G1–G11 are satisfiable by the design below.

## Project Structure

### Documentation (this feature)

```text
specs/001-go-mcp-sdk/
├── spec.md              # Feature specification
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md         # Phase 1 output
├── quickstart.md         # Phase 1 output
├── contracts/            # Phase 1 output
│   ├── wire-protocol.md
│   ├── core-api.md
│   ├── transport.md
│   └── cli.md
├── checklists/
│   └── requirements.md
├── tasks.md             # Phase 2 output (/speckit.tasks — NOT created here)
└── progress.md          # Per-task execution reports (moved out of tasks.md)

docs/decisions/0001-protocol-eras.md   # FR-056 decision record — untracked working tree,
                                       # like .specify/ and .opencode/ (R-002)
```

### Source Code (repository root)

```text
go.mod                       # module github.com/qi-lore/qi-mcp-sdk — ZERO require directives
go.work                      # local development only; never required by consumers
LICENSE
README.md
.gitignore                   # keeps .specify/, .opencode/, docs/ untracked (R-002); specs/ is tracked

core/                        # JSON-RPC 2.0 types and codec; MCP version constants; per-request
                             # _meta; capability types; result envelopes and resultType; MRTR types
                             # (inputRequests/inputResponses/requestState); error codes and sentinels;
                             # bounded JSON Schema validation; era and version negotiation types; and
                             # the shared interface set (Transport, Hook, TokenSource, TokenValidator,
                             # Logger) that every other package programs against
client/                      # client session; typed operations (server/discover, tools/list,
                             # tools/call, resources/list, resources/read, prompts/list, prompts/get,
                             # notifications); MRTR driver; legacy-mode initialize handshake
server/                      # registration with MCP name rules and uniqueness; routing and dispatch;
                             # capability advertisement; middleware-chain execution; malformed-request
                             # rejection with correct JSON-RPC codes and HTTP statuses
transport/                   # stdio (newline-delimited JSON) and Streamable HTTP (single endpoint,
                             # POST, JSON and SSE responses) implementations of the core Transport
                             # interface
middleware/                  # chain construction, recovery, logging bridge, auth bridge with
                             # pre-dispatch rejection
auth/                        # validator contract implementation, RFC 8707 resource matching, and the
                             # standard-library JWKS/JWT default validator
internal/                    # non-public helpers shared inside the root module only

adapters/grpc/go.mod         # nested module: gRPC adapter transporting opaque JSON-RPC envelopes
adapters/nats/go.mod         # nested module: NATS adapter (request/reply + notifications)
adapters/officialsdk/go.mod  # nested module: conversion adapters to and from the official SDK
config/go.mod                # nested module: YAML and JSON configuration loading (FR-034)
cmd/go.mod                   # nested module: the CLI binary (serve, discover, invoke)
```

**Structure Decision**: One root Go module holds the dependency-free SDK surface
(`core`, `client`, `server`, `transport`, `middleware`, `auth`, plus `internal`), exactly
as FR-039 requires. Everything that cannot be built from the standard library — the three
adapters named by FR-041, plus the YAML configuration loader and the CLI binary — lives in
its own nested module with its own `go.mod`, which is the only Go-native boundary that
keeps optional dependencies out of a consumer's module graph (verified in R-001).
Import paths stay stable and `replace`-free because nested module paths are the root path
plus the directory: `github.com/qi-lore/qi-mcp-sdk/adapters/grpc`, `.../config`, `.../cmd`.
A `go.work` file wires the modules together for local development only.

## Complexity Tracking

| Decision | Why needed | Simpler alternative rejected because |
|---|---|---|
| Six modules instead of the four named in FR-039/FR-041 (`config` and `cmd` added) | SC-002/SC-003 require a consumer importing only `core` or `server` to see zero third-party modules via `go list -m all`. Phase 0 proved any `require` in the root `go.mod` — even one no imported package uses — appears in that list. YAML loading (FR-034) and the CLI (FR-035) need either a third-party YAML dependency or nothing; either way they cannot sit in the root module. | Keeping `config`/`cmd` inside the root module breaks SC-002/SC-003/SC-009 and G5. Hand-writing a YAML parser in the root module was rejected: a partial YAML implementation is unsafe, unmaintainable, and violates Principle V's "smallest possible dependency" by substituting bespoke, untested code for a maintained library. Making the CLI JSON-only was rejected: FR-034 explicitly requires YAML. |
| All shared interfaces (`Transport`, `Hook`, `TokenSource`, `TokenValidator`, `Logger`) defined in `core`, with implementations in `transport`/`middleware`/`auth` | Constitution Principle IV permits `client` and `server` to import `core` only, yet FR-011 requires the client to support OAuth through the `auth` module and FR-012 requires client middleware hooks. Those requirements can only hold if the contracts are `core` types and the concrete implementations are injected. | Having `client` import `auth`/`middleware` directly (the obvious reading of FR-011/FR-012) contradicts Principle IV's stated dependency direction and would make `client` inseparable from the auth implementation. |
| Keeping the `Transport` interface in `core` rather than in `transport` | Same reason as above: `client` and `server` must accept a transport without importing `transport`, otherwise a server-only consumer that wants stdio must depend on the package that also carries the HTTP implementation. | Placing the interface in `transport` forces `client`/`server` to import `transport`, widening the dependency graph and contradicting Principle IV. |
| Keeping the **remaining** spec artifacts **untracked** (`.gitignore` lists `.specify/`, `.opencode/`, `docs/`; `specs/` is tracked), rather than excluding them at package time | Every module-zip path is built from `git archive`, which archives only tracked files, so an untracked artifact tree cannot reach the zip. Three `.gitignore` lines replace what would otherwise be marker modules plus a CI gate. `specs/` is tracked on purpose (FR-033, R-002) and therefore ships in the zip. | Both alternatives were implemented and measured, then dropped: `.gitattributes` `export-ignore` is non-functional for module zips (cmd/go forces `* -export-ignore` into `$GIT_DIR/info/attributes` before `git archive`), and per-tree marker `go.mod` files do work but add four throwaway files and need a CI gate to mean anything. `.gitignore` does not affect already-tracked files, so SC-006 asserts the tracked-set property directly instead of assuming it. |

## Post-Design Constitution Re-evaluation

*Re-checked after Phase 1. No gate moved from PASS to violation; no new module, dependency, or
public package was introduced by the design.*

### Phase 0 and Phase 1 artifacts

| Artifact | Status |
|---|---|
| [`research.md`](./research.md) | 19 decisions (R-001 … R-019), all resolved; R-001, R-002, and the SC-002 conclusion were settled by experiment against `go1.27.3`, not assumption |
| [`data-model.md`](./data-model.md) | 17 entities mapped to owning packages, with state transitions, relationships, validation rules, and the error taxonomy |
| [`contracts/wire-protocol.md`](./contracts/wire-protocol.md) | JSON-RPC envelopes, `_meta`, `server/discover`, result envelopes, the MRTR exchange, error codes, and the legacy-era handshake |
| [`contracts/core-api.md`](./contracts/core-api.md) | Exported surface of `core`, `client`, `server`, `transport`, `middleware`, `auth` |
| [`contracts/transport.md`](./contracts/transport.md) | `core.Transport`, stdio and Streamable HTTP rules, SSE bounds, adapter contracts |
| [`contracts/cli.md`](./contracts/cli.md) | Command surface, output contract, exit codes, configuration precedence |
| [`quickstart.md`](./quickstart.md) | Developer-facing target surface, with the SC-002/SC-003/SC-011/SC-013/SC-014 acceptance walkthroughs |
| [`../../docs/decisions/0001-protocol-eras.md`](../../docs/decisions/0001-protocol-eras.md) | The FR-056 / Principle III decision record for the era boundary |

### Gate re-check

| # | Gate | Post-design status | What the design phase changed |
|---|---|---|---|
| G1 | Spec-first, artifact-driven (I) | PASS | All Phase 0/1 artifacts now exist under `specs/`, which is tracked in git (FR-033, R-002); `tasks.md` remains for `/speckit.tasks`. The remaining artifacts stay untracked (constitution). Constitution amended so Principle I and merge gate 1 state the same thing, rather than requiring artifacts to be "linked" from a PR that cannot contain them |
| G2 | Test-first (II) | PASS | Every SC-xxx is bound to a named test in the artifacts; the conformance-verification tasks below must be *written as tests/checks first* |
| G3 | Protocol fidelity (III) | PASS | Decision record written; 3 provisional wire constants isolated and converted into pre-implementation verification tasks — all 3 since verified against the `2026-07-28` revision (T007 codes → `-32022`; T008 discover member names → `supportedVersions` + `_meta`-nested `serverInfo`; T009 method-not-found status confirmed as `404 Not Found`) |
| G4 | Modularity (IV) | PASS | Contracts confirm `client`/`server` import `core` only; implementations are injected (R-003) |
| G5 | Dependency minimalism (V) | PASS | Design added no dependency; `gopkg.in/yaml.v3` remains the only newly proposed one and stays inside `config` |
| G6 | Interop adapters (VI) | PASS | `adapters/officialsdk` contract documented with a pinned version and lossy-case reporting (R-014) |
| G7 | Simplicity (VII) | PASS **with justification** | No additional modules or public packages beyond the six; 3 Phase 1 design questions were decided (R-019) rather than deferred |
| G8 | Code quality (VIII) | PASS | Error taxonomy, concurrency/ownership, and `context` conventions fixed in R-017/R-018 *before* implementation, so tests can assert them |
| G9 | Git and review discipline (IX) | PASS **with follow-up** | `dev` now exists from `main`, closing the earlier ACTION. FR-037 remains open on the branch: the existing commit `3bf3dd0 "change gitignore"` is not a Conventional Commit |
| G10 | Security (X) | PASS | External `$ref` disabled by default, algorithm allowlist, bounded `requestState` and message sizes, token redaction |
| G11 | Nested-module isolation (XI) | PASS | Root module require-free; no `replace` in any published module |

### Required before the dependent implementation is written (G3)

Constitution Principle III forbids inventing protocol behaviour. These three values were
asserted in [`contracts/wire-protocol.md`](./contracts/wire-protocol.md) and marked
*(provisional)*; each became a `tasks.md` verification task whose result is recorded *before*
the code depending on it is written. The typed errors in `core` are the stable contract, so
downstream work can proceed against them in parallel.

| Provisional constant | Verify against | Status / affected code |
|---|---|---|
| JSON-RPC codes for unsupported version / negotiation failure | MCP `2026-07-28` revision | **Resolved (T007): both are `-32022`; `-32002` MUST NOT be emitted.** `core` error encoding, `server` dispatch, `contracts/wire-protocol.md` |
| `server/discover` member names | MCP `2026-07-28` revision (FR-014) | **Resolved (T008): `supportedVersions` (not `supportedProtocolVersions`); identity at `result._meta["io.modelcontextprotocol/serverInfo"]` (no top-level `serverInfo`); `instructions` unchanged.** The required cache members `ttlMs`/`cacheScope` were folded in, and the non-existent top-level `protocolVersion` member removed. `server.Capabilities`, `client.Discover`, `contracts/core-api.md` |
| HTTP status for method-not-found (`404` asserted) | MCP `2026-07-28` HTTP binding | **Resolved (T009): `404 Not Found` confirmed for `-32601`; the JSON-RPC error body distinguishes it from a legacy HTTP+SSE server's bare `404`. No value changed; the *(provisional)* marker is removed.** `server.Serve` over Streamable HTTP, `contracts/transport.md`, `contracts/wire-protocol.md` §6.1 |

### Carried-forward items (not violations)

- **FR-041 vs. plan structure**: FR-041 enumerates three adapter modules; the plan has five
  nested modules. Justified in Complexity Tracking and recorded in
  [`data-model.md`](./data-model.md) — a consequence of the zero-require root rule, not a
  reinterpretation of FR-041.
- **gRPC interoperability reach**: with no project-owned schema, the adapter interoperates only
  with peers adopting its documented method-and-bytes contract (R-012). Documented as a
  limitation; changes only if the gRPC clarification answer is revisited.
- **Two outstanding spec gaps** inherited from clarification: no performance/latency targets
  (replaced by the R-016 bounded-work invariants) and no rate-limiting requirement.
- **R-002 revised during Phase 1 and again on branch `chore/track-specs`.** The remaining spec artifacts (`.specify/`, `.opencode/`, `docs/`) are kept out of the module zip by staying **untracked** (`.gitignore` lists them), which is all that is needed because `git archive` only archives tracked files. The specification set under `specs/` was moved to **tracked** so it is reviewable as a repository diff, and therefore now ships in the zip (FR-033 updated). Earlier the entry briefly prescribed `.gitattributes` `export-ignore` (non-functional: cmd/go disables it) and then per-tree marker `go.mod` files plus a CI gate (functional but needless). See R-002. No gate is affected: no dependency, module count, or public package changes.

## Requirement coverage

A traceability check over `plan.md`, `research.md`, `data-model.md`, `quickstart.md`, and
`contracts/` found every design-bearing requirement cited in at least one artifact, **except**
the two groups below. Both are recorded deliberately rather than left as silent gaps.

### Design-bearing requirements cited after this pass

| Requirement | Where it is now pinned |
|---|---|
| FR-029, FR-042 | R-001 and Complexity Tracking: a nested adapter MAY depend on the root module, the root module MUST NOT depend on any nested adapter, and no root-module package imports the official SDK |
| FR-031 | Project Structure — one independent import path per package (`.../core`, `.../client`, `.../server`, `.../transport`, `.../middleware`, `.../auth`, `.../adapters/*`) |
| FR-032 | R-001 and the SC-002/SC-003 CI checks: importing `core` alone pulls in no `client`, `server`, transport, middleware, auth, or adapter package |
| FR-043 | Structure Decision: nested-module paths are the root path plus the directory, so no published module needs a `replace` directive |
| NFR-001 | Technical Context — Go 1.23 or later |
| NFR-006 | Technical Context / Testing — `go vet`, the configured linter, and `-race` in CI |
| NFR-009 | R-015 verification steps 1–4, which cover the full `core`/`client`/`server`/`middleware`/`auth`/transport-interface consumer set, not just `core` |
| SC-001, SC-005, SC-012 | `quickstart.md` §9 and the integration-test obligations in the G2 row; R-004 fixes the legacy matrix these assert against |

### Requirements satisfied at execution time, not in design

These are process and governance requirements. They constrain *how the work is executed*, not
what is built, so they have no design artifact; they are obligations on `tasks.md` and on the
executor, and omitting them here is intentional.

| Requirement | Where it is discharged |
|---|---|
| FR-036 | `tasks.md` — a unit test per package and integration tests on critical paths, sequenced before implementation (Principle II, G2) |
| FR-037, FR-038 | The G9 rows: Conventional Commits on the default branch, and enforcement of the branching and PR-target rules. The `dev` target now exists, so only the commit-message requirement remains open on the feature branch |
| FR-045 – FR-050 | The per-task iteration protocol: one task per iteration, a report after each, then wait for an explicit instruction; blocked tasks reported as blocked rather than substituted |
| NFR-010 | The same protocol — it applies identically to human and agent executors and does not depend on tooling |
| SC-010 | Evidence recorded in the issue or PR thread as each task completes |
