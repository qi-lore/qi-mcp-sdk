package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// These tests pin the middleware chain contract from core-api.md ("Package middleware"),
// research R-009, and data-model.md rule V18 (FR-017, FR-024, FR-057):
//
//  1. Chain composes hooks so request-side logic runs outermost-first and response-side
//     logic runs in reverse; an empty chain is a pass-through.
//  2. A hook that returns an error short-circuits before the wrapped handler runs, so a
//     request can be rejected before dispatch (FR-024).
//  3. Recovery converts a panic in a downstream handler into a returned error instead of
//     letting it propagate (FR-017, V18).
//  4. Neither Chain nor the built-in hooks implicitly mutate a request's _meta (V18,
//     R-009).
//  5. Logging emits only through the injected core.Logger and writes nothing to standard
//     output or standard error (FR-057, V19, NFR-011).
//
// The surface pinned here — Chain, Recovery, and Logging — is exactly what chain.go (T041)
// owes. This file is written first and is expected to fail to compile until that task
// lands; it names no other symbol from chain.go, so the red is attributable to T041 alone.
var (
	_ func(...core.Hook) core.Hook = Chain
	_ func() core.Hook             = Recovery
	_ func(core.Logger) core.Hook  = Logging
)

// TestChainRunsRequestHooksOutermostFirstAndResponseHooksInReverse pins the ordering rule
// of R-009: with Chain(a, b, c) the request side runs a, b, c and the response side runs in
// reverse, c, b, a, around the wrapped handler.
func TestChainRunsRequestHooksOutermostFirstAndResponseHooksInReverse(t *testing.T) {
	var trace []string
	terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		trace = append(trace, "handler")
		return &core.Response{JSONRPC: "2.0"}, nil
	})

	chain := Chain(
		traceHook{name: "a", trace: &trace},
		traceHook{name: "b", trace: &trace},
		traceHook{name: "c", trace: &trace},
	)

	if _, err := chain.Intercept(terminal).Handle(context.Background(), &core.Request{}); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	want := []string{"req:a", "req:b", "req:c", "handler", "resp:c", "resp:b", "resp:a"}
	if !slices.Equal(trace, want) {
		t.Errorf("hook order = %v, want %v", trace, want)
	}
}

// TestChainEmptyIsPassThrough pins that Chain() with no hooks dispatches straight to the
// wrapped handler and returns its result unchanged, for both the response and the error
// path (core-api.md: "An empty chain is a pass-through").
func TestChainEmptyIsPassThrough(t *testing.T) {
	t.Run("response", func(t *testing.T) {
		called := false
		wantResp := &core.Response{JSONRPC: "2.0"}
		terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
			called = true
			return wantResp, nil
		})

		got, err := Chain().Intercept(terminal).Handle(context.Background(), &core.Request{})
		if err != nil {
			t.Fatalf("Handle returned error: %v", err)
		}
		if !called {
			t.Error("empty chain did not dispatch to the wrapped handler")
		}
		if got != wantResp {
			t.Errorf("empty chain returned response %p, want the wrapped handler's %p", got, wantResp)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("terminal failure")
		terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
			return nil, wantErr
		})

		_, err := Chain().Intercept(terminal).Handle(context.Background(), &core.Request{})
		if !errors.Is(err, wantErr) {
			t.Errorf("empty chain error = %v, want %v", err, wantErr)
		}
	})
}

// TestChainHookErrorShortCircuitsBeforeHandler pins FR-024: a hook that returns an error
// without calling next rejects the request, and the wrapped handler never runs.
func TestChainHookErrorShortCircuitsBeforeHandler(t *testing.T) {
	wantErr := errors.New("rejected before dispatch")
	handlerRan := false
	terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		handlerRan = true
		return &core.Response{JSONRPC: "2.0"}, nil
	})

	_, err := Chain(rejectHook{err: wantErr}).Intercept(terminal).Handle(context.Background(), &core.Request{})
	if !errors.Is(err, wantErr) {
		t.Errorf("Handle error = %v, want %v", err, wantErr)
	}
	if handlerRan {
		t.Error("the wrapped handler ran despite a hook rejection; a rejection must short-circuit before dispatch")
	}
}

// TestRecoveryConvertsPanicToError pins FR-017 / V18 for the direct case: a panic in the
// wrapped handler becomes a returned error and does not escape the Recovery hook. The
// artifacts name no sentinel for the recovered failure — data-model.md's error table gives
// CodeInternalError "no sentinel; codes only" — so this test pins only that a non-nil error
// is returned and no panic propagates, not the error's identity.
func TestRecoveryConvertsPanicToError(t *testing.T) {
	panicking := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		panic("downstream handler panic")
	})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic propagated out of the Recovery hook: %v", r)
		}
	}()

	resp, err := Recovery().Intercept(panicking).Handle(context.Background(), &core.Request{})
	if err == nil {
		t.Fatal("Recovery returned a nil error for a panicking handler; want a non-nil error")
	}
	if resp != nil {
		t.Errorf("Recovery returned response %v alongside the error; want nil", resp)
	}
}

// TestRecoveryRecoversPanicInDownstreamHook pins the same rule when the panic originates in
// a hook nested inside the recovery hook rather than in the terminal handler: Recovery is
// outermost, so it must still convert the panic to an error and the terminal handler must
// never run.
func TestRecoveryRecoversPanicInDownstreamHook(t *testing.T) {
	handlerRan := false
	terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		handlerRan = true
		return &core.Response{JSONRPC: "2.0"}, nil
	})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic propagated out of the Recovery hook: %v", r)
		}
	}()

	_, err := Chain(Recovery(), panicHook{}).Intercept(terminal).Handle(context.Background(), &core.Request{})
	if err == nil {
		t.Fatal("Recovery returned a nil error for a panicking downstream hook; want a non-nil error")
	}
	if handlerRan {
		t.Error("the terminal handler ran despite an upstream panic; the panic must be converted before dispatch completes")
	}
}

