package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file implements the three ready-made core.Hook constructors the middleware
// package owes (contracts/core-api.md §middleware, research R-009, data-model V18/V19):
// Chain composes an ordered slice of hooks, Recovery converts a downstream panic into a
// plain error, and Logging bridges request/response diagnostics to an injected core.Logger
// (FR-017, FR-024, FR-057).
//
// Every hook here is stateless: it holds no mutable state, so a hook value — and any Handler
// it returns — is safe to use concurrently.

// Compile-time checks that the constructors' return values satisfy the contracts they
// promise: each concrete hook type is a core.Hook, and handlerFunc is a core.Handler.
var (
	_ core.Hook    = chainHook(nil)
	_ core.Hook    = recoveryHook{}
	_ core.Hook    = loggingHook{}
	_ core.Handler = handlerFunc(nil)
)

// Chain composes hooks into one core.Hook. Request-side logic runs outermost-first and
// response-side logic runs in reverse order, so Chain(a, b, c) wraps a handler exactly as
// a(b(c(handler))) would. An empty chain is a pass-through that dispatches straight to the
// wrapped handler (FR-024, R-009).
//
// A nil element is a programming error: calling the returned hook would panic when it
// dereferences the nil hook, so callers must not pass one.
func Chain(hooks ...core.Hook) core.Hook {
	return chainHook(hooks)
}

// chainHook is the core.Hook Chain returns: the ordered hooks to compose. It is a slice
// rather than a struct so the variadic call site's slice is adopted without a copy.
type chainHook []core.Hook

// Intercept nests the hooks around next from the innermost outward: the last hook is
// applied first, then each earlier hook wraps the result, leaving the first hook outermost.
// With no hooks it returns next unchanged, which is the empty-chain pass-through.
func (h chainHook) Intercept(next core.Handler) core.Handler {
	for i := len(h) - 1; i >= 0; i-- {
		next = h[i].Intercept(next)
	}
	return next
}

// Recovery returns a hook that converts a panic in a downstream handler or hook into a
// returned error instead of letting it propagate (FR-017, V18). The error is a plain,
// wrapped-with-nothing error: it has no exported identity, so a caller cannot match it with
// errors.Is or errors.As, and it maps to an internal failure (-32603 / HTTP 500) through the
// default branch every layer applies to an unclassified error (decision 0011).
//
// Recovery takes no logger, so it writes nowhere itself; the returned error carries the
// panic value so a logger-owning caller can emit it, and the panic itself never reaches the
// wire. Recovery is safe for concurrent use.
func Recovery() core.Hook {
	return recoveryHook{}
}

// recoveryHook is the core.Hook Recovery returns.
type recoveryHook struct{}

// Intercept wraps next so a panic from next is recovered and reported as a returned error.
// The named results let the deferred recover set both the response and the error: a
// recovered panic yields a nil response and a non-nil error.
func (recoveryHook) Intercept(next core.Handler) core.Handler {
	return handlerFunc(func(ctx context.Context, req *core.Request) (resp *core.Response, err error) {
		defer func() {
			if r := recover(); r != nil {
				resp, err = nil, fmt.Errorf("middleware: recovered from panic: %v", r)
			}
		}()
		return next.Handle(ctx, req)
	})
}

// Logging returns a hook that emits request/response diagnostics through l. It writes only
// through the injected logger and never to standard output or standard error, so it can
// never corrupt the stdio protocol channel (FR-057, V19, NFR-011). A nil logger makes the
// hook silent, which is the SDK's default posture when no logger is supplied.
//
// Logging is safe for concurrent use as long as l is, as core.Logger requires.
func Logging(l core.Logger) core.Hook {
	return loggingHook{logger: l}
}

// loggingHook is the core.Hook Logging returns: it forwards records to the injected logger.
type loggingHook struct {
	logger core.Logger
}

// Intercept wraps next so it logs one request-side record before dispatch and one
// response-side record after, leaving the request and the result otherwise untouched.
func (h loggingHook) Intercept(next core.Handler) core.Handler {
	return handlerFunc(func(ctx context.Context, req *core.Request) (*core.Response, error) {
		h.emit(ctx, "middleware: request", req.Method, nil)
		resp, err := next.Handle(ctx, req)
		h.emit(ctx, "middleware: response", req.Method, err)
		return resp, err
	})
}

// emit delivers one info-level record through the injected logger when the logger is present
// and enables the level, so a disabled logger — the SDK's silence-by-default case — receives
// nothing. Diagnostics never affect control flow, so emit has no result.
func (h loggingHook) emit(ctx context.Context, msg, method string, err error) {
	if h.logger == nil || !h.logger.Enabled(ctx, slog.LevelInfo) {
		return
	}
	record := slog.NewRecord(time.Now(), slog.LevelInfo, msg, 0)
	record.AddAttrs(slog.String("method", method))
	if err != nil {
		record.AddAttrs(slog.String("error", err.Error()))
	}
	h.logger.Log(ctx, record)
}

// handlerFunc adapts a function to core.Handler, so the built-in hooks can build a Handler
// without a named type each. core deliberately owns no such adapter.
type handlerFunc func(context.Context, *core.Request) (*core.Response, error)

// Handle calls f.
func (f handlerFunc) Handle(ctx context.Context, req *core.Request) (*core.Response, error) {
	return f(ctx, req)
}
