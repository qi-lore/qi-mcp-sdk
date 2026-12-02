package core

// This file implements the registration value types from data-model.md Sections 4-6 — the
// tool, resource, and prompt definitions a caller hands to the server registration surface
// (FR-013). They live in core, not server, so that the definition of each feature is shared
// by every package that consumes it and a registration cannot drift from the wire shape;
// server owns the name rules and uniqueness checks that validate them (contracts/core-api.md
// "Name rules and uniqueness").

// ToolDefinition is a callable operation (FR-013, FR-015). Name is the tool's identifier: it
// must satisfy the MCP tool name rules and be unique within one server, and a violation
// fails at registration rather than being normalized. InputSchema is required and bounds the
// arguments a call may carry (FR-008); OutputSchema is optional.
//
// It is not safe for concurrent mutation; the caller owns its lifetime.
type ToolDefinition struct {
	Name         string      `json:"name"` // MUST satisfy MCP tool name rules (FR-013)
	Description  string      `json:"description,omitempty"`
	InputSchema  *JSONSchema `json:"inputSchema"`            // required; bounded validation (FR-008, R-007)
	OutputSchema *JSONSchema `json:"outputSchema,omitempty"` // optional
}

// ResourceDefinition is a readable data source (FR-013, FR-015). Exactly one of URI or
// URITemplate is set: URI identifies a fixed resource and URITemplate (RFC 6570 shape) a
// parameterised one. That identifier — not Name — is the resource's uniqueness key, because
// MCP addresses resources by URI; Name is only a display label and is not validated as an
// identifier (research R-019).
//
// It is not safe for concurrent mutation; the caller owns its lifetime.
type ResourceDefinition struct {
	URI         string `json:"uri,omitempty"`         // fixed URI
	URITemplate string `json:"uriTemplate,omitempty"` // templated URI (RFC 6570 shape)
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"` // declared media type
}

// PromptDefinition is a reusable templated message (FR-013, FR-015). Name is the prompt's
// identifier: it must satisfy the MCP prompt name rules and be unique within one server, and
// a violation fails at registration rather than being normalized. Arguments declares the
// parameters a caller may supply when requesting the prompt.
//
// It is not safe for concurrent mutation; the caller owns its lifetime.
type PromptDefinition struct {
	Name        string           `json:"name"` // MUST satisfy MCP prompt name rules (FR-013)
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// PromptArgument is one declared prompt parameter. Required marks whether a caller must
// supply the argument when the prompt is requested; it is omitted from the wire when false
// so an optional argument costs nothing.
//
// It is not safe for concurrent mutation; the caller owns its lifetime.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}
