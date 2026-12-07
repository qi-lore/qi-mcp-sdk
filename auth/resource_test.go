package auth

import (
	"encoding/json"
	"testing"
)

func TestMatchResource(t *testing.T) {
	cases := []struct {
		name     string
		claims   jwtClaims
		resource string
		want     bool
	}{
		{
			name:     "empty resource always matches",
			claims:   jwtClaims{},
			resource: "",
			want:     true,
		},
		{
			name:     "string resource exact",
			claims:   claimsWithResource(t, `"https://mcp.example"`, ""),
			resource: "https://mcp.example",
			want:     true,
		},
		{
			name:     "array resource any match",
			claims:   claimsWithResource(t, `["https://a.example","https://mcp.example"]`, ""),
			resource: "https://mcp.example",
			want:     true,
		},
		{
			name:     "trailing slash normalized",
			claims:   claimsWithResource(t, `"https://mcp.example/"`, ""),
			resource: "https://mcp.example",
			want:     true,
		},
		{
			name:     "resource array no match",
			claims:   claimsWithResource(t, `["https://other.example"]`, ""),
			resource: "https://mcp.example",
			want:     false,
		},
		{
			name:     "falls back to audience when resource missing",
			claims:   claimsWithResource(t, "", `"https://mcp.example"`),
			resource: "https://mcp.example",
			want:     true,
		},
		{
			name:     "falls back to audience array",
			claims:   claimsWithResource(t, "", `["https://other","https://mcp.example"]`),
			resource: "https://mcp.example",
			want:     true,
		},
		{
			name:     "no match at all",
			claims:   claimsWithResource(t, "", `"https://other"`),
			resource: "https://mcp.example",
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := matchResource(tc.claims, tc.resource)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func claimsWithResource(t *testing.T, resource, aud string) jwtClaims {
	t.Helper()
	var c jwtClaims
	if resource != "" {
		if !json.Valid([]byte(resource)) {
			t.Fatalf("bad resource json: %s", resource)
		}
		c.Resource = json.RawMessage(resource)
	}
	if aud != "" {
		if !json.Valid([]byte(aud)) {
			t.Fatalf("bad aud json: %s", aud)
		}
		c.Audience = json.RawMessage(aud)
	}
	return c
}

func TestParseStringOrSlice(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{``, nil},
		{`"a"`, []string{"a"}},
		{`["a","b"]`, []string{"a", "b"}},
		{`[]`, []string{}},
		{`123`, nil},
	}
	for _, tc := range cases {
		got := parseStringOrSlice(json.RawMessage(tc.in))
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.in, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: got %v, want %v", tc.in, got, tc.want)
			}
		}
	}
}

func TestNormalizeResource(t *testing.T) {
	cases := map[string]string{
		"https://mcp.example":       "https://mcp.example",
		"https://mcp.example/":      "https://mcp.example",
		"https://mcp.example/path/": "https://mcp.example/path",
		"  https://mcp.example  ":   "https://mcp.example",
	}
	for in, want := range cases {
		if got := normalizeResource(in); got != want {
			t.Fatalf("%q: got %q, want %q", in, got, want)
		}
	}
}
