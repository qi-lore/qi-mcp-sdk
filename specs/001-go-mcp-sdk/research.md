# Phase 0 Research: Independent Go MCP SDK for Protocol 2026-07-28

**Feature**: `001-go-mcp-sdk` | **Date**: 2026-11-20 | **Plan**: [plan.md](./plan.md)

Every decision below is resolved; none remain open. Two decisions (R-001, R-002) were
settled by direct experiment against the local toolchain (`go1.27.3 darwin/arm64` and
`golang.org/x/mod v0.42.0`) rather than by assumption, because success criteria
SC-002/SC-003/SC-006 depend on them.

## Phase 0 unknowns → resolution

| Unknown from Technical Context | Resolved by |
|---|---|
| Where can dependency-bearing code live? | R-001 |
| How are SpecKit artifacts kept out of the module zip? | R-002 |
| How do `client`/`server` use transports, auth, and middleware without wider imports? | R-003 |
| How are the two protocol eras modelled without contaminating the modern path? | R-004 |
| How is Streamable HTTP framed, and how is SSE implemented with no dependency? | R-005, R-006 |
| What JSON Schema subset is supported, and what are the budgets? | R-007 |
| How is a bearer token verified using only the standard library? | R-008 |
| Middleware ordering and rejection semantics | R-009 |
| CLI framework, subcommands, output and exit contract | R-010 |
| YAML configuration with a zero-require root module | R-011 |
| What wire contract does the gRPC adapter use without a project-owned schema? | R-012 |
| NATS subject model | R-013 |
| Official-SDK adapter versioning | R-014 |
| How is the dependency graph enforced in CI? | R-015 |
| Performance/scale targets (spec Outstanding item) | R-016 |
| Concurrency, context, and error conventions | R-017, R-018 |

---

## R-001 — Module topology under a zero-require root

**Decision**: The root module (`github.com/qi-lore/qi-mcp-sdk`) MUST contain **zero
`require` directives**. `core`, `client`, `server`, `transport`, `middleware`, `auth`,
and `internal` live there. `config` (YAML loading) and `cmd` (CLI binary) become nested
modules, alongside `adapters/grpc`, `adapters/nats`, and `adapters/officialsdk`.

**Rationale (verified experimentally)**: A module `example.com/a` was created with a
`require golang.org/x/text v0.43.0` that only its `cli` package imports. A second module
`example.com/b` imported **only** `example.com/a/core`. Running `go list -m all` in `b`
printed:

```text
example.com/b
example.com/a v0.0.0 => ../a
golang.org/x/text v0.43.0
```

