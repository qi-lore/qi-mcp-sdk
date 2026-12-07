package auth

import (
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"testing"
)

func TestVerifySignature_AllAlgorithms(t *testing.T) {
	rsaKey := mustRSAKey(t)
	ecdsaP256 := mustECDSAKey(t, elliptic.P256())
	ecdsaP384 := mustECDSAKey(t, elliptic.P384())
	ecdsaP521 := mustECDSAKey(t, elliptic.P521())
	_, edPriv := mustEd25519Key(t)

	cases := []struct {
		alg string
		sig func(data []byte) []byte
		key any
	}{
		{"RS256", func(d []byte) []byte { return signRSA(t, "RS256", rsaKey, d) }, &rsaKey.PublicKey},
		{"RS384", func(d []byte) []byte { return signRSA(t, "RS384", rsaKey, d) }, &rsaKey.PublicKey},
		{"RS512", func(d []byte) []byte { return signRSA(t, "RS512", rsaKey, d) }, &rsaKey.PublicKey},
		{"PS256", func(d []byte) []byte { return signRSA(t, "PS256", rsaKey, d) }, &rsaKey.PublicKey},
		{"PS384", func(d []byte) []byte { return signRSA(t, "PS384", rsaKey, d) }, &rsaKey.PublicKey},
		{"PS512", func(d []byte) []byte { return signRSA(t, "PS512", rsaKey, d) }, &rsaKey.PublicKey},
		{"ES256", func(d []byte) []byte { return signECDSA(t, "ES256", ecdsaP256, d) }, &ecdsaP256.PublicKey},
		{"ES384", func(d []byte) []byte { return signECDSA(t, "ES384", ecdsaP384, d) }, &ecdsaP384.PublicKey},
		{"ES512", func(d []byte) []byte { return signECDSA(t, "ES512", ecdsaP521, d) }, &ecdsaP521.PublicKey},
		{"EdDSA", func(d []byte) []byte { return ed25519.Sign(edPriv, d) }, edPriv.Public()},
	}

	data := []byte("test.signing.input")
	for _, tc := range cases {
		t.Run(tc.alg, func(t *testing.T) {
			sig := tc.sig(data)
			if err := verifySignature(tc.alg, tc.key, data, sig); err != nil {
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestVerifySignature_RejectsBadInput(t *testing.T) {
	rsaKey := mustRSAKey(t)
	ecPriv := mustECDSAKey(t, elliptic.P256())
	data := []byte("payload")
	good := signRSA(t, "RS256", rsaKey, data)

	cases := []struct {
		name string
		alg  string
		key  any
		sig  []byte
	}{
		{"wrong signature", "RS256", &rsaKey.PublicKey, []byte{0, 1, 2, 3}},
		{"wrong key type", "RS256", &ecPriv.PublicKey, good},
		{"unknown alg", "HS256", &rsaKey.PublicKey, good},
		{"ES256 bad length", "ES256", &ecPriv.PublicKey, []byte{1, 2, 3}},
		{"ES256 wrong key", "ES256", &rsaKey.PublicKey, []byte{1, 2, 3, 4}},
		{"EdDSA wrong key type", "EdDSA", &rsaKey.PublicKey, []byte{1, 2, 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifySignature(tc.alg, tc.key, data, tc.sig); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestVerifySignature_Ed25519BadSignature(t *testing.T) {
	pub, _ := mustEd25519Key(t)
	_, otherPriv := mustEd25519Key(t)
	data := []byte("payload")
	sig := ed25519.Sign(otherPriv, data)
	if err := verifySignature("EdDSA", pub, data, sig); err == nil {
		t.Fatal("expected EdDSA verification failure")
	}
}

func TestVerifySignature_RSAPSSSignatureIsNotAcceptedAsPKCS1(t *testing.T) {
	key := mustRSAKey(t)
	data := []byte("payload")
	pssSig := signRSA(t, "PS256", key, data)
	if err := verifySignature("RS256", &key.PublicKey, data, pssSig); err == nil {
		t.Fatal("expected PSS signature to be rejected by RS256")
	}
}

func TestVerifySignature_RandomSignature(t *testing.T) {
	key := mustRSAKey(t)
	data := []byte("payload")
	sig := make([]byte, 256)
	_, _ = rand.Read(sig)
	if err := verifySignature("RS256", &key.PublicKey, data, sig); err == nil {
		t.Fatal("expected random signature to be rejected")
	}
}

// Ensure helper types compile cleanly with crypto interfaces.
var _ = rsa.ErrVerification
