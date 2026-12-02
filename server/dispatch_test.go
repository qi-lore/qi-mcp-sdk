package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file is the red half of T045: it pins FR-015 and data-model.md V5 — the six
// modern-era server methods route to the feature the caller registered, return that
// feature's typed result, and an operation the dispatch router does not serve is
// reported with the method-not-found signal. It is written before server/dispatch.go
// (T046) exists, so it is expected to fail to compile until that task lands: the only
// missing identifier is the unexported routing entry point
//
//	func (s *Server) dispatch(ctx context.Context, req *core.Request) (*core.Response, error)
//
// which T046 implements against exactly this surface.
//
// The rules it pins, quoted from the contracts:
//
//   - contracts/core-api.md, "Package server": "Serve dispatches tools/call, tools/list,
//     resources/list, resources/read, prompts/list, and prompts/get (FR-015)."
//   - data-model.md V5 (FR-014, FR-018): "an operation whose capability was not
//     advertised is not dispatched; unknown/unadvertised method -> -32601".
//   - core.Handler's doc comment (core/interfaces.go): "the method-not-found case is
//     reported with an error matchable by errors.Is(err, ErrMethodNotFound)" — the Go
//     error is the stable signal; the numeric -32601 (wire-protocol.md Section 6,
//     core.CodeMethodNotFound) is only its wire mapping at the transport edge.
//
// The requests here are well-formed modern-era requests, carrying the required _meta.
// Rejecting a request that omits it belongs to the validate surface (T049), which runs
// before dispatch; this file exercises routing, the typed result, and the
// method-not-found default only. A handler's own non-nil error becoming a JSON-RPC error
// response (T046's second half) is likewise pinned by T049/T050, not here.

// metaMember is the required per-request metadata (wire-protocol.md Section 2) as a JSON
// object member: the selected revision plus the client's capabilities. It is spliced into
// every request's params so the request is a valid modern-era one; it is deliberately
// well-formed, because a missing key is T049's concern, never this file's.
const metaMember = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

// dispatchRequest builds a modern-era JSON-RPC request for method with params as its raw
// params member. The id is a fixed numeric literal so a response can be correlated back.
func dispatchRequest(method, params string) *core.Request {
	return &core.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  method,
		Params:  json.RawMessage(params),
	}
}

// wantSuccessResult asserts resp is the JSON-RPC success response correlated to req — the
// shape US1 acceptance scenario 3 requires ("the response is valid JSON-RPC 2.0") — and
// returns its raw result so the caller can decode the typed payload.
func wantSuccessResult(t *testing.T, req *core.Request, resp *core.Response) json.RawMessage {
	t.Helper()
	if resp == nil {
		t.Fatalf("dispatch returned a nil response, want a JSON-RPC result")
	}
	if resp.Error != nil {
		t.Fatalf("dispatch returned error %+v, want a success result", resp.Error)
	}
	if resp.JSONRPC != "2.0" {
		t.Errorf("response jsonrpc = %q, want %q", resp.JSONRPC, "2.0")
	}
	if !bytes.Equal(resp.ID, req.ID) {
		t.Errorf("response id = %s, want the request id %s", resp.ID, req.ID)
	}
	if len(resp.Result) == 0 {
		t.Fatalf("response carries no result, want the typed result payload")
	}
	return resp.Result
}

// TestDispatchRoutesToolsCallToHandler pins the tools/call row of FR-015: the request
// reaches the handler registered for the named tool, and the response result is that
// handler's *core.ToolResult.
func TestDispatchRoutesToolsCallToHandler(t *testing.T) {
	srv := New()

	var gotName string
	handler := func(_ context.Context, call *core.ToolCall) (*core.ToolResult, error) {
		gotName = call.Name
		return &core.ToolResult{Content: []core.ContentBlock{core.TextContent("tool-answer")}}, nil
	}
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, handler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	req := dispatchRequest("tools/call", `{"name":"echo","arguments":{"text":"hi"},`+metaMember+`}`)
	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch(tools/call) = %v, want nil", err)
	}
	if gotName != "echo" {
		t.Errorf("the tools/call handler saw name %q, want %q", gotName, "echo")
	}

	var got core.ToolResult
	if err := json.Unmarshal(wantSuccessResult(t, req, resp), &got); err != nil {
		t.Fatalf("tools/call result is not a core.ToolResult: %v", err)
	}
	if len(got.Content) != 1 || got.Content[0].Type != "text" || got.Content[0].Text != "tool-answer" {
		t.Errorf("tools/call result content = %+v, want one text block %q", got.Content, "tool-answer")
	}
}

