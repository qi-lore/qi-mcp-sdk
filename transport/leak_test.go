package transport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// These tests pin the goroutine-ownership invariant of contracts/transport.md Section 1
// and R-016/R-017 (V20): a transport owns the goroutines it starts and releases every one
// of them, leaves no goroutine behind on Close, and its Close is idempotent and does not
// block.
//
// Only two types in this package are core.Transport implementations that own goroutines:
// stdio starts one lazily, on the first Receive (decision 0004), and the Streamable HTTP
// dialer starts one reader per Send to stream the response body (decision 0009). The SSE
// reader/writer helpers (sse.go) run on the caller's goroutine, and HTTPHandler (http.go)
// holds no state and starts nothing, so neither owns a goroutine to leak. They are not
// leak-tested rather than being tested vacuously.
//
// Release on context cancellation is covered where the transport actually makes that
// cancellation reachable, as the accepted decisions require. The dialer's reader goroutine
// lives under the transport's own lifetime context: a response body that fails cancels it
// and releases the goroutine without Close (decision 0010). stdio's read goroutine lives
// for the transport, and its Receive context bounds only one Receive call: cancelling it
// must unblock that call promptly and leave the transport usable, and Close — which closes
// a closable reader — is what releases the read goroutine (decision 0004, core-api.md
// "Package transport"). A test that expected a caller context to tear a live transport down
// would contradict both records.
//
// Goroutine counts are sampled with retries, never once: a released goroutine exits
// asynchronously, so a count taken the instant Close returns races the scheduler. Each test
// settles a baseline of its own, and the HTTP dialer is exercised against a stub
// RoundTripper — the network edge is faked, so the only goroutines that can move the count
// are the ones under test.

const (
	// leakSettleTimeout is the longest a released goroutine may take to disappear, and the
	// longest a live one may take to appear, before the test calls it a leak.
	leakSettleTimeout = 5 * time.Second

	// leakPollInterval is the pause between goroutine-count samples.
	leakPollInterval = 10 * time.Millisecond

	// closeTimeout bounds one Close call: Close must unblock callers, not wait on the work
	// it detaches.
	closeTimeout = time.Second
)

// leakFrame is the newline-free JSON-RPC frame the stdio tests drive through a pipe.
const leakFrame = `{"jsonrpc":"2.0","id":1,"method":"ping"}`

// leakSSEEvent is one complete SSE event carrying a JSON-RPC frame, the shape a dialer
// receives from a streaming endpoint.
const leakSSEEvent = "data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"ok\":true}}\n\n"

// leakSSEData is the frame leakSSEEvent carries, as the dialer's Receive returns it.
const leakSSEData = `{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`

// receiveResult is one Receive call's outcome, collected from the goroutine that made it
// so the test can join that goroutine before it counts goroutines.
type receiveResult struct {
	frame   []byte
	err     error
	elapsed time.Duration
}

// baselineGoroutines returns a settled goroutine count to measure the transport against. It
// waits for three consecutive equal samples so a goroutine a previous test started cannot be
// mistaken for one of ours.
func baselineGoroutines(t *testing.T) int {
	t.Helper()

	count := runtime.NumGoroutine()
	stable := 0
	for deadline := time.Now().Add(leakSettleTimeout); time.Now().Before(deadline); {
		time.Sleep(leakPollInterval)
		next := runtime.NumGoroutine()
		if next != count {
			count, stable = next, 0
			continue
		}
		if stable++; stable == 3 {
			return count
		}
	}
	return count
}

// waitForGoroutines waits until the count reaches want, failing the test when the
// transport's goroutine never becomes live.
func waitForGoroutines(t *testing.T, want int) {
	t.Helper()

	for deadline := time.Now().Add(leakSettleTimeout); time.Now().Before(deadline); {
		if runtime.NumGoroutine() >= want {
			return
		}
		time.Sleep(leakPollInterval)
	}
	got := runtime.NumGoroutine()
	t.Fatalf("goroutine count = %d, want at least %d: the transport's goroutine never became live", got, want)
}

