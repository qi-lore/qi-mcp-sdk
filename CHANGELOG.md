# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-02

### Added

- `middleware` package: the hook chain (`Chain`) plus the `Recovery` and `Logging`
  hooks, so request hooks run outermost-first and response hooks in reverse, a
  panicking downstream handler becomes an error instead of propagating, and
  logging is written only through the injected `core.Logger` (FR-017, FR-024,
  FR-057).
- `transport/leak_test.go`: goroutine-leak tests asserting every goroutine-owning
  transport releases what it owns on `Close` and on context cancellation, and that
  `Close` is idempotent and non-blocking (R-016, R-017, V20).

### Fixed

- `transport`: the Streamable HTTP client dialer now surfaces response-body
  failures as typed transport errors instead of swallowing them.

## [0.2.0] - 2026-12-02

### Added

- `transport` package: the stdio transport, a bounded SSE reader and writer, and
  the Streamable HTTP server handler (`HTTPHandler`, `WithMaxBodyBytes`) and client
  dialer (`StreamableHTTPDial`, `WithHTTPClient`) (FR-010, FR-020, FR-021).
- Makefile developer targets mirroring CI and the repository gates.

## [0.1.0] - 2026-12-02

### Added

- `core` package: a validating JSON-RPC 2.0 codec; an error taxonomy of sentinels,
  JSON-RPC codes, and typed errors; the protocol era type, constants, and
  negotiation; the shared interface set and the slog logger adapter; a bounded
  JSON Schema validator; the handler payload types (`ToolCall`, `ToolResult`,
  `ContentBlock`, `TextContent`, `ResourceRead`, `PromptGet`); the result envelope
  with absent-means-complete decoding; the MRTR trio; per-request metadata; and the
  capability and implementation types.
- Project scaffolding: the root module and `go.work` workspace, the golangci-lint
  v2 configuration, and the CI workflows.

[Unreleased]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/qi-lore/qi-mcp-sdk/releases/tag/v0.1.0
