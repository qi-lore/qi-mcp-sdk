package auth

import (
	"context"
	"crypto"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

const (
	defaultClockSkew   = time.Minute
	defaultKeyCacheTTL = 5 * time.Minute
	defaultHTTPTimeout = 10 * time.Second
)

var defaultAlgorithms = map[string]bool{
	"RS256": true, "RS384": true, "RS512": true,
	"PS256": true, "PS384": true, "PS512": true,
	"ES256": true, "ES384": true, "ES512": true,
	"EdDSA": true,
}

type validator struct {
	cfg *config

	refreshMu sync.Mutex

	mu        sync.RWMutex
	keys      map[string]crypto.PublicKey
	fetchedAt time.Time

	jwksURI     string
	jwksURIOnce bool
}

// DefaultValidator returns the standard-library JWKS/JWT validator.
// It verifies the signature against the issuer's published keys,
// checks issuer, audience, expiry, and RFC 8707 resource matching.
// It is safe for concurrent use.
func DefaultValidator(opts ...Option) (core.TokenValidator, error) {
	cfg := &config{
		clockSkew:   defaultClockSkew,
		keyCacheTTL: defaultKeyCacheTTL,
		algorithms:  cloneAlgorithms(defaultAlgorithms),
	}
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.issuer == "" {
		return nil, fmt.Errorf("auth: issuer is required")
	}
	if cfg.httpClient == nil {
		cfg.httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if cfg.keyCacheTTL <= 0 {
		cfg.keyCacheTTL = defaultKeyCacheTTL
	}
	if cfg.clockSkew < 0 {
		cfg.clockSkew = 0
	}
	if len(cfg.algorithms) == 0 {
		cfg.algorithms = cloneAlgorithms(defaultAlgorithms)
	}
	for alg := range cfg.algorithms {
		if !supportedAlgorithm(alg) {
			return nil, fmt.Errorf("auth: unsupported algorithm %q", alg)
		}
	}
	return &validator{cfg: cfg, keys: make(map[string]crypto.PublicKey)}, nil
}

func (v *validator) Validate(ctx context.Context, token string, resource string) error {
	header, claims, signingInput, signature, err := parseCompactJWT(token)
	if err != nil {
		return newAuthError("malformed token")
	}
	if header.Alg == "none" || !v.cfg.algorithms[header.Alg] {
		return newAuthError("algorithm not allowed")
	}

	key, err := v.keyFor(ctx, header.Kid)
	if err != nil {
		return err
	}
	if err := verifySignature(header.Alg, key, signingInput, signature); err != nil {
		return newAuthError("invalid signature")
	}

	expectedResource := resource
	if expectedResource == "" {
		expectedResource = v.cfg.resource
	}
	return v.validateClaims(claims, expectedResource)
}

func (v *validator) validateClaims(claims jwtClaims, expectedResource string) error {
	if claims.Issuer != v.cfg.issuer {
		return newAuthError("wrong issuer")
	}

	now := time.Now()
	skew := v.cfg.clockSkew

	exp, ok := numberToInt64(claims.Expiry)
	if !ok {
		return newAuthError("missing exp")
	}
	if now.After(time.Unix(exp, 0).Add(skew)) {
		return newAuthError("expired")
	}

	if nbf, ok := numberToInt64(claims.NotBefore); ok {
		if now.Add(skew).Before(time.Unix(nbf, 0)) {
			return newAuthError("not yet valid")
		}
	}

	if v.cfg.audience != "" {
		audiences := parseStringOrSlice(claims.Audience)
		if !containsString(audiences, v.cfg.audience) && claims.AuthorizedParty != v.cfg.audience {
			return newAuthError("wrong audience")
		}
	}

	if expectedResource != "" && !matchResource(claims, expectedResource) {
		return newAuthError("wrong resource")
	}
	return nil
}

func cloneAlgorithms(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func supportedAlgorithm(alg string) bool {
	return defaultAlgorithms[alg]
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