// TestDispatchRoutesResourcesReadToHandler pins the resources/read row of FR-015: the
// request reaches the handler registered for the requested URI, and the response result
// is that handler's *core.ResourceResult.
func TestDispatchRoutesResourcesReadToHandler(t *testing.T) {
	srv := New()

	var gotURI string
	handler := func(_ context.Context, read *core.ResourceRead) (*core.ResourceResult, error) {
		gotURI = read.URI
		return &core.ResourceResult{Contents: []core.ResourceContent{{URI: read.URI, Text: "resource-answer"}}}, nil
	}
	if err := srv.RegisterResource(core.ResourceDefinition{URI: "file:///doc", Name: "doc"}, handler); err != nil {
		t.Fatalf("RegisterResource(file:///doc) = %v, want nil", err)
	}

	req := dispatchRequest("resources/read", `{"uri":"file:///doc",`+metaMember+`}`)
	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch(resources/read) = %v, want nil", err)
	}
	if gotURI != "file:///doc" {
		t.Errorf("the resources/read handler saw uri %q, want %q", gotURI, "file:///doc")
	}

	var got core.ResourceResult
	if err := json.Unmarshal(wantSuccessResult(t, req, resp), &got); err != nil {
		t.Fatalf("resources/read result is not a core.ResourceResult: %v", err)
	}
	if len(got.Contents) != 1 || got.Contents[0].URI != "file:///doc" || got.Contents[0].Text != "resource-answer" {
		t.Errorf("resources/read result contents = %+v, want the handler's one item", got.Contents)
	}
}

// TestDispatchRoutesPromptsGetToHandler pins the prompts/get row of FR-015: the request
// reaches the handler registered for the named prompt, and the response result is that
// handler's *core.PromptResult.
func TestDispatchRoutesPromptsGetToHandler(t *testing.T) {
	srv := New()

	var gotName string
	handler := func(_ context.Context, get *core.PromptGet) (*core.PromptResult, error) {
		gotName = get.Name
		return &core.PromptResult{Messages: []core.PromptMessage{{Role: "user", Content: core.TextContent("prompt-answer")}}}, nil
	}
	if err := srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, handler); err != nil {
		t.Fatalf("RegisterPrompt(greet) = %v, want nil", err)
	}

	req := dispatchRequest("prompts/get", `{"name":"greet",`+metaMember+`}`)
	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch(prompts/get) = %v, want nil", err)
	}
	if gotName != "greet" {
		t.Errorf("the prompts/get handler saw name %q, want %q", gotName, "greet")
	}

	var got core.PromptResult
	if err := json.Unmarshal(wantSuccessResult(t, req, resp), &got); err != nil {
		t.Fatalf("prompts/get result is not a core.PromptResult: %v", err)
	}
	if len(got.Messages) != 1 || got.Messages[0].Role != "user" || got.Messages[0].Content.Text != "prompt-answer" {
		t.Errorf("prompts/get result messages = %+v, want the handler's one message", got.Messages)
	}
}

// TestDispatchListMethodsReturnRegisteredFeatures pins the three list rows of FR-015:
// tools/list, resources/list, and prompts/list each answer with the registered feature(s)
// under the documented result member (tools / resources / prompts), keyed by the feature's
// identity — the tool/prompt name, or the resource URI.
func TestDispatchListMethodsReturnRegisteredFeatures(t *testing.T) {
	cases := []struct {
		method   string
		member   string // the documented result member carrying the list
		idField  string // the member field that identifies the feature
		register func(*Server) error
		wantID   string
	}{
		{
			method:  "tools/list",
			member:  "tools",
			idField: "name",
			register: func(s *Server) error {
				return s.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler)
			},
			wantID: "echo",
		},
		{
			method:  "resources/list",
			member:  "resources",
			idField: "uri",
			register: func(s *Server) error {
				return s.RegisterResource(core.ResourceDefinition{URI: "file:///doc", Name: "doc"}, testResourceHandler)
			},
			wantID: "file:///doc",
		},
		{
			method:  "prompts/list",
			member:  "prompts",
			idField: "name",
			register: func(s *Server) error {
				return s.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler)
			},
			wantID: "greet",
		},
	}

	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			srv := New()
			if err := tc.register(srv); err != nil {
				t.Fatalf("registering the feature under test = %v, want nil", err)
			}

			req := dispatchRequest(tc.method, `{`+metaMember+`}`)
			resp, err := srv.dispatch(context.Background(), req)
			if err != nil {
				t.Fatalf("dispatch(%s) = %v, want nil", tc.method, err)
			}

			var result map[string]json.RawMessage
			if err := json.Unmarshal(wantSuccessResult(t, req, resp), &result); err != nil {
				t.Fatalf("%s result is not a JSON object: %v", tc.method, err)
			}
			raw, ok := result[tc.member]
			if !ok {
				t.Fatalf("%s result has no %q member (members: %v)", tc.method, tc.member, result)
			}

			var items []map[string]json.RawMessage
			if err := json.Unmarshal(raw, &items); err != nil {
				t.Fatalf("%s result member %q is not an array: %v", tc.method, tc.member, err)
			}
			if len(items) != 1 {
				t.Fatalf("%s result member %q has %d entries, want the 1 registered feature", tc.method, tc.member, len(items))
			}

			var gotID string
			if err := json.Unmarshal(items[0][tc.idField], &gotID); err != nil {
				t.Fatalf("%s element %s is not a string: %v", tc.method, tc.idField, err)
			}
			if gotID != tc.wantID {
				t.Errorf("%s element %s = %q, want %q", tc.method, tc.idField, gotID, tc.wantID)
			}
		})
	}
}

