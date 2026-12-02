package server

import "github.com/qi-lore/qi-mcp-sdk/core"

// This file implements the server type and its construction surface from
// contracts/core-api.md Section "Package server": Server, New, and the options WithEra,
// WithHooks, WithLogger, and WithImplementation. It holds the construction-time settings
// and the registration tables the register surface (register.go) fills; routing, capability
// advertisement, and request handling are added by later tasks against the same Server.

// Server is an MCP server: it holds the tools, resources, and prompts a caller has
// registered and, once serving, routes requests to them. It owns no goroutines beyond those
// a transport provides. Registration is not safe for concurrent mutation once serving
// starts, so a caller registers everything it offers before calling Serve (core-api.md).
type Server struct {
	cfg config

	tools     map[string]registeredTool
	resources map[string]registeredResource
	prompts   map[string]registeredPrompt
}

// config holds the settings New applies before a Server is usable. Keeping them in one
// struct lets an Option be a plain function over it, so adding a setting is one field and
// one option without changing New's signature (core-api.md "Option").
type config struct {
	era    core.Era
	hooks  []core.Hook
	logger core.Logger
	impl   core.Implementation
}

// Option configures a Server at construction (core-api.md). Options are applied by New in
// the order given, so a later option overrides an earlier one for the same setting.
type Option func(*config)

// WithEra selects the protocol era. The default is core.EraModern; the legacy era is chosen
// explicitly here and is never inferred from observed traffic (FR-051).
func WithEra(e core.Era) Option {
	return func(c *config) { c.era = e }
}

// WithHooks installs middleware hooks, applied request-outermost-first when a request is
// dispatched (FR-017).
func WithHooks(h ...core.Hook) Option {
	return func(c *config) { c.hooks = append(c.hooks, h...) }
}

// WithLogger installs the diagnostics sink. Without it the server is silent, so a stdio
// session's protocol channel is never polluted (FR-057, NFR-011).
func WithLogger(l core.Logger) Option {
	return func(c *config) { c.logger = l }
}

// WithImplementation sets the serverInfo advertised by server/discover (FR-028).
func WithImplementation(i core.Implementation) Option {
	return func(c *config) { c.impl = i }
}

// New constructs a server. It never fails: nothing is validated until a feature is
// registered or Serve is called, so a caller can build a server and then decide what it
// offers (quickstart.md). The default era is core.EraModern.
func New(opts ...Option) *Server {
	c := config{era: core.EraModern}
	for _, opt := range opts {
		opt(&c)
	}
	return &Server{
		cfg:       c,
		tools:     make(map[string]registeredTool),
		resources: make(map[string]registeredResource),
		prompts:   make(map[string]registeredPrompt),
	}
}
