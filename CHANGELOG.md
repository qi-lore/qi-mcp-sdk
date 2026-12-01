# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.16.1] - 2026-11-20

### Fixed

- `transport`: a Streamable HTTP response body that fails to read, or exceeds the
  4 MiB bound, is now surfaced as a terminal transport error (`errors.Is(err, core.ErrTransport)`)
  instead of leaving `Receive` blocked until the caller's deadline.

## [0.16.0] - 2026-11-20

### Added

- `transport`: `StreamableHTTPDial(endpoint, opts...)` client dialer with
  `WithHTTPClient`, mapping one `Send` to one `POST` and delivering JSON or SSE
  response bodies through `Receive` (streamed, not fully buffered).

## [0.15.0] - 2026-11-20

### Added

- `transport`: `HTTPHandler` implementing the server side of the Streamable HTTP
  binding, with `WithMaxBodyBytes` and JSON / SSE response shapes.

## [0.14.0] - 2026-11-20

### Added

- `transport`: bounded SSE reader and writer.

## [0.13.0] - 2026-11-20

### Added

- `transport`: stdio transport.

## [0.12.0] - 2026-11-20

### Added

- `core`: resource and prompt handler result types.

## [0.11.0] - 2026-11-20

### Added

- `core`: handler payload types.

## [0.10.0] - 2026-11-20

### Added

- `core`: bounded JSON Schema validator.

## [0.9.0] - 2026-11-20

### Added

- `core`: shared interface set and `slog` logger adapter.

## [0.8.0] - 2026-11-20

### Added

- `core`: result envelope with absent-means-complete decoding.

## [0.7.0] - 2026-11-20

### Added

- `core`: MRTR trio with byte-preserving request state.

## [0.6.0] - 2026-11-20

### Added

- `core`: per-request metadata type and validation.

## [0.5.0] - 2026-11-20

### Added

- `core`: capability and implementation types.

## [0.4.0] - 2026-11-20

### Added

- `core`: era constants, `Era.String`, `SupportedVersions`, and version negotiation.

## [0.3.0] - 2026-11-20

### Added

- `core`: error taxonomy — sentinels, JSON-RPC codes, and typed errors inspectable
  with `errors.Is` / `errors.As`.

## [0.2.0] - 2026-11-20

### Added

- `core`: the `Era` type referenced by `NegotiationError`.

## [0.1.0] - 2026-11-20

### Added

- `core`: validating JSON-RPC 2.0 codec (`Decode` / `Encode`) enforcing the envelope rules.
- Repository scaffolding: root module `github.com/qi-lore/qi-mcp-sdk` (standard
  library only), a `go.work` workspace, the `golangci-lint` v2 configuration, and the
  `ci`, `commit-conventions`, and `artifact-scope` workflows.

[Unreleased]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.16.1...HEAD
[0.16.1]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.16.0...v0.16.1
[0.16.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/qi-lore/qi-mcp-sdk/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/qi-lore/qi-mcp-sdk/releases/tag/v0.1.0
