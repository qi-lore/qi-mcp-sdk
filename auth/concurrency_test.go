package auth

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestValidate_ConcurrentSameToken(t *testing.T) {
	v, _, issuer, sign := setupRS256(t, WithAudience("aud"))
	tok := sign(map[string]any{
		"iss": issuer,
		"aud": "aud",
		"exp": time.Now().Add(time.Hour).Unix(),
	})

	const n = 200
	var wg sync.WaitGroup
	wg.Add(n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if err := v.Validate(context.Background(), tok, ""); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestValidate_ConcurrentKeyRefresh(t *testing.T) {
	// Fresh validator, many goroutines hitting the same kid; server must
	// be fetched at most once.
	key := mustRSAKey(t)
	kid := "k1"
	srv, hits := countingJWKSServer(t, jwksJSON(t,
		jwkEntry{pub: &key.PublicKey, kid: kid, kty: "RSA"},
	))

	v, err := DefaultValidator(
		WithIssuer(srv.URL),
		WithHTTPClient(srv.Client()),
		WithKeyCacheTTL(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}
	tok := signToken(t, "RS256", kid, key, map[string]any{
		"iss": srv.URL,
		"exp": time.Now().Add(time.Hour).Unix(),
	})

	const n = 100
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if err := v.Validate(context.Background(), tok, ""); err != nil {
				t.Errorf("validate: %v", err)
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("expected 1 JWKS fetch, got %d", hits.Load())
	}
}
