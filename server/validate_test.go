package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file is the red half of T049: it pins the pre-dispatch validation surface (T050)
// and the request-rejection contract from FR-002, FR-005, and FR-018 and data-model.md
// rules V1/V3, together with V5's capability-gating half, which the user-approved
// "Phase 3 -32601 scope decision" (tasks.md) assigns to T048/T049 rather than to the
// dispatch router (T045/T046).
//
// It is written before server/validate.go (T050) exists, so it is expected to fail to
// compile until that task lands: the only missing identifier is the unexported
// pre-dispatch entry point
//
//	func (s *Server) validateFrame(frame []byte) (*core.Request, *core.Response)
//
// which T050 implements against exactly this surface. validateFrame validates one inbound
// JSON-RPC frame before dispatch: it returns the decoded request to dispatch when the
// frame is acceptable, or a JSON-RPC error response in place of a request when the frame
// must be rejected. A rejected frame is returned with a nil request, and the serving loop
// never dispatches it.
//
// The rules it pins, quoted from the contracts:
//
//   - contracts/wire-protocol.md Section 6: -32700 "the frame is not valid JSON"; -32600
//     "JSON is valid but not a JSON-RPC 2.0 request shape"; -32602 "params or required
//     _meta keys are missing or malformed (FR-002)"; -32601 "the method is unknown or is
//     not advertised by this server"; -32603 "the server failed unexpectedly while
//     handling a dispatched request"; -32022 (core.CodeUnsupportedVersion) "the requested
//     revision is not supported (FR-005)".
//   - contracts/wire-protocol.md Section 7.1: an unsupported protocol version answers with
//     code -32022 and error.data = {supported: string[], requested: string}.
//   - core/interfaces.go, Handler: "the method-not-found case is reported with an error
//     matchable by errors.Is(err, ErrMethodNotFound)" — the typed signal is the stable
//     contract; -32601 is only its wire mapping at the transport edge.
//
// The handler-failure case (-32603) is the one outcome here that IS dispatched: the
// request was accepted, the handler ran, and dispatch converts its error into a response.
// Every other case is a pre-dispatch rejection, and none of them is ever dispatched.

// mustEncodeFrame marshals a well-formed request into the exact frame bytes a transport
// would carry. It uses core.Encode so the frame is a real JSON-RPC 2.0 envelope; the
// deliberately malformed frames a test needs are written as raw bytes instead, because
// core.Encode refuses to emit an invalid envelope (decision 0002).
func mustEncodeFrame(t *testing.T, req *core.Request) []byte {
	t.Helper()
	frame, err := core.Encode(req)
	if err != nil {
		t.Fatalf("core.Encode(%+v) = %v, want a frame", req, err)
	}
	return frame
}

// rejectFrame runs one frame through the pre-dispatch validate surface and requires it to
// be rejected: the response must be non-nil and no request may accompany it, so a rejected
// frame can never reach dispatch. It returns the rejection response for the caller to pin.
func rejectFrame(t *testing.T, srv *Server, frame []byte) *core.Response {
	t.Helper()
	req, rejection := srv.validateFrame(frame)
	if rejection == nil {
		t.Fatalf("validateFrame(%s) returned no rejection (request %+v), want a JSON-RPC error response", frame, req)
	}
	if req != nil {
		t.Errorf("validateFrame(%s) returned the request %+v alongside the rejection, want a nil request: a rejected frame is never dispatched", frame, req)
	}
	return rejection
}

// serveFrame models the serving loop: it runs one inbound frame through validateFrame and,
// only when the frame is accepted, through dispatch — the same composition Serve will
// build (T051). It returns the response to send, so a frame the validate surface rejects
// is proven never to reach dispatch.
func serveFrame(t *testing.T, srv *Server, frame []byte) *core.Response {
	t.Helper()
	req, rejection := srv.validateFrame(frame)
	if rejection != nil {
		return rejection
	}
	if req == nil {
		t.Fatalf("validateFrame(%s) returned a nil request and a nil rejection, want exactly one of the two", frame)
	}
	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch of an accepted frame %s = %v, want a response", frame, err)
	}
	return resp
}

