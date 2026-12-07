package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"
)

type jwkSet struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (v *validator) keyFor(ctx context.Context, kid string) (crypto.PublicKey, error) {
	if key, ok := v.lookupCached(kid); ok {
		return key, nil
	}

	v.refreshMu.Lock()
	defer v.refreshMu.Unlock()

	// Double-check after acquiring the refresh lock.
	if key, ok := v.lookupCached(kid); ok {
		return key, nil
	}

	keys, err := v.fetchKeys(ctx)
	if err != nil {
		return nil, newAuthError("unable to fetch signing keys")
	}

	v.mu.Lock()
	v.keys = keys
	v.fetchedAt = time.Now()
	v.mu.Unlock()

	if kid == "" {
		if len(keys) == 1 {
			for _, key := range keys {
				return key, nil
			}
		}
		return nil, newAuthError("missing key id")
	}
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	return nil, newAuthError("unknown key")
}

func (v *validator) lookupCached(kid string) (crypto.PublicKey, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	if len(v.keys) == 0 || time.Since(v.fetchedAt) >= v.cfg.keyCacheTTL {
		return nil, false
	}
	if kid != "" {
		key, ok := v.keys[kid]
		return key, ok
	}
	if len(v.keys) == 1 {
		for _, key := range v.keys {
			return key, true
		}
	}
	return nil, false
}

func (v *validator) fetchKeys(ctx context.Context) (map[string]crypto.PublicKey, error) {
	uri, err := v.jwksEndpoint(ctx)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.cfg.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth: JWKS endpoint returned %d", resp.StatusCode)
	}

	var set jwkSet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, err
	}

	keys := make(map[string]crypto.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		pub, err := k.publicKey()
		if err != nil {
			continue
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("auth: JWKS contained no usable signing keys")
	}
	return keys, nil
}

func (v *validator) jwksEndpoint(ctx context.Context) (string, error) {
	if v.jwksURIOnce {
		return v.jwksURI, nil
	}

	// Try OIDC discovery first.
	discovery := strings.TrimRight(v.cfg.issuer, "/") + "/.well-known/openid-configuration"
	if uri := fetchJWKSURI(ctx, v.cfg.httpClient, discovery); uri != "" {
		v.jwksURI = uri
		v.jwksURIOnce = true
		return uri, nil
	}

	// Fallback to the common JWKS location.
	v.jwksURI = strings.TrimRight(v.cfg.issuer, "/") + "/.well-known/jwks.json"
	v.jwksURIOnce = true
	return v.jwksURI, nil
}

func fetchJWKSURI(ctx context.Context, client *http.Client, discoveryURL string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var cfg struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cfg); err != nil {
		return ""
	}
	return cfg.JWKSURI
}

func (k jwk) publicKey() (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		n, err := decodeBigInt(k.N)
		if err != nil {
			return nil, err
		}
		e, err := decodeBigInt(k.E)
		if err != nil {
			return nil, err
		}
		if !e.IsInt64() {
			return nil, fmt.Errorf("auth: RSA exponent too large")
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil

	case "EC":
		curve, ok := curveFor(k.Crv)
		if !ok {
			return nil, fmt.Errorf("auth: unsupported EC curve %q", k.Crv)
		}
		x, err := decodeBigInt(k.X)
		if err != nil {
			return nil, err
		}
		y, err := decodeBigInt(k.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil

	case "OKP":
		if k.Crv != "Ed25519" {
			return nil, fmt.Errorf("auth: unsupported OKP curve %q", k.Crv)
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		if len(x) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("auth: invalid Ed25519 key length")
		}
		return ed25519.PublicKey(x), nil

	default:
		return nil, fmt.Errorf("auth: unsupported key type %q", k.Kty)
	}
}

func decodeBigInt(s string) (*big.Int, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return new(big.Int).SetBytes(b), nil
}

func curveFor(name string) (elliptic.Curve, bool) {
	switch name {
	case "P-256":
		return elliptic.P256(), true
	case "P-384":
		return elliptic.P384(), true
	case "P-521":
		return elliptic.P521(), true
	default:
		return nil, false
	}
}