// assertGoroutinesSettled waits for the count to fall back to baseline, failing with the
// leaked delta when it does not.
func assertGoroutinesSettled(t *testing.T, baseline int, what string) {
	t.Helper()

	var got int
	for deadline := time.Now().Add(leakSettleTimeout); time.Now().Before(deadline); {
		got = runtime.NumGoroutine()
		if got <= baseline {
			return
		}
		time.Sleep(leakPollInterval)
	}
	t.Fatalf("%s: goroutine count settled at %d, %d above the %d-goroutine baseline: a goroutine the transport owns was not released",
		what, got, got-baseline, baseline)
}

// closeWithin calls Close and fails when it takes longer than closeTimeout, so a Close that
// waits on the work it should only detach is reported as blocking.
func closeWithin(t *testing.T, tr core.Transport, what string) error {
	t.Helper()

	start := time.Now()
	err := tr.Close()
	if elapsed := time.Since(start); elapsed > closeTimeout {
		t.Errorf("%s took %v, want under %v: Close must not block", what, elapsed, closeTimeout)
	}
	return err
}

// startStdioReadLoop drives one frame through w so stdio's lazily started read goroutine
// exists and is parked on the next read when the caller closes. The frame is written from a
// goroutine because an io.Pipe write blocks until its reader consumes it; that goroutine is
// joined before the caller samples the count.
func startStdioReadLoop(t *testing.T, tr core.Transport, w *io.PipeWriter, frame string) {
	t.Helper()

	written := make(chan error, 1)
	go func() {
		_, err := w.Write([]byte(frame + "\n"))
		written <- err
	}()

	ctx, cancel := context.WithTimeout(context.Background(), leakSettleTimeout)
	defer cancel()
	got, err := tr.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if string(got) != frame {
		t.Errorf("Receive = %q, want %q", got, frame)
	}
	if err := <-written; err != nil {
		t.Fatalf("write a frame to the stdio reader: %v", err)
	}
}

// TestStdioReleasesGoroutineOnClose pins that the read goroutine stdio starts on its first
// Receive is gone once Close returns for good (decision 0004, V20).
func TestStdioReleasesGoroutineOnClose(t *testing.T) {
	baseline := baselineGoroutines(t)

	pr, pw := io.Pipe()
	tr := Stdio(pr, io.Discard)
	t.Cleanup(func() { _ = tr.Close() })

	startStdioReadLoop(t, tr, pw, leakFrame)
	waitForGoroutines(t, baseline+1) // the read loop is parked on the next line

	if err := closeWithin(t, tr, "stdio Close"); err != nil {
		t.Errorf("stdio Close = %v, want nil", err)
	}
	assertGoroutinesSettled(t, baseline, "stdio after Close")
}

