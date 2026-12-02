package server

import (
	"context"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file implements the registration surface from contracts/core-api.md Section
// "Package server": RegisterTool, RegisterResource, and RegisterPrompt, with the typed
// handlers they accept. Registration enforces the MCP 2026-07-28 name rules for each feature
// and uniqueness within the server (FR-013, SC-015). A rejected registration never rewrites,
// normalizes, or case-folds a caller-supplied name, and never shadows or replaces an existing
// registration: it returns a *core.RegistrationError and leaves the server unchanged
// (contracts/core-api.md "Name rules and uniqueness").

// ToolHandler answers a tools/call for a registered tool (FR-013, FR-015). A non-nil error
// becomes a JSON-RPC error response when the request is dispatched.
type ToolHandler func(ctx context.Context, call *core.ToolCall) (*core.ToolResult, error)

// ResourceHandler answers a resources/read for a registered resource or template (FR-013,
// FR-015).
type ResourceHandler func(ctx context.Context, read *core.ResourceRead) (*core.ResourceResult, error)

// PromptHandler answers a prompts/get for a registered prompt (FR-013, FR-015).
type PromptHandler func(ctx context.Context, get *core.PromptGet) (*core.PromptResult, error)

// registeredTool pairs a tool definition with the handler that serves it.
type registeredTool struct {
	def     core.ToolDefinition
	handler ToolHandler
}

// registeredResource pairs a resource definition with the handler that serves it. Its map
// key is the resource identifier — the URI, or the URITemplate — never the display name
// (research R-019).
type registeredResource struct {
	def     core.ResourceDefinition
	handler ResourceHandler
}

// registeredPrompt pairs a prompt definition with the handler that serves it.
type registeredPrompt struct {
	def     core.PromptDefinition
	handler PromptHandler
}

// maxMCPNameLength is the MCP 2026-07-28 upper bound on a feature name. The revision's
// server/tools "Tool Names" section states that tool names should be between 1 and 128
// characters inclusive.
const maxMCPNameLength = 128

// validMCPName reports whether name satisfies the MCP 2026-07-28 name rule the SDK enforces
// at registration (FR-013). The rule is the revision's tool-name rule — length 1..128, and
// only ASCII letters, digits, underscore, hyphen, and dot — applied unchanged to tool and
// prompt names, which the revision treats as case-sensitive unique identifiers. It is
// deliberately case-sensitive: the SDK never case-folds a caller-supplied name
// (contracts/core-api.md "Name rules and uniqueness").
func validMCPName(name string) bool {
	if len(name) == 0 || len(name) > maxMCPNameLength {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !isMCPNameChar(name[i]) {
			return false
		}
	}
	return true
}

// isMCPNameChar reports whether c is one of the characters the MCP 2026-07-28 tool-name rule
// admits: an ASCII letter, a digit, underscore, hyphen, or dot. Every allowed character is a
// single byte, so names are scanned byte-wise without decoding.
func isMCPNameChar(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		return true
	case c == '_' || c == '-' || c == '.':
		return true
	default:
		return false
	}
}

// RegisterTool registers a tool. It returns a *core.RegistrationError when the name violates
// the MCP tool name rules (Reason "invalid name") or is already registered (Reason
// "duplicate name"); in either case the previously registered tool is left unchanged
// (FR-013, SC-015). It is not safe to call once serving has started.
func (s *Server) RegisterTool(def core.ToolDefinition, h ToolHandler) error {
	if !validMCPName(def.Name) {
		return &core.RegistrationError{Kind: "tool", Name: def.Name, Reason: "invalid name"}
	}
	if _, ok := s.tools[def.Name]; ok {
		return &core.RegistrationError{Kind: "tool", Name: def.Name, Reason: "duplicate name"}
	}
	s.tools[def.Name] = registeredTool{def: def, handler: h}
	return nil
}

// RegisterResource registers a resource or resource template. A definition must set exactly
// one of URI or URITemplate; otherwise it fails with a *core.RegistrationError (Reason
// "invalid name"). Uniqueness is keyed by that identifier, not by the display name, so two
// resources may share a name but not an identifier (FR-013, V7, research R-019). It is not
// safe to call once serving has started.
func (s *Server) RegisterResource(def core.ResourceDefinition, h ResourceHandler) error {
	key, ok := resourceIdentifier(def)
	if !ok {
		return &core.RegistrationError{Kind: "resource", Name: def.Name, Reason: "invalid name"}
	}
	if _, ok := s.resources[key]; ok {
		return &core.RegistrationError{Kind: "resource", Name: def.Name, Reason: "duplicate name"}
	}
	s.resources[key] = registeredResource{def: def, handler: h}
	return nil
}

// RegisterPrompt registers a prompt. It returns a *core.RegistrationError when the name
// violates the MCP prompt name rules (Reason "invalid name") or is already registered
// (Reason "duplicate name"); in either case the previously registered prompt is left
// unchanged (FR-013, SC-015). It is not safe to call once serving has started.
func (s *Server) RegisterPrompt(def core.PromptDefinition, h PromptHandler) error {
	if !validMCPName(def.Name) {
		return &core.RegistrationError{Kind: "prompt", Name: def.Name, Reason: "invalid name"}
	}
	if _, ok := s.prompts[def.Name]; ok {
		return &core.RegistrationError{Kind: "prompt", Name: def.Name, Reason: "duplicate name"}
	}
	s.prompts[def.Name] = registeredPrompt{def: def, handler: h}
	return nil
}

// resourceIdentifier returns a resource's uniqueness key — its URI, or its URITemplate for a
// template — and reports whether the definition set exactly one of the two (V7). A
// definition that sets neither or both has no single identifier and is rejected. The display
// name is never the key: it is a label and is not validated as an identifier (research
// R-019).
func resourceIdentifier(def core.ResourceDefinition) (string, bool) {
	hasURI := def.URI != ""
	hasTemplate := def.URITemplate != ""
	if hasURI == hasTemplate {
		return "", false
	}
	if hasURI {
		return def.URI, true
	}
	return def.URITemplate, true
}
