package auth

import (
	"github.com/qi-lore/qi-mcp-sdk/core"
)

// authError is the package-private wrapper used by newAuthError.
//
// It deliberately avoids fmt.Errorf multi-%w, whose behavior is not
// portable across Go versions (multiple %w was only formalized in Go 1.20).
// Instead it implements Is and Unwrap directly so that on every supported
// Go version:
//
//   - errors.Is(err, core.ErrAuth) == true
//   - errors.As(err, &ae) == true, with ae of type *core.AuthError
type authError struct {
	authErr *core.AuthError
}

func (e *authError) Error() string {
	return e.authErr.Error()
}

func (e *authError) Unwrap() error {
	return e.authErr
}

func (e *authError) Is(target error) bool {
	return target == core.ErrAuth
}

// newAuthError wraps the typed core.AuthError and the core.ErrAuth sentinel.
// The token value is never included.
func newAuthError(reason string) error {
	return &authError{authErr: &core.AuthError{Reason: reason}}
}

// Ensure the interface is satisfied at compile time.
var _ interface {
	error
	Is(error) bool
	Unwrap() error
} = (*authError)(nil)