// wantValidateErrorCode asserts resp is a JSON-RPC error response carrying exactly code —
// never a result (V2) — and returns the error object so the caller can pin it further.
func wantValidateErrorCode(t *testing.T, resp *core.Response, code int) *core.Error {
	t.Helper()
	if resp == nil {
		t.Fatalf("response is nil, want a JSON-RPC error response with code %d", code)
	}
	if resp.Error == nil {
		t.Fatalf("response carries result %s, want a JSON-RPC error with code %d", resp.Result, code)
	}
	if resp.Error.Code != code {
		t.Errorf("error code = %d, want %d", resp.Error.Code, code)
	}
	if len(resp.Result) != 0 {
		t.Errorf("response carries a result %s alongside the error, want exactly one of result/error (V2)", resp.Result)
	}
	return resp.Error
}

// TestValidateRejectsMalformedJSON pins the -32700 row of wire-protocol.md Section 6: a
// frame that is not valid JSON is rejected as a parse error. Each frame is valid at the
// transport level (it is just bytes) but is not parseable JSON.
func TestValidateRejectsMalformedJSON(t *testing.T) {
	srv := New()

	cases := []struct {
		name  string
		frame string
	}{
		{"truncated object", `{`},
		{"missing value", `{"method":`},
		{"bare word", `not json at all`},
		{"empty frame", ``},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := rejectFrame(t, srv, []byte(tc.frame))
			wantValidateErrorCode(t, resp, core.CodeParseError)
		})
	}
}