// TestStdioReceiveCancellationReleasesOnlyTheCall pins decision 0004's ownership: a
// Receive context that is cancelled unblocks that call promptly, without ending the
// transport, so the read goroutine stays live and keeps delivering frames until Close
// releases it. The retention assertion is the guard: a future change that killed the read
// loop on a Receive cancellation would strand every later Receive.
func TestStdioReceiveCancellationReleasesOnlyTheCall(t *testing.T) {
	baseline := baselineGoroutines(t)

	pr, pw := io.Pipe()
	tr := Stdio(pr, io.Discard)
	t.Cleanup(func() { _ = tr.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan receiveResult, 1)
	go func() {
		start := time.Now()
		frame, err := tr.Receive(ctx)
		result <- receiveResult{frame: frame, err: err, elapsed: time.Since(start)}
	}()
	waitForGoroutines(t, baseline+2) // the Receive caller and the read loop it started

	cancel()
	res := <-result // joins the Receive caller before the count is read
	if res.err == nil {
		t.Fatalf("Receive returned frame %q, want a typed error once its context is cancelled", res.frame)
	}
	if !errors.Is(res.err, core.ErrTransport) {
		t.Errorf("Receive error = %v, want a typed transport error (errors.Is(err, core.ErrTransport))", res.err)
	}
	if res.elapsed > closeTimeout {
		t.Errorf("Receive returned after %v, want under %v: context cancellation must be honoured promptly", res.elapsed, closeTimeout)
	}

	waitForGoroutines(t, baseline+1)         // the transport survives the call's cancellation
	startStdioReadLoop(t, tr, pw, leakFrame) // and still delivers the next frame

	if err := closeWithin(t, tr, "stdio Close"); err != nil {
		t.Errorf("stdio Close = %v, want nil", err)
	}
	assertGoroutinesSettled(t, baseline, "stdio after Close")
}

// TestStdioCloseIsIdempotentAndNonBlocking pins the two Close rules of transport.md
// Section 1 for a transport with a read goroutine parked in a blocking read: a second Close
// returns nil without a panic, and neither Close call waits on the goroutine it releases.
func TestStdioCloseIsIdempotentAndNonBlocking(t *testing.T) {
	baseline := baselineGoroutines(t)

	pr, pw := io.Pipe()
	tr := Stdio(pr, io.Discard)
	t.Cleanup(func() { _ = tr.Close() })

	startStdioReadLoop(t, tr, pw, leakFrame)
	waitForGoroutines(t, baseline+1)

	if err := closeWithin(t, tr, "first stdio Close"); err != nil {
		t.Errorf("first stdio Close = %v, want nil", err)
	}
	if err := closeWithin(t, tr, "second stdio Close"); err != nil {
		t.Errorf("second stdio Close = %v, want nil: Close must be idempotent", err)
	}
	assertGoroutinesSettled(t, baseline, "stdio after two Close calls")
}

// leakReply is the stub HTTP edge the dialer tests use: it answers every request with a
// streamed body built by the test, so no network and no net/http goroutine takes part in
// the count.
type leakReply struct {
	body func(*http.Request) io.ReadCloser
}

// RoundTrip implements http.RoundTripper.
func (r leakReply) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       r.body(req),
		Request:    req,
	}, nil
}

// leakDial returns a Streamable HTTP dialer whose HTTP edge is the stub body builder. The
// transport is registered for Close so a failing assertion never strands its goroutine.
func leakDial(t *testing.T, body func(*http.Request) io.ReadCloser) core.Transport {
	t.Helper()

	client := &http.Client{Transport: leakReply{body: body}}
	tr, err := StreamableHTTPDial("http://leak.invalid/mcp", WithHTTPClient(client))
	if err != nil {
		t.Fatalf("StreamableHTTPDial: %v", err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}

// streamBody is a response body the test feeds in chunks. Like the standard transport's
// body, Read fails once the request context ends — the mechanism through which Close
// aborts the body and releases the dialer's reader goroutine (decision 0009).
type streamBody struct {
	ctx     context.Context
	chunks  chan []byte
	pending []byte
}

// newStreamBody returns a body bound to ctx, the request context.
func newStreamBody(ctx context.Context) *streamBody {
	return &streamBody{ctx: ctx, chunks: make(chan []byte, 1)}
}

// Read blocks for the next chunk or for the request context to end.
func (b *streamBody) Read(p []byte) (int, error) {
	for len(b.pending) == 0 {
		select {
		case chunk, ok := <-b.chunks:
			if !ok {
				return 0, io.EOF
			}
			b.pending = chunk
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		}
	}
	n := copy(p, b.pending)
	b.pending = b.pending[n:]
	return n, nil
}

// Close releases nothing: the body carries no resource.
func (b *streamBody) Close() error { return nil }

// droppedBody is a response body that yields one SSE event and then fails to read, the
// shape of a connection dropped mid-stream (decision 0010's terminal failure).
type droppedBody struct {
	first []byte
	sent  bool
}

// Read returns the first chunk once and a read error afterwards.
func (b *droppedBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, b.first), nil
	}
	return 0, errors.New("simulated connection drop")
}

// Close releases nothing: the body carries no resource.
func (b *droppedBody) Close() error { return nil }

