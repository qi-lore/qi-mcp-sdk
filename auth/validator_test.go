package auth

import (
	"context"
	"strings"
	"testing"
	"time"
)

// setupRS256 spins up a JWKS server and returns a validator + signer.
func setupRS256(tb testing.TB, opts ...Option) (*validator, any, string, func(map[string]any) string) {
	tb.Helper()
	key := mustRSAKey(tb)
	kid := "rsa-1"
	srv := jwksServer(tb, jwksJSON(tb,
		jwkEntry{pub: &key.PublicKey, kid: kid, kty: "RSA", alg: "RS256"},
	))
	v := newTestValidator(tb, srv, opts...).(*validator)
	sign := func(claims map[string]any) string { return signToken(tb, "RS256", kid, key, claims) }
	return v, key, srv.URL, sign
}

func TestValidate_ValidToken(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("aud"), WithResource("https://mcp.example"))
	tok := sign(map[string]any{
		"iss":      issuer,
		"aud":      "aud",
		"exp":      time.Now().Add(time.Hour).Unix(),
		"resource": "https://mcp.example",
	})
	mustValidate(t, v, tok, "https://mcp.example")
}

func TestValidate_PassesWhenResourcePassedToValidate(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("aud"))
	tok := sign(map[string]any{
		"iss":      issuer,
		"aud":      "aud",
		"exp":      time.Now().Add(time.Hour).Unix(),
		"resource": "https://mcp.example",
	})
	mustValidate(t, v, tok, "https://mcp.example")
}

func TestValidate_WrongIssuer(t *testing.T) {
	v, _, _, sign := setupRS256(t)
	tok := sign(map[string]any{
		"iss": "https://evil.example",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "issuer")
}

func TestValidate_MissingExp(t *testing.T) {
	v, _, issuer, sign := setupRS256(t)
	tok := sign(map[string]any{"iss": issuer})
	mustReject(t, v, tok, "", "exp")
}

func TestValidate_Expired(t *testing.T) {
	v, _, issuer, sign := setupRS256(t)
	tok := sign(map[string]any{
		"iss": issuer,
		"exp": time.Now().Add(-time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "expired")
}

func TestValidate_ExpWithinClockSkew(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithClockSkew(time.Minute))
	tok := sign(map[string]any{
		"iss": issuer,
		"exp": time.Now().Add(-30 * time.Second).Unix(),
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_NotYetValid(t *testing.T) {
	v, _, issuer, sign := setupRS256(t)
	tok := sign(map[string]any{
		"iss": issuer,
		"exp": time.Now().Add(time.Hour).Unix(),
		"nbf": time.Now().Add(time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "not yet valid")
}

func TestValidate_NbfWithinClockSkew(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithClockSkew(time.Minute))
	tok := sign(map[string]any{
		"iss": issuer,
		"exp": time.Now().Add(time.Hour).Unix(),
		"nbf": time.Now().Add(30 * time.Second).Unix(),
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_WrongAudience(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("expected"))
	tok := sign(map[string]any{
		"iss": issuer,
		"aud": "other",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "audience")
}

func TestValidate_AudienceArray(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("expected"))
	tok := sign(map[string]any{
		"iss": issuer,
		"aud": []string{"other", "expected"},
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_AzpSatisfiesAudience(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("expected"))
	tok := sign(map[string]any{
		"iss": issuer,
		"aud": "other",
		"azp": "expected",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_WrongResource(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithResource("https://mcp.example"))
	tok := sign(map[string]any{
		"iss":      issuer,
		"exp":      time.Now().Add(time.Hour).Unix(),
		"resource": "https://other.example",
	})
	mustReject(t, v, tok, "", "resource")
}

func TestValidate_ResourceAsArray(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithResource("https://mcp.example"))
	tok := sign(map[string]any{
		"iss":      issuer,
		"exp":      time.Now().Add(time.Hour).Unix(),
		"resource": []string{"https://other", "https://mcp.example"},
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_RejectsAlgNone(t *testing.T) {
	v, _, issuer, _ := setupRS256(t)
	tok := algNoneToken(t, map[string]any{
		"iss": issuer,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "algorithm")
}

func TestValidate_RejectsAlgorithmNotInAllowlist(t *testing.T) {
	key := mustRSAKey(t)
	kid := "k1"
	srv := jwksServer(t, jwksJSON(t,
		jwkEntry{pub: &key.PublicKey, kid: kid, kty: "RSA"},
	))
	// Allowlist RS256 only; present a PS256 token.
	v := newTestValidator(t, srv, WithAlgorithms("RS256"))
	tok := signToken(t, "PS256", kid, key, map[string]any{
		"iss": srv.URL,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustReject(t, v, tok, "", "algorithm")
}

func TestValidate_AcceptsAllowedAlgorithm(t *testing.T) {
	key := mustRSAKey(t)
	kid := "k1"
	srv := jwksServer(t, jwksJSON(t,
		jwkEntry{pub: &key.PublicKey, kid: kid, kty: "RSA"},
	))
	v := newTestValidator(t, srv, WithAlgorithms("PS256"))
	tok := signToken(t, "PS256", kid, key, map[string]any{
		"iss": srv.URL,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	mustValidate(t, v, tok, "")
}

func TestValidate_MalformedToken(t *testing.T) {
	v, _, _, _ := setupRS256(t)
	mustReject(t, v, "not-a-jwt", "", "")
}

func TestValidate_ErrorDoesNotLeakToken(t *testing.T) {
	v, _, _, sign := setupRS256(t)
	tok := sign(map[string]any{
		"iss": "https://wrong.example",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	err := mustRejectErr(t, v, tok, "", "")
	if strings.Contains(err.Error(), tok) {
		t.Fatal("token value leaked into error message")
	}
}

func BenchmarkValidate_Valid(b *testing.B) {
	key := mustRSAKey(b)
	kid := "k1"
	srv := jwksServer(b, jwksJSON(b,
		jwkEntry{pub: &key.PublicKey, kid: kid, kty: "RSA"},
	))

	v, err := DefaultValidator(
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
		WithAudience("aud"),
	)
	if err != nil {
		b.Fatal(err)
	}
	tok := signToken(b, "RS256", kid, key, map[string]any{
		"iss": srv.URL,
		"aud": "aud",
		"exp": time.Now().Add(time.Hour).Unix(),
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := v.Validate(context.Background(), tok, ""); err != nil {
			b.Fatal(err)
		}
	}
}
