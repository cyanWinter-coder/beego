// Copyright 2026 beego Author. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package context

import (
	stdcontext "context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// failingWriter fails every write with the given error after recording the header once.
type failingWriter struct {
	headerWrites int
	err          error
}

func (f *failingWriter) Header() http.Header { return http.Header{} }

func (f *failingWriter) Write([]byte) (int, error) {
	return 0, f.err
}

func (f *failingWriter) WriteHeader(int) {
	f.headerWrites++
}

type timeoutNetErr struct{}

func (timeoutNetErr) Error() string   { return "i/o timeout" }
func (timeoutNetErr) Timeout() bool   { return true }
func (timeoutNetErr) Temporary() bool { return true }

func TestIsClientDisconnectErr(t *testing.T) {
	resetNetErr := errors.New("connection reset by peer")
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"context canceled", stdcontext.Canceled, true},
		{"eof", io.EOF, true},
		{"closed pipe", io.ErrClosedPipe, true},
		{"net closed", net.ErrClosed, true},
		{"plain error", errors.New("boom"), false},
		{"network reset", &net.OpError{Op: "write", Err: resetNetErr}, true},
		{"network timeout", timeoutNetErr{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsClientDisconnectErr(tc.err); got != tc.want {
				t.Errorf("IsClientDisconnectErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestResponseTerminalStateAfterWriteError(t *testing.T) {
	disconnect := errors.New("broken pipe")
	rec := &failingWriter{err: disconnect}
	r := &Response{}
	r.reset(rec)

	if _, err := r.Write([]byte("first")); !errors.Is(err, disconnect) {
		t.Fatalf("expected broken pipe error, got %v", err)
	}
	if !errors.Is(r.Err, disconnect) {
		t.Fatalf("expected Response.Err to keep first error, got %v", r.Err)
	}

	// the failed response must not allow a second terminal write
	n, err := r.Write([]byte("second"))
	if n != 0 || !errors.Is(err, disconnect) {
		t.Fatalf("second write must short-circuit, got n=%d err=%v", n, err)
	}
	if rec.headerWrites != 0 {
		t.Fatalf("no header write expected before WriteHeader, got %d", rec.headerWrites)
	}

	// WriteHeader is also blocked once the response is in an error terminal state
	r.WriteHeader(http.StatusInternalServerError)
	if rec.headerWrites != 0 {
		t.Fatalf("WriteHeader must be suppressed after a write error, got %d", rec.headerWrites)
	}
}

func TestResponseWriteHeaderOnce(t *testing.T) {
	rec := &failingWriter{}
	r := &Response{}
	r.reset(rec)

	r.WriteHeader(http.StatusTeapot)
	r.WriteHeader(http.StatusInternalServerError)

	if r.Status != http.StatusTeapot {
		t.Fatalf("status = %d, want %d", r.Status, http.StatusTeapot)
	}
	if rec.headerWrites != 1 {
		t.Fatalf("expected exactly one header write, got %d", rec.headerWrites)
	}
}

func TestResponseResetClearsTerminalState(t *testing.T) {
	rec := &failingWriter{err: errors.New("broken pipe")}
	r := &Response{}
	r.reset(rec)
	_, _ = r.Write([]byte("x"))
	if r.Err == nil {
		t.Fatal("expected error terminal state")
	}

	r.reset(httptest.NewRecorder())
	if r.Err != nil || r.Started || r.Status != 0 {
		t.Fatalf("reset must clear terminal state, got err=%v started=%v status=%d", r.Err, r.Started, r.Status)
	}
	if _, err := r.Write([]byte("ok")); err != nil {
		t.Fatalf("write after reset should succeed, got %v", err)
	}
}

func newBodyContext(t *testing.T, body string) *Context {
	t.Helper()
	ctx := NewContext()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	ctx.Reset(httptest.NewRecorder(), r)
	return ctx
}

func TestCopyBodyReadsWithinLimit(t *testing.T) {
	ctx := newBodyContext(t, "hello")
	got, err := ctx.Input.CopyBody(16)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("body = %q, want %q", got, "hello")
	}
	if string(ctx.Input.RequestBody) != "hello" {
		t.Fatalf("RequestBody = %q, want hello", ctx.Input.RequestBody)
	}
	// the replaced body is bounded and re-readable for completeness checks
	if _, err := io.ReadAll(ctx.Request.Body); err != nil {
		t.Fatalf("replaced body should be fully readable: %v", err)
	}
}

func TestCopyBodyEmptyBody(t *testing.T) {
	ctx := NewContext()
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	ctx.Reset(httptest.NewRecorder(), r)
	got, err := ctx.Input.CopyBody(16)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty body, got %q", got)
	}
}

// truncatedReader returns a partial payload then an error instead of EOF,
// simulating a client that drops the connection mid-request.
type truncatedReader struct {
	data []byte
}

func (tr *truncatedReader) Read(p []byte) (int, error) {
	if len(tr.data) == 0 {
		return 0, stdcontext.Canceled
	}
	n := copy(p, tr.data)
	tr.data = tr.data[n:]
	return n, nil
}

func (tr *truncatedReader) Close() error { return nil }

func TestCopyBodyPropagatesTruncation(t *testing.T) {
	ctx := NewContext()
	r := httptest.NewRequest(http.MethodPost, "/", &truncatedReader{data: []byte("partial")})
	ctx.Reset(httptest.NewRecorder(), r)

	if _, err := ctx.Input.CopyBody(64); !errors.Is(err, stdcontext.Canceled) {
		t.Fatalf("expected cancellation error for truncated body, got %v", err)
	}
	if ctx.Request.Body != nil {
		// a failed copy must not install a fake complete body
		if _, err := io.ReadAll(ctx.Request.Body); err == nil {
			t.Fatal("expected the replaced body to keep failing, but read succeeded")
		}
	}
}

func TestCopyBodyRejectsBadGzip(t *testing.T) {
	ctx := NewContext()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not-gzip"))
	r.Header.Set("Content-Encoding", "gzip")
	ctx.Reset(httptest.NewRecorder(), r)

	if _, err := ctx.Input.CopyBody(64); err == nil {
		t.Fatal("expected gzip decoding error, got nil")
	}
}

func TestBindJSONRejectsTruncatedBody(t *testing.T) {
	ctx := NewContext()
	full := `{"name":"beego"}`
	r := httptest.NewRequest(http.MethodPost, "/", &truncatedReader{data: []byte(full)})
	ctx.Reset(httptest.NewRecorder(), r)

	// simulate the router having copied a partial body into RequestBody
	if _, err := ctx.Input.CopyBody(64); err == nil {
		t.Fatal("test setup: expected the truncated copy to fail")
	}
	type payload struct {
		Name string
	}
	var p payload
	if err := ctx.BindJSON(&p); err == nil {
		t.Fatal("BindJSON must fail on a truncated body instead of binding partial data")
	}
}

func TestOutputBodyShortCircuitsAfterFailure(t *testing.T) {
	ctx := NewContext()
	disconnect := errors.New("broken pipe")
	rw := &failingWriter{err: disconnect}
	ctx.Reset(rw, httptest.NewRequest(http.MethodGet, "/", nil))
	ctx.Output.Reset(ctx)

	if err := ctx.Output.Body([]byte("first")); !errors.Is(err, disconnect) {
		t.Fatalf("expected write failure to propagate, got %v", err)
	}
	// a second Body call must not reach the underlying writer again
	if err := ctx.Output.Body([]byte("second")); !errors.Is(err, disconnect) {
		t.Fatalf("expected the second Body call to return the stored terminal error, got %v", err)
	}
}
