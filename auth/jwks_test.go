package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchKeys_RSA(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA", alg: "RS256"})
	srv := jwksServer(t, jwks)

	v, err := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}

	got, err := v.(*validator).keyFor(context.Background(), "k1")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("nil key")
	}
}

func TestFetchKeys_ECDSA(t *testing.T) {
	for _, tc := range []struct {
		name  string
		curve elliptic.Curve
	}{
		{"P-256", elliptic.P256()},
		{"P-384", elliptic.P384()},
		{"P-521", elliptic.P521()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := mustECDSAKey(t, tc.curve)
			jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "EC"})
			srv := jwksServer(t, jwks)

			v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
			got, err := v.(*validator).keyFor(context.Background(), "k1")
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got.(*ecdsa.PublicKey); !ok {
				t.Fatalf("wrong key type %T", got)
			}
		})
	}
}

func TestFetchKeys_Ed25519(t *testing.T) {
	pub, _ := mustEd25519Key(t)
	jwks := jwksJSON(t, jwkEntry{pub: pub, kid: "k1", kty: "OKP"})
	srv := jwksServer(t, jwks)

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	got, err := v.(*validator).keyFor(context.Background(), "k1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.(ed25519.PublicKey); !ok {
		t.Fatalf("wrong key type %T", got)
	}
}

func TestFetchKeys_HTTPFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	_, err := v.(*validator).keyFor(context.Background(), "k1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchKeys_EmptyKeySet(t *testing.T) {
	srv := jwksServer(t, []byte(`{"keys":[]}`))
	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err == nil {
		t.Fatal("expected error for empty key set")
	}
}

func TestFetchKeys_SkipsEncryptionKeysAndUnsupportedTypes(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t,
		jwkEntry{pub: &key.PublicKey, kid: "enc", kty: "RSA", use: "enc"},
		jwkEntry{pub: nil, kid: "oct", kty: "oct"},
		jwkEntry{pub: &key.PublicKey, kid: "sig", kty: "RSA"},
	)
	srv := jwksServer(t, jwks)

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	keys, err := v.(*validator).fetchKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["enc"]; ok {
		t.Fatal("encryption key should be skipped")
	}
	if _, ok := keys["oct"]; ok {
		t.Fatal("oct key should be skipped")
	}
	if _, ok := keys["sig"]; !ok {
		t.Fatal("signing key should be present")
	}
}

func TestKeyFor_UnknownKidRefreshes(t *testing.T) {
	k1 := mustRSAKey(t)
	k2 := mustRSAKey(t)

	var current atomic.Value
	current.Store(jwksJSON(t, jwkEntry{pub: &k1.PublicKey, kid: "k1", kty: "RSA"}))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(current.Load().([]byte))
	}))
	defer srv.Close()

	v, _ := DefaultValidator(
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
		WithKeyCacheTTL(time.Hour),
	)

	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	current.Store(jwksJSON(t, jwkEntry{pub: &k2.PublicKey, kid: "k2", kty: "RSA"}))
	if _, err := v.(*validator).keyFor(context.Background(), "k2"); err != nil {
		t.Fatalf("expected refresh to find k2: %v", err)
	}
}

func TestKeyFor_CacheRespectsTTL(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA"})
	srv, hits := countingJWKSServer(t, jwks)

	v, _ := DefaultValidator(
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
		WithKeyCacheTTL(50*time.Millisecond),
	)

	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 fetch, got %d", hits.Load())
	}

	// Within TTL: cached.
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("cache not used, hits = %d", hits.Load())
	}

	// After TTL: refresh.
	time.Sleep(80 * time.Millisecond)
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected refresh, hits = %d", hits.Load())
	}
}

func TestKeyFor_EmptyKidSingleKey(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA"})
	srv := jwksServer(t, jwks)

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	got, err := v.(*validator).keyFor(context.Background(), "")
	if err != nil {
		t.Fatalf("expected single-key fallback: %v", err)
	}
	if got == nil {
		t.Fatal("nil key")
	}
}

func TestKeyFor_EmptyKidMultipleKeys(t *testing.T) {
	k1 := mustRSAKey(t)
	k2 := mustRSAKey(t)
	jwks := jwksJSON(t,
		jwkEntry{pub: &k1.PublicKey, kid: "k1", kty: "RSA"},
		jwkEntry{pub: &k2.PublicKey, kid: "k2", kty: "RSA"},
	)
	srv := jwksServer(t, jwks)

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	if _, err := v.(*validator).keyFor(context.Background(), ""); err == nil {
		t.Fatal("expected error when kid is required")
	}
}

func TestJWKSEndpoint_Discovery(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA"})

	var discoveryHits, jwksHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		discoveryHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jwks_uri":"http://` + r.Host + `/custom-jwks"}`))
	})
	mux.HandleFunc("/custom-jwks", func(w http.ResponseWriter, r *http.Request) {
		jwksHits.Add(1)
		_, _ = w.Write(jwks)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if discoveryHits.Load() != 1 {
		t.Fatalf("discovery hits = %d", discoveryHits.Load())
	}
	if jwksHits.Load() != 1 {
		t.Fatalf("custom jwks hits = %d", jwksHits.Load())
	}
	// Subsequent key lookups must hit the cache only.
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if discoveryHits.Load() != 1 || jwksHits.Load() != 1 {
		t.Fatalf("cache miss: discovery=%d jwks=%d", discoveryHits.Load(), jwksHits.Load())
	}
}

func TestJWKSEndpoint_DiscoveryFallback(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA"})

	var jwksHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		jwksHits.Add(1)
		_, _ = w.Write(jwks)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	v, _ := DefaultValidator(WithIssuer(srv.URL), WithHTTPClient(srv.Client()))
	if _, err := v.(*validator).keyFor(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	if jwksHits.Load() != 1 {
		t.Fatalf("expected fallback to jwks.json, hits=%d", jwksHits.Load())
	}
}

func TestKeyFor_ConcurrentRefreshSerialized(t *testing.T) {
	key := mustRSAKey(t)
	jwks := jwksJSON(t, jwkEntry{pub: &key.PublicKey, kid: "k1", kty: "RSA"})
	srv, hits := countingJWKSServer(t, jwks)

	v, _ := DefaultValidator(
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
		WithKeyCacheTTL(time.Hour),
	)

	const n = 64
	done := make(chan struct{})
	for i := 0; i < n; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			_, _ = v.(*validator).keyFor(context.Background(), "k1")
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
	if hits.Load() != 1 {
		t.Fatalf("expected single fetch, got %d", hits.Load())
	}
}
