package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// ---------- key generation ----------

func mustRSAKey(tb testing.TB) *rsa.PrivateKey {
	tb.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		tb.Fatal(err)
	}
	return k
}

func mustECDSAKey(tb testing.TB, curve elliptic.Curve) *ecdsa.PrivateKey {
	tb.Helper()
	k, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return k
}

func mustEd25519Key(tb testing.TB) (ed25519.PublicKey, ed25519.PrivateKey) {
	tb.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return pub, priv
}

// ---------- token construction ----------

// makeUnsignedToken builds a compact JWT with an empty signature part.
func makeUnsignedToken(tb testing.TB, header, claims map[string]any) string {
	tb.Helper()
	hb, err := json.Marshal(header)
	if err != nil {
		tb.Fatal(err)
	}
	cb, err := json.Marshal(claims)
	if err != nil {
		tb.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(hb) + "." +
		base64.RawURLEncoding.EncodeToString(cb) + "."
}

func algNoneToken(tb testing.TB, claims map[string]any) string {
	tb.Helper()
	return makeUnsignedToken(tb, map[string]any{"alg": "none"}, claims)
}

// signToken signs claims with alg using key (RSA/ECDSA/Ed25519).
func signToken(tb testing.TB, alg, kid string, key any, claims map[string]any) string {
	tb.Helper()
	header := map[string]any{"alg": alg, "typ": "JWT"}
	if kid != "" {
		header["kid"] = kid
	}
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	si := base64.RawURLEncoding.EncodeToString(hb) + "." +
		base64.RawURLEncoding.EncodeToString(cb)

	var sig []byte
	switch k := key.(type) {
	case *rsa.PrivateKey:
		sig = signRSA(tb, alg, k, []byte(si))
	case *ecdsa.PrivateKey:
		sig = signECDSA(tb, alg, k, []byte(si))
	case ed25519.PrivateKey:
		if alg != "EdDSA" {
			tb.Fatalf("EdDSA required for ed25519, got %q", alg)
		}
		sig = ed25519.Sign(k, []byte(si))
	default:
		tb.Fatalf("unsupported key type %T", key)
	}
	return si + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func signRSA(tb testing.TB, alg string, key *rsa.PrivateKey, data []byte) []byte {
	tb.Helper()
	var hash crypto.Hash
	var digest []byte
	switch alg {
	case "RS256", "PS256":
		h := sha256.Sum256(data)
		hash, digest = crypto.SHA256, h[:]
	case "RS384", "PS384":
		h := sha512.Sum384(data)
		hash, digest = crypto.SHA384, h[:]
	case "RS512", "PS512":
		h := sha512.Sum512(data)
		hash, digest = crypto.SHA512, h[:]
	default:
		tb.Fatalf("unsupported RSA alg %q", alg)
	}
	var sig []byte
	var err error
	if strings.HasPrefix(alg, "PS") {
		sig, err = rsa.SignPSS(rand.Reader, key, hash, digest, &rsa.PSSOptions{
			SaltLength: rsa.PSSSaltLengthEqualsHash,
			Hash:       hash,
		})
	} else {
		sig, err = rsa.SignPKCS1v15(rand.Reader, key, hash, digest)
	}
	if err != nil {
		tb.Fatal(err)
	}
	return sig
}

func signECDSA(tb testing.TB, alg string, key *ecdsa.PrivateKey, data []byte) []byte {
	tb.Helper()
	var digest []byte
	switch alg {
	case "ES256":
		h := sha256.Sum256(data)
		digest = h[:]
	case "ES384":
		h := sha512.Sum384(data)
		digest = h[:]
	case "ES512":
		h := sha512.Sum512(data)
		digest = h[:]
	default:
		tb.Fatalf("unsupported ECDSA alg %q", alg)
	}
	r, s, err := ecdsa.Sign(rand.Reader, key, digest)
	if err != nil {
		tb.Fatal(err)
	}
	size := (key.Curve.Params().BitSize + 7) / 8
	out := make([]byte, 2*size)
	r.FillBytes(out[:size])
	s.FillBytes(out[size:])
	return out
}

// ---------- JWKS ----------

type jwkEntry struct {
	pub any
	kid string
	kty string
	alg string
	use string
	// override lets negative tests replace derived fields.
	override map[string]any
}

func jwksJSON(tb testing.TB, entries ...jwkEntry) []byte {
	tb.Helper()
	keys := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		use := e.use
		if use == "" {
			use = "sig"
		}
		k := map[string]any{"kty": e.kty, "kid": e.kid, "use": use}
		if e.alg != "" {
			k["alg"] = e.alg
		}
		switch pub := e.pub.(type) {
		case *rsa.PublicKey:
			k["n"] = base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
			k["e"] = base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
		case *ecdsa.PublicKey:
			size := (pub.Curve.Params().BitSize + 7) / 8
			x := make([]byte, size)
			pub.X.FillBytes(x)
			y := make([]byte, size)
			pub.Y.FillBytes(y)
			k["crv"] = pub.Curve.Params().Name
			k["x"] = base64.RawURLEncoding.EncodeToString(x)
			k["y"] = base64.RawURLEncoding.EncodeToString(y)
		case ed25519.PublicKey:
			k["crv"] = "Ed25519"
			k["x"] = base64.RawURLEncoding.EncodeToString(pub)
		}
		for kk, vv := range e.override {
			k[kk] = vv
		}
		keys = append(keys, k)
	}
	b, err := json.Marshal(map[string]any{"keys": keys})
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func jwksServer(tb testing.TB, jwks []byte) *httptest.Server {
	tb.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
	srv := httptest.NewServer(mux)
	tb.Cleanup(srv.Close)
	return srv
}

func countingJWKSServer(tb testing.TB, jwks []byte) (*httptest.Server, *atomic.Int32) {
	tb.Helper()
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
	srv := httptest.NewServer(mux)
	tb.Cleanup(srv.Close)
	return srv, &hits
}

// ---------- assertions ----------

func mustValidate(tb testing.TB, v core.TokenValidator, token, resource string) {
	tb.Helper()
	if err := v.Validate(context.Background(), token, resource); err != nil {
		tb.Fatalf("expected valid token, got %v", err)
	}
}

// mustReject asserts that Validate fails with an error that wraps both
// core.ErrAuth and *core.AuthError whose Reason contains wantReason.
// It discards the error; use mustRejectErr when the error is needed.
func mustReject(tb testing.TB, v core.TokenValidator, token, resource, wantReason string) {
	tb.Helper()
	_ = mustRejectErr(tb, v, token, resource, wantReason)
}

// mustRejectErr is mustReject that also returns the error for inspection.
func mustRejectErr(tb testing.TB, v core.TokenValidator, token, resource, wantReason string) error {
	tb.Helper()
	err := v.Validate(context.Background(), token, resource)
	if err == nil {
		tb.Fatalf("expected error containing %q, got nil", wantReason)
	}
	if !errors.Is(err, core.ErrAuth) {
		tb.Fatalf("error does not wrap core.ErrAuth: %v", err)
	}
	var ae *core.AuthError
	if !errors.As(err, &ae) {
		tb.Fatalf("error is not *core.AuthError: %v", err)
	}
	if wantReason != "" && !strings.Contains(ae.Reason, wantReason) {
		tb.Fatalf("reason %q does not contain %q", ae.Reason, wantReason)
	}
	return err
}

func newTestValidator(tb testing.TB, srv *httptest.Server, opts ...Option) core.TokenValidator {
	tb.Helper()
	base := []Option{
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
	}
	v, err := DefaultValidator(append(base, opts...)...)
	if err != nil {
		tb.Fatal(err)
	}
	return v
}
