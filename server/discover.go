package server

import "github.com/qi-lore/qi-mcp-sdk/core"

// This file implements capability advertisement and the modern-era server/discover entry
// point from contracts/core-api.md ("Package server") and wire-protocol.md Section 3:
// Capabilities() is the server's advertised feature set, derived from the current
// registrations (FR-014), and the server/discover handler wraps it together with the
// supported revision set, the server identity, and the required cache members into the one
// result a modern client reads to learn what the server offers and which revision to speak —
// with no initialize handshake (FR-004). Routing it through (*Server).dispatch lives in
// dispatch.go, alongside the six feature methods.

// Capabilities returns the capabilities advertised in server/discover results, derived from
// the current registrations (FR-014; contracts/core-api.md "Package server"). A feature
// member is present iff at least one of its kind is registered, so an absent member means the
// feature is not offered and a client never expects an operation the server cannot serve. The
// sub-capability flags (listChanged, subscribe) are left unset: the server offers no
// change-notification mechanism, so advertising one would be a claim it cannot honour.
//
// The returned value is a snapshot of the registrations at the time of the call; mutating it
// does not affect the server. It is not safe to call concurrently with a registration, which
// a caller does before serving (core-api.md "Package server").
func (s *Server) Capabilities() core.ServerCapabilities {
	var caps core.ServerCapabilities
	if len(s.tools) > 0 {
		caps.Tools = &core.ToolsCapability{}
	}
	if len(s.resources) > 0 {
		caps.Resources = &core.ResourcesCapability{}
	}
	if len(s.prompts) > 0 {
		caps.Prompts = &core.PromptsCapability{}
	}
	return caps
}

// discoverCacheTTLMs and discoverCacheScope are the cache members every server/discover
// result must carry (wire-protocol.md Section 3: ttlMs and cacheScope are required of every
// cacheable result). The SDK exposes no option to tune them. A ttlMs of 0 — "immediately
// stale" — keeps a client from acting on a cached descriptor: the server has no
// change-notification mechanism to invalidate one when it registers a feature. cacheScope is
// "public" because a descriptor carries only server-global data, never anything specific to
// an authorization context.
const (
	discoverCacheTTLMs = 0
	discoverCacheScope = "public"
)

// discoverResultType is the result object server/discover returns (wire-protocol.md Section
// 3.2). It is this package's own server-side wire shape, not part of the public Go surface —
// a client decodes the result into its own typed DiscoverResult (contracts/core-api.md,
// "Package client") — so it is unexported and never leaves this package. Server identity is
// nested at _meta["io.modelcontextprotocol/serverInfo"], never a top-level member (T008).
type discoverResultType struct {
	ResultType        core.ResultType         `json:"resultType"`
	SupportedVersions []string                `json:"supportedVersions"`
	Capabilities      core.ServerCapabilities `json:"capabilities"`
	Meta              discoverResultMeta      `json:"_meta"`
	TTLMs             int                     `json:"ttlMs"`
	CacheScope        string                  `json:"cacheScope"`
}

// discoverResultMeta is the discover result's _meta, whose only member is the server
// identity (T008: identity travels at result._meta["io.modelcontextprotocol/serverInfo"]).
type discoverResultMeta struct {
	ServerInfo core.Implementation `json:"io.modelcontextprotocol/serverInfo"`
}

// dispatchDiscover answers server/discover with the server's descriptor (FR-004, FR-014).
// Discovery is self-contained: the request's params carry only the required per-request
// _meta, which the validate surface checks before dispatch (T049), so this handler reads no
// connection state and performs no handshake, and a freshly constructed server answers it.
func (s *Server) dispatchDiscover(req *core.Request) (*core.Response, error) {
	return jsonRPCSuccessResponse(req.ID, discoverResultType{
		ResultType:        core.ResultComplete,
		SupportedVersions: core.SupportedVersions(s.cfg.era),
		Capabilities:      s.Capabilities(),
		Meta: discoverResultMeta{
			ServerInfo: s.cfg.impl,
		},
		TTLMs:      discoverCacheTTLMs,
		CacheScope: discoverCacheScope,
	})
}
