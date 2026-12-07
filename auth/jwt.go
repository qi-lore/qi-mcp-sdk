package auth

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

type jwtClaims struct {
	Issuer          string          `json:"iss"`
	Audience        json.RawMessage `json:"aud"`
	AuthorizedParty string          `json:"azp"`
	Expiry          json.Number     `json:"exp"`
	NotBefore       json.Number     `json:"nbf"`
	Resource        json.RawMessage `json:"resource"`
}

func parseCompactJWT(token string) (jwtHeader, jwtClaims, []byte, []byte, error) {
	var header jwtHeader
	var claims jwtClaims

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return header, claims, nil, nil, fmt.Errorf("auth: not a compact JWT")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return header, claims, nil, nil, err
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return header, claims, nil, nil, err
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return header, claims, nil, nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.UseNumber()
	if err := dec.Decode(&claims); err != nil {
		return header, claims, nil, nil, err
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return header, claims, nil, nil, err
	}

	signingInput := []byte(parts[0] + "." + parts[1])
	return header, claims, signingInput, signature, nil
}

func numberToInt64(n json.Number) (int64, bool) {
	if n == "" {
		return 0, false
	}
	if i, err := n.Int64(); err == nil {
		return i, true
	}
	f, err := n.Float64()
	if err != nil {
		return 0, false
	}
	return int64(f), true
}