Module-graph pruning does **not** hide an unused direct requirement of a dependency. A
single third-party `require` in the root `go.mod` therefore defeats SC-002 ("a module that
imports only `core` reports zero third-party modules when its full module list is
inspected") and SC-003, and would also fail SC-009's dependency-manifest check. Since
FR-034 requires YAML and no YAML parser exists in the standard library, the YAML loader
cannot live in the root module; the CLI, which consumes it, cannot either.

**Alternatives considered**:
- *YAML loader in the root module* — rejected; breaks SC-002/SC-003/SC-009 and gate G5.
- *Hand-written YAML subset in the root module* — rejected; an incomplete YAML parser is
  unsafe and unmaintainable, and Principle V requires the smallest *real* dependency
  rather than bespoke untested code.
- *JSON-only config in the root module, YAML dropped* — rejected; FR-034 requires YAML.
- *Making the CLI a separate repository* — rejected; adds release coordination for no
  benefit, and FR-044 anticipates a `go.work` spanning these modules.

**Verification**: SC-002/SC-003 become CI tests that create a temporary consumer module
and run `go list -m all` there with `GOWORK=off`.

## R-002 — Keeping spec artifacts out of the published module zip

**Decision**: keep the **remaining** artifact directories (`.specify/`, `.opencode/`, `docs/`)
**untracked**. The repository `.gitignore` lists them, and nothing further is required — no marker
modules, no packaging step, no CI gate for those trees. The specification set under **`specs/` is
tracked in git** (decided on branch `chore/track-specs`, 2026-12-02): it is committed so it is
reviewable as a repository diff and carried in the module zip.

**Rationale**: every module-zip path is built from `git archive`, which archives only *tracked*
files. Untracked therefore means unreachable, so FR-033, NFR-008, and SC-006 hold for the untracked
trees by the absence of the paths rather than by a rule that has to remove them. Verified here:
`.specify/` and `.opencode/` have been ignored since before this feature and have never
appeared in an archive of any revision. Tracking `specs/` reverses the original choice for that one
tree: the specification set is now part of the repository — and therefore the zip — so it can be
reviewed and diffed directly.

**Why two alternatives were implemented, measured, and then dropped.** Both worked out to cost
more than they returned:

- *`.gitattributes` `export-ignore`* — **non-functional for module zips.** `cmd/go`'s `ReadZip`
  calls `ensureGitAttributes`, which appends `* -export-subst -export-ignore` to
  `$GIT_DIR/info/attributes` before running `git archive`. `info/attributes` outranks the
  tracked `.gitattributes`, so the rule is disabled at exactly the point it would have helped
  (golang/go#27153). Measured: with `export-ignore` set and nothing else, the published zip
  still contained `specs/spec.md`, `docs/spec-draft.md`, and `.specify/feature.json`.
- *A marker `go.mod` in each artifact tree* — **works**, because `modzip.checkFiles` omits every
  file beneath a directory that contains a `go.mod`. Adopted, then removed: it leaves throwaway
  `go.mod` files in the tree, needs a CI gate to mean anything, and guards only against a
  deliberate `git add -f`, which nothing in this project does.

**Known limit, stated rather than papered over**: `.gitignore` has no effect on already-tracked
files, and `git add -f` overrides it. For the untracked trees the guarantee is therefore "no file
under these paths is tracked at any release tag", which is what SC-006 asserts and what these
commands verify:

```bash
git ls-tree -r --name-only <tag> -- .specify .opencode docs   # expect: no output
git archive --format=tar <tag> | tar -tf - | grep -E '^(\.specify|\.opencode|docs)/'   # expect: no match
```

`specs/` is deliberately excluded from both checks: it is tracked and is expected to appear in the
archive.

## R-003 — `core` owns every cross-package contract

**Decision**: The shared interface set lives in `core`: `Transport`, `Hook` (middleware),
`TokenSource`, `TokenValidator`, and `Logger`. `transport`, `middleware`, and `auth`
provide implementations; `client` and `server` accept them by injection and import `core`
only.

**Rationale**: Constitution Principle IV allows `client` and `server` to import `core`
alone, yet FR-011 requires client OAuth support "through the `auth` module" and FR-012
requires client middleware hooks. Those requirements hold only if the contracts are `core`
types and the implementations are injected by the caller. It also keeps a server-only
consumer that wants stdio from depending on the package that carries the HTTP transport
implementation.

**Alternatives considered**: defining each interface in its implementation package (the
obvious reading) — rejected because it contradicts Principle IV and widens the import graph
for every consumer.

## R-004 — Dual-era architecture

**Decision**: The era is a connection-level, caller-selected configuration value
(`core.Era`), defaulting to modern. The modern path is unchanged: per-request `_meta`,
`server/discover`, no handshake and no session identifier. The legacy path is an isolated
layer that performs `initialize`/`initialized`, negotiates **`2025-11-25` only**, and
carries the session identifier the server issues; it reuses the same JSON-RPC codec and
dispatch machinery afterwards, minus the modern `_meta` requirement.

**Rationale**: FR-051 and FR-055 require era isolation with modern behaviour unchanged, and
SC-013 requires identical modern-era integration results with legacy support on and off.
FR-051 also forbids inferring the era from observed traffic, so selection must be explicit.
Rejecting every legacy revision except `2025-11-25` (the clarification answer) keeps the
negotiation table to a single legacy entry, which is what keeps the compatibility matrix
tractable.

**Alternatives considered**: sniffing the first inbound message to detect the era
(rejected; FR-051); separate `legacyclient`/`legacyserver` API families (rejected;
duplicated surface that would drift from the modern implementation); making legacy support
a build tag (rejected; FR-051 calls it first-class, and build tags would hide it from
`go vet`/test coverage in CI runs that do not set the tag).

**Consequence**: FR-056 and Principle III require a written decision record; produced as
`docs/decisions/0001-protocol-eras.md`.

## R-005 — Transport framing

**Decision**: **stdio** carries one JSON-RPC message per line, newline-terminated, read
with a `bufio.Reader` and an explicit maximum line length; a malformed line yields a
JSON-RPC parse error without tearing down the loop; notifications and responses are written
under a mutex so concurrent calls cannot interleave bytes mid-line. **Streamable HTTP** uses
a single endpoint: `POST` with an `Accept` header that negotiates a JSON body or an SSE
stream; single responses are returned as JSON, multi-part and server-initiated traffic as
SSE; no session-identifier header is used in modern mode.

**Rationale**: FR-020 and FR-021, plus Principle III's statement that `Mcp-Session-Id` is
not part of the modern flow. An explicit maximum line length is required by the bounded-work
invariant in R-016.

**Alternatives considered**: length-prefixed framing (rejected; FR-020 mandates
newline-delimited); a long-lived GET SSE channel only (rejected; the binding specifies POST
for requests).

## R-006 — SSE implemented with the standard library only

**Decision**: Hand-written SSE support over `bufio`: a reader that parses `event`, `data`,
`id`, and `retry` fields, joins multi-line `data` with newlines, ignores comments, and
enforces a bounded event size and bounded buffering; a writer that emits well-formed events
with explicit flushing.

**Rationale**: The standard library has no SSE support and the zero-dependency rule forbids
a library. The needed surface is small, fully specified, and testable in isolation, and the
bounds are required by R-016.

**Alternatives considered**: a third-party SSE package (rejected; dependency).

## R-007 — Bounded JSON Schema validation

**Decision**: `core` implements a documented subset of JSON Schema: `type`,
`properties`, `required`, `additionalProperties` (boolean or schema), `items` and
`prefixItems`, `enum`, `const`, `minimum`/`maximum`/`exclusiveMinimum`/`exclusiveMaximum`,
`minLength`/`maxLength`, `pattern`, `minItems`/`maxItems`, `uniqueItems`,
`allOf`/`anyOf`/`oneOf`/`not`, and local `$ref` resolution into `$defs`/`definitions` with
cycle detection. Unknown keywords are ignored rather than rejected. External `$ref`
resolution is disabled by default. Budgets are enforced: maximum nesting depth, maximum
subschema count, maximum number of `pattern` evaluations, and a per-validation deadline
checked cooperatively at node boundaries.

**Rationale**: FR-008 and NFR-007 require bounded validation with external `$ref` disabled
by default. Real tool input schemas overwhelmingly use this subset, and a documented subset
is honest about what is verified.

**Alternatives considered**: a third-party validator (rejected; dependency); claiming full
JSON Schema draft support (rejected; unbounded work and YAGNI).

## R-008 — Bearer-token validation with the standard library only

**Decision**: `core.TokenValidator` is the contract; `auth` ships a default implementation
that verifies a compact JWS/JWT:
- an explicit algorithm allowlist (`RS256/384/512`, `PS256/384/512`, `ES256/384/512`,
  `EdDSA`) — any other `alg`, including `none`, is rejected;
- published keys fetched over HTTP from the issuer, cached with a bounded TTL, and
  refreshed once when an unknown `kid` is seen (so rotation needs no restart);
- claims checked: `iss`, `aud`/`azp`, `exp`, `nbf`, with a small configurable clock skew;
- RFC 8707 `resource` matched against the endpoint's canonical resource;
- the token value is never included in an error or a log entry.

**Rationale**: The clarification answer requires a pluggable contract plus a
standard-library default. An explicit allowlist prevents algorithm-confusion attacks, and
the refresh-on-unknown-`kid` behaviour is the assumption recorded in the spec.

**Alternatives considered**: pluggable-only (rejected by the clarification answer); making
RFC 7662 introspection the default (rejected; a per-request network hop, and it remains
available through the pluggable contract); a third-party JWT library (rejected;
dependency).

## R-009 — Middleware chain semantics

**Decision**: an ordered slice of `core.Hook` values. Request hooks run outermost-first,
response hooks reverse. A hook may reject, which short-circuits before dispatch and
produces a typed error plus the appropriate HTTP status. Recovery hooks convert a panic in
a handler into an error rather than propagating it; the recovered error has no exported
identity and is reported as an internal failure (decision 0011). Hooks may not implicitly
mutate `_meta`.

**Rationale**: FR-017 and FR-024. A fully specified order and an explicit rejection signal
are what make FR-024 and the auth integration testable.

**Alternatives considered**: an implicit-interface middleware registration model (rejected;
order becomes unspecified and untestable).

## R-010 — CLI shape and framework

**Decision**: the standard library `flag` package with one `flag.FlagSet` per subcommand —
`serve`, `discover`, `invoke` — plus global `--config`, `--json`, and `--version`. The
output contract follows FR-058 exactly: human-readable on standard output by default,
machine-readable structured output with `--json`, diagnostics on standard error, and exit
codes `0` success / `1` operation failure / `2` usage or configuration error.

**Rationale**: FR-035 and FR-058; three subcommands do not justify a CLI framework, and a
third-party framework would also have to live outside the root module.

**Alternatives considered**: `spf13/cobra`-style frameworks (rejected; unnecessary
dependency and scope for three commands).

## R-011 — YAML configuration

**Decision**: the `config` nested module provides `Load`, handling YAML and JSON selected
by file extension and content sniffing, producing the configuration types declared in the
root module. Precedence: command-line flags > environment > file > defaults. The root
module declares the configuration structs and provides JSON-only decoding.

**Dependency gap statement (Principle V)**: the standard library cannot parse YAML. The
smallest viable dependency is `gopkg.in/yaml.v3` — a single pure-Go module with no
transitive dependencies — and it is confined to the `config` nested module so it never
reaches a consumer of `core`, `client`, `server`, `transport`, `middleware`, or `auth`.

**Alternatives considered**: `github.com/goccy/go-yaml` (larger surface and a bigger
long-term commitment for no requirement it satisfies); a hand-written subset (rejected in
R-001).

## R-012 — gRPC adapter contract without a project-owned protobuf schema

**Decision**: the adapter transports opaque JSON-RPC envelopes using gRPC's raw-codec
capability — a custom `grpc.Codec` handling `[]byte` — over a small, documented, versioned
method set (one unary method for request/response and one server-streaming method for
notification and multi-part traffic) on a documented service path. The project generates
and owns no `.proto` file.

**Rationale**: The clarification answer requires JSON-RPC envelopes as opaque payloads and
forbids a project-owned generated protobuf schema, yet gRPC still requires a method path and
a codec. Documenting the byte-level contract keeps MCP semantics intact and avoids owning a
wire contract that MCP does not define.

**Consequence to confirm with the user**: without a published schema, gRPC interoperability
is limited to peers that adopt this documented method-and-bytes contract — in practice this
SDK's own client and server, or a third party that reads the adapter documentation. If
interoperating with independent gRPC peers is a requirement, a shipped schema (or a shared
proto module) becomes necessary. This is a direct consequence of the gRPC clarification
answer, and is the one decision here that could reasonably change if that answer is
revisited.

**Alternatives considered**: generating a project-owned schema (excluded by the
clarification answer); declaring the gRPC service in a separate shared proto module
(equivalent to owning a schema, so also excluded).

## R-013 — NATS subject model

**Decision**: a configurable subject prefix. Requests are published to
`<prefix>.<method>` using NATS request/reply; notifications are published to
`<prefix>.notification.<method>` for subscribers; replies are correlated by the JSON-RPC
`id`; a single inbound subscription dispatches server-bound requests. The payload is the
JSON-RPC envelope verbatim.

**Rationale**: matches the assumption recorded in the spec, preserves MCP and JSON-RPC
semantics, and supports notifications — which request/reply alone cannot carry.

**Alternatives considered**: a single request subject with correlation metadata (rejected;
notifications still require a pub/sub path, so both mechanisms are needed regardless).

## R-014 — Official-SDK adapter versioning

**Decision**: pin an exact official-SDK version in `adapters/officialsdk/go.mod` and
document the supported range. Round-trip tests cover tools, resources, prompts,
capabilities, implementation metadata, and errors (SC-004). Conversions are explicit
functions; fields the other SDK cannot express are reported as a named lossy case rather
than silently dropped.

**Rationale**: FR-028 and FR-030; the official SDK evolves independently, so a pinned,
tested version is the only reproducible bridge.

**Alternatives considered**: an open version range (rejected; round-trip results become
unreproducible).

## R-015 — Dependency-graph CI enforcement

**Decision**: CI runs the dependency checks with `GOWORK=off`:
1. build a temporary consumer module that imports only `core` and assert `go list -m all`
   reports the root module and nothing else (SC-002);
2. the same for `server` plus the stdio transport (SC-003);
3. `go list -deps` assertions that `core`, `client`, and `server` never pull gRPC, NATS, or
   the official SDK (SC-008);
4. root-module and consumer-manifest assertions for the nested adapter dependencies
   (SC-009).

`GOWORK=off` is mandatory: a workspace file present in the repository would otherwise mask
exactly the failure these checks exist to catch.

**Alternatives considered**: an import-graph linter (rejected; adds a tool dependency to
answer a question the go command already answers).

## R-016 — Performance and scale

**Decision**: numeric latency and throughput targets are a non-goal for this release,
consistent with the spec's out-of-scope list. They are replaced by testable bounded-work
invariants:
- JSON Schema validation obeys the budgets in R-007;
- no unbounded message buffering in any transport (explicit maximum message sizes);
- responses stream where the binding permits rather than buffering whole bodies;
- goroutines have documented ownership and are released on connection close, verified by a
  leak test.

**Rationale**: resolves the performance item flagged as Outstanding during clarification in
a way that is verifiable rather than aspirational. Arbitrary latency numbers without a
benchmarking harness would be unenforceable.

**Alternatives considered**: choosing provisional latency targets (rejected; unverifiable
and would create false gates in CI).

## R-017 — Concurrency and context conventions

**Decision**: every blocking public API takes `context.Context` as its first parameter
(NFR-004). Exported types document concurrency safety, ownership, and lifecycle (Principle
VIII). Client sessions are safe for concurrent use; a server's registration surface is not
safe for concurrent mutation after serving starts; each transport owns its goroutines and
releases them on context cancellation or close.

**Rationale**: NFR-003, NFR-004, and Principle VIII; the rules must be decided once, before
implementation, so tests can assert them.

## R-018 — Error taxonomy

**Decision**: `core` defines sentinel and typed errors usable with `errors.Is` and
`errors.As` (NFR-005): `UnsupportedProtocolVersionError` (carrying `supported` and
`requested`), an era/version negotiation error, a transport error, a validation error, an
auth error, a registration error, and a method-not-found error. Errors are wrapped with
`fmt.Errorf("...: %w", err)`; library code never panics for a recoverable condition; auth
errors never embed credential material (FR-027).

**Rationale**: FR-005, FR-054, FR-018, NFR-005, and Principle VIII's rule that sentinel
errors live in `core` because callers must inspect them.

## R-019 — Phase 1 resolutions

Phase 1 exposed a handful of choices the specification and R-001…R-018 left implicit.
They are decided here rather than carried as open questions.

| Question | Decision | Rationale |
|---|---|---|
| What is a resource's uniqueness key? | The **URI**. `name` is a display label and is neither required to be unique nor validated as an identifier. Tools and prompts are unique by `name`, which is also where FR-013's MCP name rules apply. | MCP addresses resources by URI; two resources may legitimately share a display name. FR-013's "name rules for each feature" applies to the identifier each feature actually uses. |
| What does the `core.Transport` interface carry? | `[]byte` JSON-RPC frames. | Keeps the interface free of a message-typing decision and lets the gRPC/NATS adapters forward envelopes verbatim (R-012, R-013). |
| What does `core.Decode` return? | `any`, holding `*Request` or `*Response`. | The JSON-RPC envelope is a genuine union, and the modern and legacy paths share one decoder (R-004). |
| Default maximum message size | 4 MiB, configurable per transport. Used as the stdio maximum line length, the HTTP body limit, the bound on a single SSE event, and the `requestState` size bound. | One bound, applied consistently, is what makes the R-016 bounded-work invariant testable. |
| CLI environment variable prefix | `QI_MCP_`. | Matches the module identity. |
| `serve --json` with `--transport stdio` | Rejected, exit code `2`. Under `--transport http` it shapes the startup status on standard output. | Standard output carries the protocol under stdio; FR-058 and NFR-011 forbid structured output there, so accepting the flag silently would be worse than refusing it. |
| `invoke` and MRTR | `invoke` **surfaces** an `input_required` result in the requested format and exits `1`. | The requested one-shot invocation did not complete. Driving MRTR is a library concern (the client MRTR driver), not a CLI concern (FR-035 keeps the CLI minimal). |
| `--arguments` alias | None; `--arguments` only. | YAGNI (Principle VII). |

**Provisional wire constants requiring conformance verification.** Three values depended on
the authoritative MCP `2026-07-28` revision and were marked *(provisional)* in
[contracts/wire-protocol.md](./contracts/wire-protocol.md): the JSON-RPC codes for
unsupported-version and negotiation failure, the `server/discover` member names, and the
HTTP status used for method-not-found. Principle III forbids inventing protocol behaviour,
so these became **verification tasks** (Constitution Check G3). All three are now verified
against the revision: the codes are `-32022` (T007), the discover member names are
`supportedVersions` plus a `_meta`-nested `serverInfo` (T008), and the method-not-found HTTP
status is `404 Not Found` (T009 — confirmed, not corrected). No *(provisional)* marker
remains. The typed errors in `core` — not the numeric codes — are the stable contract, so
downstream work can proceed against them in parallel.
