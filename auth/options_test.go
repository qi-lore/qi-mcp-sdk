package auth

import (
	"net/http"
	"testing"
	"time"
)

func TestOptions_Apply(t *testing.T) {
	client := &http.Client{}
	ttl := 10 * time.Minute
	skew := 30 * time.Second

	tests := []struct {
		name  string
		opt   Option
		check func(t *testing.T, cfg *config)
	}{
		{
			name: "WithIssuer",
			opt:  WithIssuer("https://issuer.example"),
			check: func(t *testing.T, cfg *config) {
				if cfg.issuer != "https://issuer.example" {
					t.Fatalf("got %q", cfg.issuer)
				}
			},
		},
		{
			name: "WithAudience",
			opt:  WithAudience("my-aud"),
			check: func(t *testing.T, cfg *config) {
				if cfg.audience != "my-aud" {
					t.Fatalf("got %q", cfg.audience)
				}
			},
		},
		{
			name: "WithResource",
			opt:  WithResource("https://mcp.example"),
			check: func(t *testing.T, cfg *config) {
				if cfg.resource != "https://mcp.example" {
					t.Fatalf("got %q", cfg.resource)
				}
			},
		},
		{
			name: "WithClockSkew",
			opt:  WithClockSkew(skew),
			check: func(t *testing.T, cfg *config) {
				if cfg.clockSkew != skew {
					t.Fatalf("got %v", cfg.clockSkew)
				}
			},
		},
		{
			name: "WithHTTPClient",
			opt:  WithHTTPClient(client),
			check: func(t *testing.T, cfg *config) {
				if cfg.httpClient != client {
					t.Fatal("client not set")
				}
			},
		},
		{
			name: "WithKeyCacheTTL",
			opt:  WithKeyCacheTTL(ttl),
			check: func(t *testing.T, cfg *config) {
				if cfg.keyCacheTTL != ttl {
					t.Fatalf("got %v", cfg.keyCacheTTL)
				}
			},
		},
		{
			name: "WithAlgorithms replaces defaults",
			opt:  WithAlgorithms("RS256"),
			check: func(t *testing.T, cfg *config) {
				if len(cfg.algorithms) != 1 || !cfg.algorithms["RS256"] {
					t.Fatalf("got %v", cfg.algorithms)
				}
				if cfg.algorithms["PS256"] {
					t.Fatal("defaults should be replaced, not merged")
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config{}
			tc.opt(cfg)
			tc.check(t, cfg)
		})
	}
}

func TestDefaultValidator_DefaultsApplied(t *testing.T) {
	srv := jwksServer(t, jwksJSON(t))
	v, err := DefaultValidator(WithIssuer(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	vv := v.(*validator)
	if vv.cfg.httpClient == nil {
		t.Fatal("httpClient default not applied")
	}
	if vv.cfg.clockSkew != defaultClockSkew {
		t.Fatalf("clockSkew default: %v", vv.cfg.clockSkew)
	}
	if vv.cfg.keyCacheTTL != defaultKeyCacheTTL {
		t.Fatalf("keyCacheTTL default: %v", vv.cfg.keyCacheTTL)
	}
	if len(vv.cfg.algorithms) != len(defaultAlgorithms) {
		t.Fatalf("algorithms default: %v", vv.cfg.algorithms)
	}
}

func TestDefaultValidator_RequiresIssuer(t *testing.T) {
	if _, err := DefaultValidator(); err == nil {
		t.Fatal("expected error when issuer is empty")
	}
}

func TestDefaultValidator_RejectsUnsupportedAlgorithms(t *testing.T) {
	cases := []string{"none", "HS256", "HS512", "PS1", "ES999", ""}
	for _, alg := range cases {
		t.Run(alg, func(t *testing.T) {
			_, err := DefaultValidator(
				WithIssuer("https://issuer.example"),
				WithAlgorithms(alg),
			)
			if err == nil {
				t.Fatalf("expected error for alg %q", alg)
			}
		})
	}
}

func TestDefaultValidator_NegativeSkewClampedToZero(t *testing.T) {
	srv := jwksServer(t, jwksJSON(t))
	v, err := DefaultValidator(WithIssuer(srv.URL), WithClockSkew(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if v.(*validator).cfg.clockSkew != 0 {
		t.Fatalf("expected clamp to 0, got %v", v.(*validator).cfg.clockSkew)
	}
}