// TestValidateRejectsInvalidEnvelope pins the -32600 row: JSON that is valid but does not
// form a JSON-RPC 2.0 request envelope (V1) is rejected as an invalid request. Each frame
// here is valid JSON, so it must not fall into the -32700 parse-error class.
func TestValidateRejectsInvalidEnvelope(t *testing.T) {
	params := `{"name":"echo","arguments":{},` + metaMember + `}`

	cases := []struct {
		name  string
		frame string
	}{
		{"wrong jsonrpc version", `{"jsonrpc":"1.0","id":1,"method":"tools/call","params":` + params + `}`},
		{"missing jsonrpc", `{"id":1,"method":"tools/call","params":` + params + `}`},
		{"non-string jsonrpc", `{"jsonrpc":2,"id":1,"method":"tools/call","params":` + params + `}`},
		{"json array, not an object", `[]`},
		{"empty object", `{}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := New()
			resp := rejectFrame(t, srv, []byte(tc.frame))
			wantValidateErrorCode(t, resp, core.CodeInvalidRequest)
		})
	}
}

// TestValidateRejectsMissingRequiredMeta pins V3 and the -32602 row (FR-002, FR-018): a
// modern-era request whose params._meta omits either required key — or carries no _meta at
// all — is rejected as invalid params before dispatch. The meta keys are taken from the
// core constants, so a drift in a key's spelling fails here.
func TestValidateRejectsMissingRequiredMeta(t *testing.T) {
	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	missingProtocolVersion := `{"name":"echo","arguments":{},"_meta":{"` + core.MetaKeyClientCapabilities + `":{}}}`
	missingClientCapabilities := `{"name":"echo","arguments":{},"_meta":{"` + core.MetaKeyProtocolVersion + `":"` + core.ProtocolVersionModern + `"}}`

	cases := []struct {
		name   string
		params string
	}{
		{"no _meta member", `{"name":"echo","arguments":{}}`},
		{"empty params", `{}`},
		{"_meta missing protocolVersion", missingProtocolVersion},
		{"_meta missing clientCapabilities", missingClientCapabilities},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame := mustEncodeFrame(t, dispatchRequest("tools/call", tc.params))
			resp := rejectFrame(t, srv, frame)
			wantValidateErrorCode(t, resp, core.CodeInvalidParams)
		})
	}
}

// TestValidateRejectsUnsupportedProtocolVersion pins FR-005 and wire-protocol.md Section
// 7.1: a modern request whose _meta protocol version is not supported is answered with
// core.CodeUnsupportedVersion (-32022) and error.data carrying both requested and
// supported. The supported set is the modern revision the default era accepts.
func TestValidateRejectsUnsupportedProtocolVersion(t *testing.T) {
	const requested = "2026-06-01"

	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	params := `{"name":"echo","arguments":{},"_meta":{"` + core.MetaKeyProtocolVersion + `":"` + requested + `","` + core.MetaKeyClientCapabilities + `":{}}}`
	frame := mustEncodeFrame(t, dispatchRequest("tools/call", params))

	resp := rejectFrame(t, srv, frame)
	errObj := wantValidateErrorCode(t, resp, core.CodeUnsupportedVersion)

	var data struct {
		Supported []string `json:"supported"`
		Requested string   `json:"requested"`
	}
	if err := json.Unmarshal(errObj.Data, &data); err != nil {
		t.Fatalf("error.data = %s, want a {supported,requested} object (wire-protocol.md Section 7.1): %v", errObj.Data, err)
	}
	if data.Requested != requested {
		t.Errorf("error.data.requested = %q, want %q", data.Requested, requested)
	}
	if want := []string{core.ProtocolVersionModern}; !slices.Equal(data.Supported, want) {
		t.Errorf("error.data.supported = %v, want %v", data.Supported, want)
	}
}

// TestValidateRejectsUnknownOrUnadvertisedMethod pins V5 and the -32601 row: a method the
// server does not serve, or one naming a feature it does not offer, is rejected before
// dispatch. The server offers a tool and a prompt but no resource, so an unadvertised
// capability and an unregistered name are both exercised.
func TestValidateRejectsUnknownOrUnadvertisedMethod(t *testing.T) {
	newServing := func(t *testing.T) *Server {
		t.Helper()
		srv := New()
		if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
			t.Fatalf("RegisterTool(echo) = %v, want nil", err)
		}
		if err := srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler); err != nil {
			t.Fatalf("RegisterPrompt(greet) = %v, want nil", err)
		}
		return srv
	}

	cases := []struct {
		name   string
		method string
		params string
	}{
		{"method no server serves", "unknown/method", `{` + metaMember + `}`},
		{"client-side method a server never serves", "sampling/createMessage", `{` + metaMember + `}`},
		{"method for an unadvertised capability", "resources/list", `{` + metaMember + `}`},
		{"read of an unregistered resource", "resources/read", `{"uri":"file:///nope",` + metaMember + `}`},
		{"get of an unregistered prompt", "prompts/get", `{"name":"nope",` + metaMember + `}`},
		{"call of an unregistered tool", "tools/call", `{"name":"nope","arguments":{},` + metaMember + `}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newServing(t)
			frame := mustEncodeFrame(t, dispatchRequest(tc.method, tc.params))
			resp := rejectFrame(t, srv, frame)
			wantValidateErrorCode(t, resp, core.CodeMethodNotFound)
		})
	}
}

// TestValidateRejectsMethodForUnadvertisedFeature pins V5's capability-gating clause for a
// server that offers nothing at all: each of the three list methods is unadvertised, so
// each is rejected with -32601 before dispatch.
func TestValidateRejectsMethodForUnadvertisedFeature(t *testing.T) {
	srv := New() // no tool, resource, or prompt registered

	for _, method := range []string{"tools/list", "resources/list", "prompts/list"} {
		t.Run(method, func(t *testing.T) {
			frame := mustEncodeFrame(t, dispatchRequest(method, `{`+metaMember+`}`))
			resp := rejectFrame(t, srv, frame)
			wantValidateErrorCode(t, resp, core.CodeMethodNotFound)
		})
	}
}