// TestStreamableHTTPDialReleasesGoroutineOnClose pins that the reader goroutine Send starts
// to stream a response body is gone once Close returns: Close cancels the transport's
// lifetime context, which aborts the body (decision 0009, V20).
func TestStreamableHTTPDialReleasesGoroutineOnClose(t *testing.T) {
	baseline := baselineGoroutines(t)

	tr := leakDial(t, func(req *http.Request) io.ReadCloser {
		body := newStreamBody(req.Context())
		body.chunks <- []byte(leakSSEEvent)
		return body
	})

	ctx, cancel := context.WithTimeout(context.Background(), leakSettleTimeout)
	defer cancel()
	if err := tr.Send(ctx, []byte(leakFrame)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitForGoroutines(t, baseline+1)

	frame, err := tr.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if string(frame) != leakSSEData {
		t.Errorf("Receive = %q, want %q", frame, leakSSEData)
	}

	if err := closeWithin(t, tr, "streamable http dialer Close"); err != nil {
		t.Errorf("streamable http dialer Close = %v, want nil", err)
	}
	assertGoroutinesSettled(t, baseline, "streamable http dialer after Close")
}

// TestStreamableHTTPDialReleasesGoroutineOnContextCancellation pins the dialer's release
// path that is not Close: a response body that fails cancels the transport's lifetime
// context (decision 0010), and that cancellation alone releases the reader goroutine.
func TestStreamableHTTPDialReleasesGoroutineOnContextCancellation(t *testing.T) {
	baseline := baselineGoroutines(t)

	tr := leakDial(t, func(*http.Request) io.ReadCloser {
		return &droppedBody{first: []byte(leakSSEEvent)}
	})

	ctx, cancel := context.WithTimeout(context.Background(), leakSettleTimeout)
	defer cancel()
	if err := tr.Send(ctx, []byte(leakFrame)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitForGoroutines(t, baseline+1)

	frame, err := tr.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if string(frame) != leakSSEData {
		t.Errorf("Receive = %q, want %q", frame, leakSSEData)
	}

	// The following read fails, which cancels the transport's lifetime context; no Close
	// is called before the count is asserted below.
	start := time.Now()
	_, err = tr.Receive(ctx)
	if elapsed := time.Since(start); elapsed > closeTimeout {
		t.Fatalf("Receive returned after %v once the body failed, want under %v: the failure must cancel the transport's lifetime", elapsed, closeTimeout)
	}
	if !errors.Is(err, core.ErrTransport) {
		t.Fatalf("Receive after the body failure = %v, want a typed transport error (errors.Is(err, core.ErrTransport))", err)
	}
	assertGoroutinesSettled(t, baseline, "streamable http dialer after the body failure cancelled its lifetime")
}

// TestStreamableHTTPDialCloseIsIdempotentAndNonBlocking pins the two Close rules of
// transport.md Section 1 for the dialer with a reader goroutine streaming a body: a second
// Close returns nil without a panic, and neither Close call waits on the goroutine it
// releases.
func TestStreamableHTTPDialCloseIsIdempotentAndNonBlocking(t *testing.T) {
	baseline := baselineGoroutines(t)

	tr := leakDial(t, func(req *http.Request) io.ReadCloser {
		body := newStreamBody(req.Context())
		body.chunks <- []byte(leakSSEEvent)
		return body
	})

	ctx, cancel := context.WithTimeout(context.Background(), leakSettleTimeout)
	defer cancel()
	if err := tr.Send(ctx, []byte(leakFrame)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitForGoroutines(t, baseline+1)

	if err := closeWithin(t, tr, "first streamable http dialer Close"); err != nil {
		t.Errorf("first streamable http dialer Close = %v, want nil", err)
	}
	if err := closeWithin(t, tr, "second streamable http dialer Close"); err != nil {
		t.Errorf("second streamable http dialer Close = %v, want nil: Close must be idempotent", err)
	}
	assertGoroutinesSettled(t, baseline, "streamable http dialer after two Close calls")
}
