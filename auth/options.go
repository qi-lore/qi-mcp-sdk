package auth

import (
	"net/http"
	"time"
)

type config struct {
	issuer      string
	audience    string
	resource    string
	clockSkew   time.Duration
	httpClient  *http.Client
	keyCacheTTL time.Duration
	algorithms  map[string]bool
}

// Option configures the default validator.
type Option func(*config)

// WithIssuer sets the required iss value.
func WithIssuer(issuer string) Option {
	return func(c *config) { c.issuer = issuer }
}

// WithAudience sets the required aud value.
func WithAudience(audience string) Option {
	return func(c *config) { c.audience = audience }
}

// WithResource sets the endpoint's canonical resource for RFC 8707 matching.
func WithResource(resource string) Option {
	return func(c *config) { c.resource = resource }
}

// WithClockSkew sets the tolerance applied to exp and nbf.
// The default is one minute.
func WithClockSkew(d time.Duration) Option {
	return func(c *config) { c.clockSkew = d }
}

// WithHTTPClient sets the client used to fetch published keys.
func WithHTTPClient(c *http.Client) Option {
	return func(cfg *config) { cfg.httpClient = c }
}

// WithKeyCacheTTL bounds how long fetched keys are cached before a refresh.
func WithKeyCacheTTL(d time.Duration) Option {
	return func(c *config) { c.keyCacheTTL = d }
}

// WithAlgorithms overrides the default algorithm allowlist.
// Any algorithm outside the configured set, including "none", is rejected.
func WithAlgorithms(alg ...string) Option {
	return func(c *config) {
		c.algorithms = make(map[string]bool, len(alg))
		for _, a := range alg {
			c.algorithms[a] = true
		}
	}
}
