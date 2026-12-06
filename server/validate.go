package server

import (
	"encoding/json"
	"slices"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file implements the pre-dispatch validation surface from contracts/core-api.md
// ("Package server"): one inbound frame is checked before it is ever dispatched, and a frame
// that is not an acceptable modern-era request is answered with the JSON-RPC error its
// failure class maps to (wire-protocol.md Section 6). The three rejection classes the wire
// contract assigns to this layer are a body that is not valid JSON (-32700), a structurally
// invalid envelope (-32600), and a well-formed request whose params._meta omits a required
// key (-32602); FR-005's unsupported protocol version answers with -32022 and error.data
// carrying requested and supported (wire-protocol.md Section 7.1); and V5's capability-gating
// half rejects an unknown method, or a method naming a feature the server does not offer,
// with -32601 before dispatch (the user-approved "Phase 3 -32601 scope decision", tasks.md).
//
// The one outcome this file deliberately leaves to dispatch is the handler failure: a frame
// the validate surface accepts is dispatched, and a registered handler's non-nil error is
// dispatch's to convert into a -32603 response (T046). Everything rejected here is never
// dispatched, so a rejected frame's request is always nil.

// unsupportedVersionData is the error.data object the unsupported-version answer carries
// (wire-protocol.md Section 7.1): the revision the peer requested and the revisions this
// server accepts for its era.
type unsupportedVersionData struct {
	Supported []string `json:"supported"`
	Requested string   `json:"requested"`
}

// validateFrame validates one inbound JSON-RPC frame before dispatch. It returns the decoded
// request to dispatch when the frame is acceptable, or a JSON-RPC error response with a nil
// request when it must be rejected (exactly one of the two is non-nil). The order follows the
// wire contract: JSON validity (-32700) first, then envelope shape (-32600), then the
// required per-request _meta (-32602), then the protocol version (-32022, FR-005), then
// whether the method is actually served (-32601, V5). Only a frame that clears all of them is
// returned for dispatch (FR-002, FR-005, FR-018, V1, V3, V5).
func (s *Server) validateFrame(frame []byte) (*core.Request, *core.Response) {
	// The parse-error and invalid-request classes are distinct (wire-protocol.md Section 6):
	// a body that is not valid JSON is -32700, while JSON that is valid but does not form a
	// JSON-RPC 2.0 request envelope is -32600. core.Decode alone cannot separate them — a
	// frame like `[]` fails its map-unmarshal for the same reason malformed JSON would — so
	// JSON validity is gated first and the envelope check second.
	if !json.Valid(frame) {
		return nil, jsonRPCErrorResponse(nil, core.CodeParseError, "parse error")
	}

	decoded, err := core.Decode(frame)
	if err != nil {
		return nil, jsonRPCErrorResponse(nil, core.CodeInvalidRequest, "invalid request")
	}
	req, ok := decoded.(*core.Request)
	if !ok {
		// A response frame is not a request this server may dispatch.
		return nil, jsonRPCErrorResponse(nil, core.CodeInvalidRequest, "invalid request")
	}

	// V3/FR-002: every modern-era request carries protocolVersion and clientCapabilities in
	// params._meta, supplied fresh per request. A nil or malformed _meta (including params
	// that is absent, not an object, or misses a key) is the -32602 class.
	var params struct {
		Meta *core.RequestMeta `json:"_meta"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return nil, jsonRPCErrorResponse(req.ID, core.CodeInvalidParams, "invalid params")
	}
	if err := core.ValidateRequestMeta(params.Meta); err != nil {
		return nil, jsonRPCErrorResponse(req.ID, core.CodeInvalidParams, "invalid params")
	}

	// FR-005, wire-protocol.md Section 7.1: a revision this era does not accept is answered
	// with -32022 and error.data carrying both the requested revision and the supported set.
	supported := core.SupportedVersions(s.cfg.era)
	if !slices.Contains(supported, params.Meta.ProtocolVersion) {
		data, err := json.Marshal(unsupportedVersionData{
			Supported: supported,
			Requested: params.Meta.ProtocolVersion,
		})
		if err != nil {
			return nil, jsonRPCErrorResponse(req.ID, core.CodeInternalError, "internal error")
		}
		resp := jsonRPCErrorResponse(req.ID, core.CodeUnsupportedVersion, "Unsupported protocol version")
		resp.Error.Data = data
		return nil, resp
	}

	// V5: an operation whose capability was not advertised is not dispatched. A method the
	// server does not serve at all, or one naming a feature it has not registered, is -32601
	// before dispatch.
	if !s.methodServed(req) {
		return nil, jsonRPCErrorResponse(req.ID, core.CodeMethodNotFound, "method not found")
	}

	return req, nil
}

// methodServed reports whether this server advertises and can serve the request's method for
// the feature it names (FR-014, V5). A feature method is served only when its capability is
// advertised — at least one feature of that kind is registered — and, for a call/read/get
// naming a particular feature, when that name or identifier is registered. server/discover is
// always served: it is the modern entry point a client reads before it expects anything else
// (FR-004). This is the capability-gating half of V5 that the "Phase 3 -32601 scope decision"
// assigns to this layer rather than to the dispatch router.
func (s *Server) methodServed(req *core.Request) bool {
	switch req.Method {
	case "tools/list":
		return len(s.tools) > 0
	case "tools/call":
		var call core.ToolCall
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return false
		}
		_, ok := s.tools[call.Name]
		return ok
	case "resources/list":
		return len(s.resources) > 0
	case "resources/read":
		var read core.ResourceRead
		if err := json.Unmarshal(req.Params, &read); err != nil {
			return false
		}
		_, ok := s.resources[read.URI]
		return ok
	case "prompts/list":
		return len(s.prompts) > 0
	case "prompts/get":
		var get core.PromptGet
		if err := json.Unmarshal(req.Params, &get); err != nil {
			return false
		}
		_, ok := s.prompts[get.Name]
		return ok
	case "server/discover":
		return true
	default:
		return false
	}
}
