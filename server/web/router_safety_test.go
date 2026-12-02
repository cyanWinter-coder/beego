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

package web

import (
	stdcontext "context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/beego/beego/v2/server/web/context"
)

// disconnectRecorder is a ResponseWriter whose first write fails as if the client
// had gone away, while still recording how many writes reached the underlying layer.
type disconnectRecorder struct {
	*httptest.ResponseRecorder
	writeErr     error
	headerWrites int
	bodyWrites   int
}

func (d *disconnectRecorder) WriteHeader(code int) {
	d.headerWrites++
	d.ResponseRecorder.WriteHeader(code)
}

func (d *disconnectRecorder) Write(p []byte) (int, error) {
	d.bodyWrites++
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	return d.ResponseRecorder.Write(p)
}

func TestServeHTTPClientDisconnectWhileReading(t *testing.T) {
	_MaxMemory := BConfig.MaxMemory
	_CopyRequestBody := BConfig.CopyRequestBody
	BConfig.CopyRequestBody = true
	BConfig.MaxMemory = 64
	BeeApp.Cfg.CopyRequestBody = true
	BeeApp.Cfg.MaxMemory = 64
	defer func() {
		BConfig.CopyRequestBody = _CopyRequestBody
		BConfig.MaxMemory = _MaxMemory
		BeeApp.Cfg.CopyRequestBody = _CopyRequestBody
		BeeApp.Cfg.MaxMemory = _MaxMemory
	}()

	handler := NewControllerRegister()
	handler.Post("/truncated", func(ctx *context.Context) {
		ctx.Output.Body([]byte("should not run"))
	})

	// the stream stops mid-payload with a cancellation instead of EOF
	r := httptest.NewRequest(http.MethodPost, "/truncated", &cancelReader{data: []byte("a=1&b=2&c=")})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d for a dropped connection", w.Code, http.StatusBadRequest)
	}
	if strings.Contains(w.Body.String(), "should not run") {
		t.Fatal("handler must not run after the request body failed to read")
	}
}

type cancelReader struct {
	data []byte
}

func (cr *cancelReader) Read(p []byte) (int, error) {
	if len(cr.data) == 0 {
		return 0, stdcontext.Canceled
	}
	n := copy(p, cr.data)
	cr.data = cr.data[n:]
	return n, nil
}

func (cr *cancelReader) Close() error { return nil }

func TestServeHTTPOutputHasSingleTerminalState(t *testing.T) {
	handler := NewControllerRegister()
	handler.Get("/fail", func(ctx *context.Context) {
		// the first write fails (client gone); the framework must not attempt a
		// second terminal write for this request.
		ctx.Output.Body([]byte("payload"))
	})

	disconnect := &net.OpError{Op: "write", Net: "tcp", Err: errors.New("broken pipe")}
	w := &disconnectRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		writeErr:         disconnect,
	}
	r := httptest.NewRequest(http.MethodGet, "/fail", nil)
	handler.ServeHTTP(w, r)

	if w.bodyWrites != 1 {
		t.Fatalf("expected exactly one body write to reach the connection, got %d", w.bodyWrites)
	}
	if w.headerWrites > 1 {
		t.Fatalf("expected at most one WriteHeader, got %d", w.headerWrites)
	}
}

// TestServeHTTPRecoverDoesNotRewriteAfterFailure verifies that when a handler fails
// to write (client gone) and then panics, the recover handler cannot emit a second
// terminal response onto the broken connection.
func TestServeHTTPRecoverDoesNotRewriteAfterFailure(t *testing.T) {
	oldRecoverPanic := BConfig.RecoverPanic
	BConfig.RecoverPanic = true
	defer func() { BConfig.RecoverPanic = oldRecoverPanic }()

	handler := NewControllerRegister()
	handler.Get("/panic-after-fail", func(ctx *context.Context) {
		ctx.Output.Body([]byte("first attempt"))
		panic("boom after write failure")
	})

	disconnect := &net.OpError{Op: "write", Net: "tcp", Err: errors.New("connection reset by peer")}
	w := &disconnectRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		writeErr:         disconnect,
	}
	r := httptest.NewRequest(http.MethodGet, "/panic-after-fail", nil)
	handler.ServeHTTP(w, r)

	if w.bodyWrites != 1 {
		t.Fatalf("the recover handler must not write again, got %d body writes", w.bodyWrites)
	}
	// the recorded header status reflects the failed 200 attempt, never a second code
	if w.headerWrites > 1 {
		t.Fatalf("expected at most one WriteHeader across handler and recover, got %d", w.headerWrites)
	}
}

// TestServeHTTPFormOversizedBodyReturns413 keeps oversized form bodies on the 413
// branch, distinct from client disconnects (400) and other parse failures (500).
func TestServeHTTPFormOversizedBodyReturns413(t *testing.T) {
	_MaxMemory := BConfig.MaxMemory
	_CopyRequestBody := BConfig.CopyRequestBody
	BConfig.CopyRequestBody = false
	BConfig.MaxMemory = 8
	BeeApp.Cfg.CopyRequestBody = false
	BeeApp.Cfg.MaxMemory = 8
	defer func() {
		BConfig.CopyRequestBody = _CopyRequestBody
		BConfig.MaxMemory = _MaxMemory
		BeeApp.Cfg.CopyRequestBody = _CopyRequestBody
		BeeApp.Cfg.MaxMemory = _MaxMemory
	}()

	handler := NewControllerRegister()
	handler.Post("/form", func(ctx *context.Context) {
		ctx.Output.Body([]byte("ok"))
	})

	// a single form value longer than the MaxBytesReader limit -> 413, not 500
	r := httptest.NewRequest(http.MethodPost, "/form",
		strings.NewReader("a="+strings.Repeat("x", 32)))
	r.Header.Set("Content-Type", context.ApplicationForm)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}
