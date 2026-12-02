package server

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file is the red half of T047: it pins FR-004 and FR-014 — a modern-era
// server/discover answers with the supported revision set, the server's identity, the
// capabilities derived from the current registrations, and the required cache members,
// all with no prior initialize exchange. It is written before server/discover.go (T048)
// exists, so it is expected to fail to compile until that task lands: the only missing
// identifier is the exported capability accessor
//
//	func (s *Server) Capabilities() core.ServerCapabilities
//
// which T048 implements against exactly this surface (contracts/core-api.md, "Package
// server"), together with routing server/discover through the router T046 already built.
//
// The rules it pins, quoted from the contracts:
//
//   - FR-004: "Servers MUST implement server/discover. The SDK MUST NOT require the
//     initialize handshake for modern-era operation."
//   - FR-014: "The server MUST advertise capabilities in server/discover results."
//   - contracts/core-api.md, "Package server": "Capabilities returns the capabilities
//     advertised in server/discover results, derived from the current registrations
//     (FR-014)."
//   - contracts/wire-protocol.md Section 3, as verified by T008: the supported revision set
//     travels in the member `supportedVersions` (not `supportedProtocolVersions`); server
//     identity travels at `result._meta["io.modelcontextprotocol/serverInfo"]` with no
//     top-level `serverInfo`; `ttlMs` and `cacheScope` are required members of every
//     cacheable result; and there is no top-level `protocolVersion` result member.
//
// The requests here are well-formed modern-era requests carrying the required _meta.
// Rejecting a request that omits it belongs to the validate surface (T049/T050), which runs
// before dispatch; this file exercises discovery only. No initialize handshake is ever
// performed — modern-era discovery is self-contained — and the helper below makes that
// explicit by requiring a discover request to carry nothing but the per-request _meta.

// Wire member names this file pins. They are test-local because only server/discover.go
// (T048) emits them and no shared constant names them; asserting the spellings from the
// wire is deliberate, so a drift on either side — the emitter or the contract — fails here.
//
// `instructions` is a T008-confirmed optional member (wire-protocol.md Section 3.2); the
// server surface has no option to set one, so it is not asserted. The three names prefixed
// "old" are the ones the revision does NOT use, asserted absent to pin the T008 corrections.
const (
	discoverMethodName           = "server/discover"
	discoverMemberMeta           = "_meta"
	discoverMemberResultType     = "resultType"
	discoverMemberVersions       = "supportedVersions"
	discoverMemberCapabilities   = "capabilities"
	discoverMemberTTL            = "ttlMs"
	discoverMemberCacheScope     = "cacheScope"
	discoverMetaServerInfo       = "io.modelcontextprotocol/serverInfo"
	discoverMemberOldVersions    = "supportedProtocolVersions"
	discoverMemberTopServerInfo  = "serverInfo"
	discoverMemberTopProtocolVer = "protocolVersion"
)

// discoverResult dispatches one well-formed modern-era server/discover request to srv and
// returns the decoded result object. It reuses dispatchRequest and metaMember from
// dispatch_test.go (same package) and builds the request with the per-request _meta alone,
// then requires exactly that: discovery must be self-contained, with no initialize exchange
// before it (FR-004).
func discoverResult(t *testing.T, srv *Server) map[string]json.RawMessage {
	t.Helper()

	req := dispatchRequest(discoverMethodName, `{`+metaMember+`}`)
	params := decodeObject(t, req.Params)
	if names := sortedKeys(params); len(names) != 1 || names[0] != discoverMemberMeta {
		t.Fatalf("discover request params carry %v, want only %q: modern discovery is self-contained and needs no handshake", names, discoverMemberMeta)
	}

	resp, err := srv.dispatch(context.Background(), req)
	if err != nil {
		t.Fatalf("dispatch(server/discover) = %v, want nil", err)
	}
	return decodeObject(t, wantSuccessResult(t, req, resp))
}

// decodeObject decodes a JSON object into its member map, failing the test — with the raw
// bytes — when the value is not an object.
func decodeObject(t *testing.T, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatalf("value %s is not a JSON object: %v", raw, err)
	}
	return members
}

