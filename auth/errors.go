package auth

import "github.com/qi-lore/qi-mcp-sdk/core"

// newAuthError returns a typed *core.AuthError.
//
//   - errors.Is(err, core.ErrAuth) is true via (*core.AuthError).Is.
//   - errors.As(err, &ae) is true because the concrete type is *core.AuthError.
//
// The token value is never included.
func newAuthError(reason string) error {
	return &core.AuthError{Reason: reason}
}
