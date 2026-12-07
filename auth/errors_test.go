package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

func TestNewAuthError_WrapsSentinels(t *testing.T) {
	err := newAuthError("boom")
	if !errors.Is(err, core.ErrAuth) {
		t.Fatal("does not wrap core.ErrAuth")
	}
	var ae *core.AuthError
	if !errors.As(err, &ae) {
		t.Fatal("does not contain *core.AuthError")
	}
	if !strings.Contains(ae.Reason, "boom") {
		t.Fatalf("Reason = %q", ae.Reason)
	}
}

func TestAuthError_DoesNotLeakToken(t *testing.T) {
	secret := "eyJhbGciOiJSUzI1NiJ9.eyJpc3MiOiJ4In0.SIGNATURE_PART"
	err := newAuthError("expired")
	if strings.Contains(err.Error(), secret) {
		t.Fatal("token leaked into error")
	}
}