// sortedKeys returns a JSON object's member names in a stable order, so a failure message
// lists what was actually present rather than a randomised map iteration order.
func sortedKeys(members map[string]json.RawMessage) []string {
	names := make([]string, 0, len(members))
	for name := range members {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestCapabilitiesAreDerivedFromRegistrations pins FR-014 and contracts/core-api.md:
// Capabilities() reports a feature only when at least one of its kind is registered, so an
// absent member means the feature is not offered. The table covers the empty server and each
// kind alone, then all three together, so no member is ever invented for an unregistered
// feature and none is dropped once a feature exists.
func TestCapabilitiesAreDerivedFromRegistrations(t *testing.T) {
	cases := []struct {
		name      string
		register  func(*Server) error
		wantTools bool
		wantRes   bool
		wantProm  bool
	}{
		{name: "none registered"},
		{
			name: "a tool only",
			register: func(s *Server) error {
				return s.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler)
			},
			wantTools: true,
		},
		{
			name: "a resource only",
			register: func(s *Server) error {
				return s.RegisterResource(core.ResourceDefinition{URI: "file:///doc", Name: "doc"}, testResourceHandler)
			},
			wantRes: true,
		},
		{
			name: "a prompt only",
			register: func(s *Server) error {
				return s.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler)
			},
			wantProm: true,
		},
		{
			name: "all three",
			register: func(s *Server) error {
				if err := s.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
					return err
				}
				if err := s.RegisterResource(core.ResourceDefinition{URI: "file:///doc", Name: "doc"}, testResourceHandler); err != nil {
					return err
				}
				return s.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler)
			},
			wantTools: true,
			wantRes:   true,
			wantProm:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := New()
			if tc.register != nil {
				if err := tc.register(srv); err != nil {
					t.Fatalf("registering the feature under test = %v, want nil", err)
				}
			}

			got := srv.Capabilities()
			if (got.Tools != nil) != tc.wantTools {
				t.Errorf("Capabilities().Tools present = %v, want %v (only a registered feature is advertised, FR-014)", got.Tools != nil, tc.wantTools)
			}
			if (got.Resources != nil) != tc.wantRes {
				t.Errorf("Capabilities().Resources present = %v, want %v (only a registered feature is advertised, FR-014)", got.Resources != nil, tc.wantRes)
			}
			if (got.Prompts != nil) != tc.wantProm {
				t.Errorf("Capabilities().Prompts present = %v, want %v (only a registered feature is advertised, FR-014)", got.Prompts != nil, tc.wantProm)
			}
		})
	}
}

// TestDiscoverAdvertisesRegisteredCapabilities pins FR-014 on the wire: the discover result's
// capabilities member advertises the feature kinds the server has registered and omits the
// rest, so a client can tell which operations the server offers. The server registers a tool
// and a prompt but no resource, so a member invented for an unregistered feature is caught
// alongside a dropped one.
func TestDiscoverAdvertisesRegisteredCapabilities(t *testing.T) {
	srv := New()
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}
	if err := srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler); err != nil {
		t.Fatalf("RegisterPrompt(greet) = %v, want nil", err)
	}

	result := discoverResult(t, srv)

	rawCaps, ok := result[discoverMemberCapabilities]
	if !ok {
		t.Fatalf("discover result has no %q member (members: %v)", discoverMemberCapabilities, sortedKeys(result))
	}
	caps := decodeObject(t, rawCaps)
	if _, ok := caps["tools"]; !ok {
		t.Errorf("capabilities %v omit \"tools\", want the registered tool advertised (FR-014)", sortedKeys(caps))
	}
	if _, ok := caps["prompts"]; !ok {
		t.Errorf("capabilities %v omit \"prompts\", want the registered prompt advertised (FR-014)", sortedKeys(caps))
	}
	if _, ok := caps["resources"]; ok {
		t.Errorf("capabilities %v advertise \"resources\", want none: no resource is registered (FR-014)", sortedKeys(caps))
	}
}

