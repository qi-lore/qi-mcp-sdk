# Contract: CLI

**Feature**: `001-go-mcp-sdk` | **Binary**: `qi-mcp` (nested module `cmd`) | **Scope**: configuration and diagnostics (FR-035)

The first-release CLI is deliberately limited to configuration and diagnostics:
`serve`, `discover`, and `invoke`. A full interactive MCP inspector, generic client
runner, or session-browsing tool is out of scope. The framework is the standard
library `flag` package, one `flag.FlagSet` per subcommand (R-010). Wire shapes are in
[wire-protocol.md](./wire-protocol.md).

---

## 1. Command surface (FR-035, R-010)

Global flags apply to every subcommand:

```text
--config FILE   configuration file (YAML or JSON); see Section 4
--json          machine-readable structured output on standard output (FR-058)
--version       print version and exit
-h, --help      print usage and exit
```

Synopses:

```text
qi-mcp --version
qi-mcp --help
qi-mcp serve     [--transport stdio|http] [--listen ADDR] [--config FILE] [--json]
qi-mcp discover  (--endpoint URL | --stdio -- CMD [ARGS...]) [--config FILE] [--json]
qi-mcp invoke    --endpoint URL --tool NAME [--arguments JSON] [--config FILE] [--json]
```

Subcommand flags:

| Subcommand | Flag | Meaning | Default |
|---|---|---|---|
| `serve` | `--transport` | `stdio` or `http` | `stdio` |
| `serve` | `--listen` | `host:port` for `--transport http` | `127.0.0.1:8080` |
| `discover` | `--endpoint` | Streamable HTTP endpoint URL | — |
| `discover` | `--stdio` | discover a server reachable over stdio; the command follows `--` | — |
| `invoke` | `--endpoint` | Streamable HTTP endpoint URL | — |
| `invoke` | `--tool` | the tool name to call | — |
| `invoke` | `--arguments` | arguments as a JSON object literal | `{}` |

---

## 2. Output contract (FR-058)

- **Standard output** carries the command's result. It is human-readable by default
  and machine-readable, structured JSON when `--json` is given.
- **Standard error** carries all diagnostics, always, in both modes.
- **Never partial structured output on standard output in a failure case.** If a
  command fails, standard output is empty (or, for a streamed success, already
  complete); it MUST NOT contain a truncated JSON document.

Special case — `serve --transport stdio`: standard output carries the **protocol**
(newline-delimited JSON-RPC frames, transport.md Section 3). In that mode the CLI
writes only protocol frames to standard output and sends all human-readable/JSON
status to standard error, so the protocol channel is never corrupted (NFR-011).

---

## 3. Exit codes (FR-058, SC-014)

| Code | Meaning | Example |
|---|---|---|
| `0` | Success | `qi-mcp discover --endpoint http://127.0.0.1:8080/mcp` prints the descriptor and exits `0` |
| `1` | Operation or runtime failure | `qi-mcp discover --endpoint http://127.0.0.1:9/mcp` — connection refused; reason on standard error, standard output empty, exits `1` |
| `2` | Usage or configuration error | `qi-mcp discover --endpont x` (unknown flag) or a malformed `--config` file; reason on standard error, exits `2` |

In every failure case the reason is written to standard error and standard output
carries no partial structured output.

---

## 4. Configuration loading and precedence (FR-034, R-011)

Sources, highest precedence first:

1. **Flags** (`--endpoint`, `--transport`, `--listen`, `--tool`, `--arguments`).
2. **Environment** — variables of the form `QI_MCP_<FLAG>` (for example
   `QI_MCP_ENDPOINT`, `QI_MCP_TRANSPORT`, `QI_MCP_CONFIG`).
3. **File** — the file named by `--config` / `QI_MCP_CONFIG`, else a conventional
   default path.
4. **Defaults** — the built-in values in Section 1.

A flag explicitly provided on the command line always wins; a zero-valued flag does
not override a lower-precedence source.

**Formats**: YAML and JSON are both accepted. The format is selected by file
extension (`.yaml`, `.yml`, `.json`) and, when the extension is inconclusive, by
content sniffing.

**Module boundary (R-011)**: the loader lives in the `config` nested module, which
carries the only newly proposed dependency (`gopkg.in/yaml.v3`). The configuration
**types** it populates live in the root module and are decoded from JSON there; the
root module never imports a YAML parser. This keeps the root module's import graph
free of third-party modules (FR-040, NFR-002).

Example configuration file (`qi-mcp.yaml`):

```yaml
transport: http
listen: 127.0.0.1:8080
endpoint: http://127.0.0.1:8080/mcp
```

