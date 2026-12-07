package auth

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseCompactJWT_Valid(t *testing.T) {
	token := makeUnsignedToken(t, map[string]any{"alg": "RS256", "kid": "k1"}, map[string]any{
		"iss":      "https://issuer.example",
		"aud":      "aud",
		"exp":      1234567890,
		"resource": "https://mcp.example",
	})

	header, claims, signingInput, _, err := parseCompactJWT(token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if header.Alg != "RS256" || header.Kid != "k1" {
		t.Fatalf("header: %+v", header)
	}
	if claims.Issuer != "https://issuer.example" {
		t.Fatalf("issuer: %q", claims.Issuer)
	}
	exp, ok := numberToInt64(claims.Expiry)
	if !ok || exp != 1234567890 {
		t.Fatalf("exp: %v %v", exp, ok)
	}
	if !strings.HasPrefix(string(signingInput), "eyJ") {
		t.Fatalf("signingInput is not base64url JSON: %q", signingInput)
	}
}

func TestParseCompactJWT_Invalid(t *testing.T) {
	h := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`))
	p := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"x"}`))
	s := base64.RawURLEncoding.EncodeToString([]byte("sig"))

	cases := map[string]string{
		"empty":             "",
		"one part":          h,
		"two parts":         h + "." + p,
		"four parts":        h + "." + p + "." + s + ".extra",
		"bad header b64":    "!!!." + p + "." + s,
		"bad payload b64":   h + ".!!!." + s,
		"bad signature b64": h + "." + p + ".!!!",
		"bad header json":   base64.RawURLEncoding.EncodeToString([]byte("{")) + "." + p + "." + s,
		"bad payload json":  h + "." + base64.RawURLEncoding.EncodeToString([]byte("{")) + "." + s,
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, _, _, err := parseCompactJWT(tok); err == nil {
				t.Fatalf("expected error for %q", tok)
			}
		})
	}
}

func TestParseCompactJWT_EmptySignaturePartAllowed(t *testing.T) {
	// alg=none tokens have an empty signature but must still parse.
	tok := algNoneToken(t, map[string]any{"iss": "x"})
	header, _, _, sig, err := parseCompactJWT(tok)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if header.Alg != "none" {
		t.Fatalf("alg = %q", header.Alg)
	}
	if len(sig) != 0 {
		t.Fatalf("signature should be empty, got %d bytes", len(sig))
	}
}

func TestNumberToInt64(t *testing.T) {
	cases := []struct {
		in   json.Number
		want int64
		ok   bool
	}{
		{json.Number(""), 0, false},
		{json.Number("123"), 123, true},
		{json.Number("-1"), -1, true},
		{json.Number("123.7"), 123, true},
		{json.Number("abc"), 0, false},
	}
	for _, tc := range cases {
		got, ok := numberToInt64(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("%q: got (%v,%v)", tc.in, got, ok)
		}
	}
}