// TestDiscoverResultCarriesIdentityVersionsAndCacheMembers pins the T008-verified
// server/discover result shape (wire-protocol.md Section 3): resultType is "complete";
// supportedVersions carries exactly the modern revision under its own name; server identity
// sits at result._meta["io.modelcontextprotocol/serverInfo"] with no top-level serverInfo;
// and the required cache members ttlMs and cacheScope are present and well-formed. It also
// pins that the revision's rejected names — supportedProtocolVersions and a top-level
// protocolVersion — are absent, so the T008 corrections cannot silently regress.
func TestDiscoverResultCarriesIdentityVersionsAndCacheMembers(t *testing.T) {
	const (
		wantName    = "echo-server"
		wantVersion = "0.1.0"
	)

	srv := New(WithImplementation(core.Implementation{Name: wantName, Version: wantVersion}))
	if err := srv.RegisterTool(core.ToolDefinition{Name: "echo", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(echo) = %v, want nil", err)
	}

	result := discoverResult(t, srv)

	// resultType: a successful terminal result carries "complete" (wire-protocol.md Section 4).
	var resultType string
	if err := json.Unmarshal(result[discoverMemberResultType], &resultType); err != nil {
		t.Fatalf("%q = %s, want the string \"complete\": %v", discoverMemberResultType, result[discoverMemberResultType], err)
	}
	if want := string(core.ResultComplete); resultType != want {
		t.Errorf("%s = %q, want %q", discoverMemberResultType, resultType, want)
	}

	// supportedVersions (T008): exactly the modern revision, under the revision's own name.
	var versions []string
	if err := json.Unmarshal(result[discoverMemberVersions], &versions); err != nil {
		t.Fatalf("%q = %s, want a JSON array of strings: %v", discoverMemberVersions, result[discoverMemberVersions], err)
	}
	if want := []string{core.ProtocolVersionModern}; !slices.Equal(versions, want) {
		t.Errorf("%s = %v, want %v", discoverMemberVersions, versions, want)
	}
	if _, ok := result[discoverMemberOldVersions]; ok {
		t.Errorf("discover result carries %q = %s, want none: the revision names the member %q (T008)", discoverMemberOldVersions, result[discoverMemberOldVersions], discoverMemberVersions)
	}

	// Server identity travels in the result's _meta, not as a top-level member (T008).
	rawMeta, ok := result[discoverMemberMeta]
	if !ok {
		t.Fatalf("discover result has no %q member (members: %v)", discoverMemberMeta, sortedKeys(result))
	}
	meta := decodeObject(t, rawMeta)
	rawInfo, ok := meta[discoverMetaServerInfo]
	if !ok {
		t.Fatalf("result %q has no %q member (members: %v)", discoverMemberMeta, discoverMetaServerInfo, sortedKeys(meta))
	}
	var info core.Implementation
	if err := json.Unmarshal(rawInfo, &info); err != nil {
		t.Fatalf("%s is not an implementation object: %v", discoverMetaServerInfo, err)
	}
	if info.Name != wantName || info.Version != wantVersion {
		t.Errorf("%s = %+v, want name %q version %q", discoverMetaServerInfo, info, wantName, wantVersion)
	}
	if _, ok := result[discoverMemberTopServerInfo]; ok {
		t.Errorf("discover result carries a top-level %q = %s, want identity only at _meta[%q] (T008)", discoverMemberTopServerInfo, result[discoverMemberTopServerInfo], discoverMetaServerInfo)
	}
	if _, ok := result[discoverMemberTopProtocolVer]; ok {
		t.Errorf("discover result carries a top-level %q = %s, want none: the revision has no such member and version travels in request _meta (T008)", discoverMemberTopProtocolVer, result[discoverMemberTopProtocolVer])
	}

	// Cache members are required on every cacheable result (wire-protocol.md Section 3):
	// ttlMs is a non-negative number of milliseconds, cacheScope is "public" or "private".
	rawTTL, ok := result[discoverMemberTTL]
	if !ok {
		t.Fatalf("discover result has no %q member (members: %v), want the required cache member", discoverMemberTTL, sortedKeys(result))
	}
	var ttl float64
	if err := json.Unmarshal(rawTTL, &ttl); err != nil {
		t.Fatalf("%q = %s, want a non-negative number: %v", discoverMemberTTL, rawTTL, err)
	}
	if ttl < 0 {
		t.Errorf("%s = %v, want a non-negative number of milliseconds", discoverMemberTTL, ttl)
	}
	var scope string
	if err := json.Unmarshal(result[discoverMemberCacheScope], &scope); err != nil {
		t.Fatalf("%q = %s, want the string \"public\" or \"private\": %v", discoverMemberCacheScope, result[discoverMemberCacheScope], err)
	}
	if scope != "public" && scope != "private" {
		t.Errorf("%s = %q, want %q or %q", discoverMemberCacheScope, scope, "public", "private")
	}
}

// TestDiscoverRequiresNoInitializeHandshake pins FR-004's "MUST NOT require the initialize
// handshake for modern-era operation": a freshly constructed server that has received no
// message of any kind answers server/discover with a result. The helper additionally requires
// the discover request to carry only the per-request _meta, so no handshake member can even be
// part of the exchange.
func TestDiscoverRequiresNoInitializeHandshake(t *testing.T) {
	srv := New() // freshly constructed: no initialize, no initialized, no prior request

	result := discoverResult(t, srv)
	if _, ok := result[discoverMemberVersions]; !ok {
		t.Fatalf("discover on a fresh server carried no %q member (members: %v), want a result with no handshake performed", discoverMemberVersions, sortedKeys(result))
	}
}

// TestDiscoverOnEmptyServerAdvertisesNoFeatures is T048's own addition, pinning on the wire the
// case T047's Capabilities() table covers only in memory. A server with nothing registered must
// answer server/discover with a present, empty capabilities object, so a client learns from the
// result itself that the server offers no tools, resources, or prompts (FR-014: an absent member
// means the feature is not offered; an empty object means none are). The result's _meta carries
// the server identity as an object in every result (wire-protocol.md Section 3.2), so it is
// asserted present here for the zero-value implementation a fresh server carries.
func TestDiscoverOnEmptyServerAdvertisesNoFeatures(t *testing.T) {
	srv := New() // no tool, resource, or prompt registered

	result := discoverResult(t, srv)

	rawCaps, ok := result[discoverMemberCapabilities]
	if !ok {
		t.Fatalf("discover result has no %q member (members: %v), want an (empty) capabilities object", discoverMemberCapabilities, sortedKeys(result))
	}
	caps := decodeObject(t, rawCaps)
	if len(caps) != 0 {
		t.Errorf("capabilities %v advertise a feature, want none: no tool, resource, or prompt is registered (FR-014)", sortedKeys(caps))
	}

	rawMeta, ok := result[discoverMemberMeta]
	if !ok {
		t.Fatalf("discover result has no %q member (members: %v)", discoverMemberMeta, sortedKeys(result))
	}
	if _, ok := decodeObject(t, rawMeta)[discoverMetaServerInfo]; !ok {
		t.Errorf("result %q omits %q, want the server identity present in every result", discoverMemberMeta, discoverMetaServerInfo)
	}
}