// TestChainDoesNotMutateRequestMeta pins V18 / R-009: the chain and its built-in hooks must
// not implicitly rewrite a request's _meta. The request's params are byte-identical after
// handling, and the wrapped handler observes the same _meta it was dispatched with.
func TestChainDoesNotMutateRequestMeta(t *testing.T) {
	params := json.RawMessage(`{"name":"echo","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}`)
	original := slices.Clone(params)

	req := &core.Request{
		JSONRPC: "2.0",
		ID:      core.ID(`1`),
		Method:  "tools/call",
		Params:  params,
	}

	var seen json.RawMessage
	terminal := testHandler(func(_ context.Context, req *core.Request) (*core.Response, error) {
		seen = slices.Clone(req.Params)
		return &core.Response{JSONRPC: "2.0"}, nil
	})

	chain := Chain(Recovery(), Logging(&recordLogger{}))
	if _, err := chain.Intercept(terminal).Handle(context.Background(), req); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	if !bytes.Equal(req.Params, original) {
		t.Errorf("chain mutated the request params:\n got %s\nwant %s", req.Params, original)
	}
	if !bytes.Equal(seen, original) {
		t.Errorf("handler saw mutated params:\n got %s\nwant %s", seen, original)
	}
}

// TestLoggingWritesOnlyThroughInjectedLogger pins FR-057 / V19 for the logging bridge: it
// emits diagnostics through the injected core.Logger and writes nothing to standard output
// or standard error, so it can never corrupt the stdio protocol channel (NFR-011).
func TestLoggingWritesOnlyThroughInjectedLogger(t *testing.T) {
	logger := &recordLogger{}
	terminal := testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		return &core.Response{JSONRPC: "2.0"}, nil
	})

	var handleErr error
	stdout, stderr := captureStdio(t, func() {
		_, handleErr = Logging(logger).Intercept(terminal).
			Handle(context.Background(), &core.Request{JSONRPC: "2.0", Method: "tools/call"})
	})

	if handleErr != nil {
		t.Fatalf("Handle returned error: %v", handleErr)
	}
	if len(logger.records) == 0 {
		t.Error("Logging emitted no record through the injected logger")
	}
	if stdout != "" {
		t.Errorf("Logging wrote to standard output: %q", stdout)
	}
	if stderr != "" {
		t.Errorf("Logging wrote to standard error: %q", stderr)
	}
}

// testHandler adapts a function to core.Handler so a test can supply a one-off terminal
// handler or an inner handler without a named type. core owns no such adapter and this file
// must not add one to core, so the test defines its own.
type testHandler func(context.Context, *core.Request) (*core.Response, error)

func (f testHandler) Handle(ctx context.Context, req *core.Request) (*core.Response, error) {
	return f(ctx, req)
}

// traceHook records when its request-side and response-side logic runs, so a test can read
// the order Chain composes hooks in.
type traceHook struct {
	name  string
	trace *[]string
}

func (h traceHook) Intercept(next core.Handler) core.Handler {
	return testHandler(func(ctx context.Context, req *core.Request) (*core.Response, error) {
		*h.trace = append(*h.trace, "req:"+h.name)
		resp, err := next.Handle(ctx, req)
		*h.trace = append(*h.trace, "resp:"+h.name)
		return resp, err
	})
}

// rejectHook returns a handler that rejects every request before the wrapped handler runs.
type rejectHook struct {
	err error
}

func (h rejectHook) Intercept(core.Handler) core.Handler {
	return testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		return nil, h.err
	})
}

// panicHook panics on the request side, so a test can prove a recovery hook placed outside
// it converts the panic instead of letting it propagate.
type panicHook struct{}

func (panicHook) Intercept(core.Handler) core.Handler {
	return testHandler(func(context.Context, *core.Request) (*core.Response, error) {
		panic("downstream hook panic")
	})
}

// recordLogger is a core.Logger that records every record it receives, so a test can
// observe what a component emitted without a real sink.
type recordLogger struct {
	records []slog.Record
}

func (*recordLogger) Enabled(context.Context, slog.Level) bool { return true }

func (l *recordLogger) Log(_ context.Context, record slog.Record) {
	l.records = append(l.records, record)
}

// captureStdio runs fn with the process's standard output and standard error redirected to
// pipes and returns what fn wrote to each, so a test can prove a component is silent on
// those channels (V19, NFR-011). fn must not call testing.T methods, whose output would
// otherwise be captured too.
func captureStdio(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()

	origOut, origErr := os.Stdout, os.Stderr

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe (stdout): %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe (stderr): %v", err)
	}

	outC := make(chan string, 1)
	errC := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(outR)
		outC <- string(b)
	}()
	go func() {
		b, _ := io.ReadAll(errR)
		errC <- string(b)
	}()

	os.Stdout, os.Stderr = outW, errW
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()

	fn()

	if err := outW.Close(); err != nil {
		t.Errorf("close stdout pipe: %v", err)
	}
	if err := errW.Close(); err != nil {
		t.Errorf("close stderr pipe: %v", err)
	}
	os.Stdout, os.Stderr = origOut, origErr

	stdout, stderr = <-outC, <-errC
	_ = outR.Close()
	_ = errR.Close()
	return stdout, stderr
}
