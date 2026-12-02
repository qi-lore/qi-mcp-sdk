package server

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file implements the request routing and dispatch from contracts/core-api.md Section
// "Package server" (FR-015): the six modern-era server methods — tools/call, tools/list,
// resources/list, resources/read, prompts/list, and prompts/get — are routed to the feature
// the caller registered, and a method the router has no handler for is reported with
// core.ErrMethodNotFound (data-model.md V5). The typed error is the stable contract; the
// JSON-RPC -32601 code is only its wire mapping at the transport edge (wire-protocol.md
// Section 6), so the router works in typed errors and typed results throughout.
//
// The two failure channels are deliberately asymmetric. A routing failure — a method the
// router does not serve, or a named feature the server has not registered — is a Go error
// (core.ErrMethodNotFound) so the caller drives the -32601 wire mapping. A failure that a
// registered handler raises is not a routing failure: the request was served and the handler
// ran, so it is converted here into a JSON-RPC error response carrying core.CodeInternalError
// (-32603) and a fixed message that leaks no handler internals (T046).
//
// Capability gating — rejecting a request for a feature the server does not offer at all — is
// deliberately not this router's job: it belongs to the validate surface and Capabilities()
// (T048/T049), per the user-approved "Phase 3 -32601 scope decision" recorded in tasks.md.
// The router serves a method it has a handler for and reports only the unserved-method
// default.

// dispatch routes one decoded modern-era request to the registered feature that serves it
// and returns the JSON-RPC response to send. A method the router does not serve returns a nil
// response and core.ErrMethodNotFound, which the caller maps to the JSON-RPC -32601 code
// (FR-015, V5). A success returns a correlated JSON-RPC 2.0 result response.
func (s *Server) dispatch(ctx context.Context, req *core.Request) (*core.Response, error) {
	switch req.Method {
	case "tools/call":
		return s.dispatchToolsCall(ctx, req)
	case "tools/list":
		return s.dispatchToolsList(req)
	case "resources/list":
		return s.dispatchResourcesList(req)
	case "resources/read":
		return s.dispatchResourcesRead(ctx, req)
	case "prompts/list":
		return s.dispatchPromptsList(req)
	case "prompts/get":
		return s.dispatchPromptsGet(ctx, req)
	case "server/discover":
		return s.dispatchDiscover(req)
	default:
		return nil, core.ErrMethodNotFound
	}
}

// dispatchToolsCall routes a tools/call to the handler registered for the named tool. An
// unregistered name has no handler, so the operation is unserved and reported with
// core.ErrMethodNotFound, exactly like a method the router does not know.
func (s *Server) dispatchToolsCall(ctx context.Context, req *core.Request) (*core.Response, error) {
	var call core.ToolCall
	if err := json.Unmarshal(req.Params, &call); err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInvalidParams, "invalid params"), nil
	}
	rt, ok := s.tools[call.Name]
	if !ok {
		return nil, core.ErrMethodNotFound
	}
	result, err := rt.handler(ctx, &call)
	if err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInternalError, "internal error"), nil
	}
	return jsonRPCSuccessResponse(req.ID, result)
}

// dispatchToolsList answers tools/list with the registered tool definitions under the
// documented result member.
func (s *Server) dispatchToolsList(req *core.Request) (*core.Response, error) {
	defs := make([]core.ToolDefinition, 0, len(s.tools))
	for _, rt := range s.tools {
		defs = append(defs, rt.def)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	return jsonRPCSuccessResponse(req.ID, struct {
		Tools []core.ToolDefinition `json:"tools"`
	}{Tools: defs})
}

// dispatchResourcesList answers resources/list with the registered resource definitions under
// the documented result member.
func (s *Server) dispatchResourcesList(req *core.Request) (*core.Response, error) {
	defs := make([]core.ResourceDefinition, 0, len(s.resources))
	for _, rr := range s.resources {
		defs = append(defs, rr.def)
	}
	sort.Slice(defs, func(i, j int) bool { return resourceSortKey(defs[i]) < resourceSortKey(defs[j]) })
	return jsonRPCSuccessResponse(req.ID, struct {
		Resources []core.ResourceDefinition `json:"resources"`
	}{Resources: defs})
}

// resourceSortKey is a resource definition's stable ordering key in a list result — its URI,
// or its URITemplate for a template. It is only a sort key, never a lookup or a wire value.
func resourceSortKey(def core.ResourceDefinition) string {
	if def.URI != "" {
		return def.URI
	}
	return def.URITemplate
}

// dispatchResourcesRead routes a resources/read to the handler registered for the requested
// URI. An unregistered URI has no handler, so the operation is unserved and reported with
// core.ErrMethodNotFound.
func (s *Server) dispatchResourcesRead(ctx context.Context, req *core.Request) (*core.Response, error) {
	var read core.ResourceRead
	if err := json.Unmarshal(req.Params, &read); err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInvalidParams, "invalid params"), nil
	}
	rr, ok := s.resources[read.URI]
	if !ok {
		return nil, core.ErrMethodNotFound
	}
	result, err := rr.handler(ctx, &read)
	if err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInternalError, "internal error"), nil
	}
	return jsonRPCSuccessResponse(req.ID, result)
}

// dispatchPromptsList answers prompts/list with the registered prompt definitions under the
// documented result member.
func (s *Server) dispatchPromptsList(req *core.Request) (*core.Response, error) {
	defs := make([]core.PromptDefinition, 0, len(s.prompts))
	for _, rp := range s.prompts {
		defs = append(defs, rp.def)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	return jsonRPCSuccessResponse(req.ID, struct {
		Prompts []core.PromptDefinition `json:"prompts"`
	}{Prompts: defs})
}

// dispatchPromptsGet routes a prompts/get to the handler registered for the named prompt. An
// unregistered name has no handler, so the operation is unserved and reported with
// core.ErrMethodNotFound.
func (s *Server) dispatchPromptsGet(ctx context.Context, req *core.Request) (*core.Response, error) {
	var get core.PromptGet
	if err := json.Unmarshal(req.Params, &get); err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInvalidParams, "invalid params"), nil
	}
	rp, ok := s.prompts[get.Name]
	if !ok {
		return nil, core.ErrMethodNotFound
	}
	result, err := rp.handler(ctx, &get)
	if err != nil {
		return jsonRPCErrorResponse(req.ID, core.CodeInternalError, "internal error"), nil
	}
	return jsonRPCSuccessResponse(req.ID, result)
}

// jsonRPCSuccessResponse builds the correlated JSON-RPC 2.0 success response for result. A
// value that cannot be marshalled is reported as an internal error response instead — the
// SDK's own result types always marshal, so this is defensive.
func jsonRPCSuccessResponse(id core.ID, result any) (*core.Response, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return jsonRPCErrorResponse(id, core.CodeInternalError, "internal error"), nil
	}
	return &core.Response{JSONRPC: "2.0", ID: id, Result: raw}, nil
}

// jsonRPCErrorResponse builds the correlated JSON-RPC 2.0 error response for code and message.
// Exactly one of result/error is set (V2); message is a fixed, non-diagnostic string that never
// carries handler internals.
func jsonRPCErrorResponse(id core.ID, code int, message string) *core.Response {
	return &core.Response{JSONRPC: "2.0", ID: id, Error: &core.Error{Code: code, Message: message}}
}