// TestDispatchUnknownMethodYieldsMethodNotFound pins V5's dispatch default: an operation
// the dispatch router does not serve yields the method-not-found signal —
// errors.Is(err, core.ErrMethodNotFound). The server has one tool registered, so it is a
// serving server that simply has no handler for the method. The cases are a method no
// server serves, and a client-side feature a server never dispatches.
func TestDispatchUnknownMethodYieldsMethodNotFound(t *testing.T) {
	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	for _, method := range []string{"unknown/method", "sampling/createMessage"} {
		t.Run(method, func(t *testing.T) {
			req := dispatchRequest(method, `{`+metaMember+`}`)
			resp, err := srv.dispatch(context.Background(), req)
			if err == nil {
				t.Fatalf("dispatch(%s) = (%+v, nil), want an error matchable with core.ErrMethodNotFound", method, resp)
			}
			if !errors.Is(err, core.ErrMethodNotFound) {
				t.Fatalf("dispatch(%s) error = %v (%T), want errors.Is(err, core.ErrMethodNotFound)", method, err, err)
			}
		})
	}
}

// TestDispatchHandlerErrorBecomesJSONRPCError is T046's own addition to T045's suite: it
// pins dispatch's second half, the one T045 deliberately delegated here. A registered
// handler that returns a non-nil error does not fail the request as a Go error — the request
// was served, the handler ran — so the failure is converted into a correlated JSON-RPC 2.0
// error response carrying core.CodeInternalError (-32603); wire-protocol.md Section 6 defines
// -32603 as "the server failed unexpectedly while handling a dispatched request". The
// response must carry no result (exactly one of result/error, V2), and its message must not
// leak the handler's internal error text.
func TestDispatchHandlerErrorBecomesJSONRPCError(t *testing.T) {
	srv := New()

	// The handler's own error text stands in for internals that must never reach the wire.
	const internal = "handler-internal-detail"
	handler := func(context.Context, *core.ToolCall) (*core.ToolResult, error) {
		return nil, errors.New(internal)
	}
	if err := srv.RegisterTool(core.ToolDefinition{Name: "fail", InputSchema: validSchema()}, handler); err != nil {
		t.Fatalf("RegisterTool(fail) = %v, want nil", err)
	}

	req := dispatchRequest("tools/call", `{"name":"fail","arguments":{},`+metaMember+`}`)
	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch returned the Go error %v, want a JSON-RPC error response", err)
	}
	if resp == nil {
		t.Fatal("dispatch returned a nil response, want a JSON-RPC error response")
	}
	if resp.Error == nil {
		t.Fatalf("response carries no error, want a JSON-RPC error object (result: %s)", resp.Result)
	}
	if resp.JSONRPC != "2.0" {
		t.Errorf("response jsonrpc = %q, want %q", resp.JSONRPC, "2.0")
	}
	if !bytes.Equal(resp.ID, req.ID) {
		t.Errorf("response id = %s, want the request id %s", resp.ID, req.ID)
	}
	if resp.Error.Code != core.CodeInternalError {
		t.Errorf("error code = %d, want %d (core.CodeInternalError)", resp.Error.Code, core.CodeInternalError)
	}
	if len(resp.Result) != 0 {
		t.Errorf("response carries a result %s alongside the error, want exactly one of result/error (V2)", resp.Result)
	}
	if resp.Error.Message == "" {
		t.Error("error message is empty, want a non-empty message")
	}
	if strings.Contains(resp.Error.Message, internal) {
		t.Errorf("error message %q leaks the handler's internal error", resp.Error.Message)
	}
}