// TestValidateRejectsBeforeDispatch pins the file's headline property: a rejected frame is
// never dispatched. A sentinel tool handler records every invocation, and the frames each
// name that tool (or would otherwise reach it) so a missing gate would let the handler run.
// After every rejected frame the counter must still be zero.
func TestValidateRejectsBeforeDispatch(t *testing.T) {
	var invocations int
	sentinel := func(context.Context, *core.ToolCall) (*core.ToolResult, error) {
		invocations++
		return &core.ToolResult{Content: []core.ContentBlock{core.TextContent("sentinel ran")}}, nil
	}

	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "sentinel", InputSchema: validSchema()}, sentinel); err != nil {
		t.Fatalf("RegisterTool(sentinel) = %v, want nil", err)
	}

	unsupportedVersionParams := `{"name":"sentinel","arguments":{},"_meta":{"` +
		core.MetaKeyProtocolVersion + `":"2026-06-01","` + core.MetaKeyClientCapabilities + `":{}}}`

	frames := [][]byte{
		// parse error -> -32700
		[]byte(`{`),
		// invalid envelope -> -32600 (would dispatch the sentinel if the version were 2.0)
		[]byte(`{"jsonrpc":"1.0","id":1,"method":"tools/call","params":{"name":"sentinel","arguments":{},` + metaMember + `}}`),
		// missing _meta -> -32602
		mustEncodeFrame(t, dispatchRequest("tools/call", `{"name":"sentinel","arguments":{}}`)),
		// unsupported version -> -32022
		mustEncodeFrame(t, dispatchRequest("tools/call", unsupportedVersionParams)),
		// unknown method -> -32601
		mustEncodeFrame(t, dispatchRequest("unknown/method", `{`+metaMember+`}`)),
		// unregistered tool -> -32601
		mustEncodeFrame(t, dispatchRequest("tools/call", `{"name":"unregistered","arguments":{},`+metaMember+`}`)),
	}

	for _, frame := range frames {
		serveFrame(t, srv, frame) // must reject; must not dispatch
	}
	if invocations != 0 {
		t.Errorf("the sentinel handler ran %d time(s), want 0: a rejected frame is never dispatched", invocations)
	}
}

// TestValidateDispatchedHandlerFailureYieldsInternalError pins the -32603 row for the one
// outcome that IS dispatched: an accepted, validated request whose registered handler
// returns a non-nil error becomes an internal-error response. This is dispatch's second
// half (T046), exercised through the validate-then-dispatch composition.
func TestValidateDispatchedHandlerFailureYieldsInternalError(t *testing.T) {
	srv := New()
	handler := func(context.Context, *core.ToolCall) (*core.ToolResult, error) {
		return nil, errors.New("handler-internal-detail")
	}
	if err := srv.RegisterTool(core.ToolDefinition{Name: "fail", InputSchema: validSchema()}, handler); err != nil {
		t.Fatalf("RegisterTool(fail) = %v, want nil", err)
	}

	req := dispatchRequest("tools/call", `{"name":"fail","arguments":{},`+metaMember+`}`)
	resp := serveFrame(t, srv, mustEncodeFrame(t, req))
	wantValidateErrorCode(t, resp, core.CodeInternalError)
}

// TestValidateAcceptsWellFormedRequest is the positive control: a well-formed modern-era
// request passes the validate surface and is dispatched, so the rejections above are not
// the result of rejecting everything. The handler's typed result reaches the response.
func TestValidateAcceptsWellFormedRequest(t *testing.T) {
	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	req := dispatchRequest("tools/call", `{"name":"echo","arguments":{},`+metaMember+`}`)
	resp := serveFrame(t, srv, mustEncodeFrame(t, req))
	if resp == nil {
		t.Fatal("response is nil, want a success result")
	}
	if resp.Error != nil {
		t.Fatalf("accepted request produced error %+v, want a success result", resp.Error)
	}
	if len(resp.Result) == 0 {
		t.Error("accepted request produced no result, want the handler's typed result")
	}
}