---

## 5. Worked examples

### 5.1 `serve`

```console
$ qi-mcp serve --transport http --listen 127.0.0.1:8080
```

Human-readable standard output:

```text
serving Streamable HTTP on 127.0.0.1:8080 (era modern, protocol 2026-07-28)
```

With `--json`:

```json
{
  "command": "serve",
  "transport": "http",
  "listen": "127.0.0.1:8080",
  "era": "modern",
  "protocolVersion": "2026-07-28",
  "status": "serving"
}
```

`serve --transport stdio` writes protocol frames to standard output and status to
standard error (Section 2).

### 5.2 `discover`

```console
$ qi-mcp discover --endpoint http://127.0.0.1:8080/mcp
```

Human-readable standard output:

```text
server:     echo-server 0.1.0
protocol:   2026-07-28 (supported: 2026-07-28)
capabilities:
  tools      listChanged
  resources  listChanged
  prompts    listChanged
```

With `--json`:

```json
{
  "command": "discover",
  "endpoint": "http://127.0.0.1:8080/mcp",
  "protocolVersion": "2026-07-28",
  "supportedVersions": ["2026-07-28"],
  "serverInfo": {"name": "echo-server", "version": "0.1.0"},
  "capabilities": {
    "tools": {"listChanged": true},
    "resources": {"listChanged": true},
    "prompts": {"listChanged": true}
  }
}
```

The CLI projects the wire result, so `serverInfo` here is lifted from
`result._meta["io.modelcontextprotocol/serverInfo"]` and `protocolVersion` is a CLI convenience
field (the wire result carries no top-level `protocolVersion`); `supportedVersions` is the wire
member name (wire-protocol.md Section 3).

### 5.3 `invoke`

```console
$ qi-mcp invoke --endpoint http://127.0.0.1:8080/mcp --tool echo --arguments '{"text":"hi"}'
```

Human-readable standard output (the tool's text content):

```text
hi
```

With `--json`:

```json
{
  "command": "invoke",
  "tool": "echo",
  "resultType": "complete",
  "result": {"content": [{"type": "text", "text": "hi"}]}
}
```

An `input_required` result is not resolved by `invoke`; the CLI surfaces the
`inputRequests` and exits `0` with `"resultType": "input_required"` in `--json` mode
(or a message naming the outstanding inputs in human mode), because driving the MRTR
flow requires an interactive resolver the first-release CLI does not provide.

### 5.4 Failure examples

```console
$ qi-mcp discover --endpoint http://127.0.0.1:9/mcp
qi-mcp: dial tcp 127.0.0.1:9: connect: connection refused
$ echo $?
1
```

```console
$ qi-mcp discover --endpont http://127.0.0.1:8080/mcp
qi-mcp: flag provided but not defined: -endpont
$ echo $?
2
```

In both cases standard output is empty and the reason is on standard error.

---

## 6. Requirement → CLI rule mapping

| Requirement | Contract rule |
|---|---|
| FR-034 | Section 4: YAML and JSON configuration loading for CLI and server startup |
| FR-035 | Section 1: CLI scoped to `serve`, `discover`, `invoke`; no interactive inspector |
| FR-058 | Sections 2, 3: human output on standard output by default, `--json` structured output, diagnostics on standard error, exit codes `0`/`1`/`2`, no partial structured output on failure |
| SC-011 | Sections 1, 5.1: the `serve` synopsis and defaults are the server-only quickstart surface (register a tool, serve over stdio, receive a response) |
| SC-014 | Sections 2, 3, 5.2, 5.4: a successful `--json` `discover` exits `0` with parseable output; an unreachable server exits `1`; an invalid flag or malformed config exits `2`; failure leaves standard output clean |

---

## Resolved design decisions

The items this document previously left open were settled in [research.md](../research.md)
(R-019):

- **Environment variable prefix**: `QI_MCP_`.
- **`serve --json` under stdio**: rejected. `serve --transport stdio` fails with exit `2`
  when `--json` is given, because standard output carries the protocol and FR-058/NFR-011
  forbid structured diagnostics there. Under `--transport http`, `--json` shapes the
  startup status on standard output as documented in Section 2.
- **`invoke` and MRTR**: `invoke` **surfaces** an `input_required` result rather than
  driving the flow — it prints the result in the requested format on standard output and
  exits `1`, because the requested invocation did not complete. Driving MRTR is a library
  concern (the client MRTR driver), not a one-shot CLI concern.
- **`--arguments`**: `--arguments` with no short alias; the CLI stays minimal (FR-035).
