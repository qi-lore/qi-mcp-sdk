package auth

import (
	"encoding/json"
	"net/url"
	"strings"
)

func matchResource(claims jwtClaims, resource string) bool {
	if resource == "" {
		return true
	}
	resource = normalizeResource(resource)

	if len(claims.Resource) > 0 {
		for _, r := range parseStringOrSlice(claims.Resource) {
			if normalizeResource(r) == resource {
				return true
			}
		}
		return false
	}

	// Fallback: some authorization servers put the RFC 8707 resource in aud.
	for _, aud := range parseStringOrSlice(claims.Audience) {
		if normalizeResource(aud) == resource {
			return true
		}
	}
	return false
}

func parseStringOrSlice(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []string{s}
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	return nil
}

func normalizeResource(r string) string {
	r = strings.TrimSpace(r)
	if u, err := url.Parse(r); err == nil && u.Scheme != "" {
		u.Path = strings.TrimRight(u.Path, "/")
		return u.String()
	}
	return strings.TrimRight(r, "/")
}
