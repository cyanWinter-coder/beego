// Copyright 2020
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package web

import (
	"fmt"
	"github.com/beego/beego/v2/server/web/context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewHttpServerWithCfg(t *testing.T) {
	BConfig.AppName = "Before"
	svr := NewHttpServerWithCfg(BConfig)
	svr.Cfg.AppName = "hello"
	assert.Equal(t, "hello", BConfig.AppName)
}

func TestServerCtrlGet(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/user", nil)
	w := httptest.NewRecorder()

	CtrlGet("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlGet can't run")
	}
}

func TestServerCtrlPost(t *testing.T) {
	r, _ := http.NewRequest(http.MethodPost, "/user", nil)
	w := httptest.NewRecorder()

	CtrlPost("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlPost can't run")
	}
}

func TestServerCtrlHead(t *testing.T) {
	r, _ := http.NewRequest(http.MethodHead, "/user", nil)
	w := httptest.NewRecorder()

	CtrlHead("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlHead can't run")
	}
}

func TestServerCtrlPut(t *testing.T) {
	r, _ := http.NewRequest(http.MethodPut, "/user", nil)
	w := httptest.NewRecorder()

	CtrlPut("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlPut can't run")
	}
}

func TestServerCtrlPatch(t *testing.T) {
	r, _ := http.NewRequest(http.MethodPatch, "/user", nil)
	w := httptest.NewRecorder()

	CtrlPatch("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlPatch can't run")
	}
}

func TestServerCtrlDelete(t *testing.T) {
	r, _ := http.NewRequest(http.MethodDelete, "/user", nil)
	w := httptest.NewRecorder()

	CtrlDelete("/user", ExampleController.Ping)
	BeeApp.Handlers.ServeHTTP(w, r)
	if w.Body.String() != exampleBody {
		t.Errorf("TestServerCtrlDelete can't run")
	}
}

func TestServerCtrlAny(t *testing.T) {
	CtrlAny("/user", ExampleController.Ping)

	for method := range HTTPMETHOD {
		r, _ := http.NewRequest(method, "/user", nil)
		w := httptest.NewRecorder()
		BeeApp.Handlers.ServeHTTP(w, r)
		if w.Body.String() != exampleBody {
			t.Errorf("TestServerCtrlAny can't run")
		}
	}
}

// ExampleHttpServer_InsertFilter_withReturnOnOutput is an example of how to use HttpServer.InsertFilter use withReturnOnOutput opts
// If you set WithReturnOnOutput to true at the beginning, all subsequent filters will be skipped.
// Note that WithReturnOnOutput only takes effect on filters at the AfterExec and FinishRouter positions.
func ExampleHttpServer_InsertFilter_withReturnOnOutputFirst() {

	doBizWithFilter(func(app *HttpServer) {
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process first")
		}, WithReturnOnOutput(true))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process second")
		}, WithReturnOnOutput(false))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))
	})

	// Output:
	// hello world
}

// ExampleHttpServer_InsertFilter_withReturnOnOutput1 is an example of how to use HttpServer.InsertFilter use withReturnOnOutput opts
// If you set WithReturnOnOutput to false at the beginning, the current filter will take effect.
// Note that WithReturnOnOutput only takes effect on filters at the AfterExec and FinishRouter positions.
func ExampleHttpServer_InsertFilter_withReturnOnOutput() {

	doBizWithFilter(func(app *HttpServer) {

		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process second")
		}, WithReturnOnOutput(false))

		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process first")
		}, WithReturnOnOutput(true))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))

	})

	// Output:
	// hello world
	// AfterExec filter process second
}

// ExampleHttpServer_InsertFilter is an example of how to use HttpServer.InsertFilter
func ExampleHttpServer_InsertFilter() {

	doBizWithFilter(func(app *HttpServer) {
		app.InsertFilter("*", BeforeStatic, func(ctx *context.Context) {
			fmt.Println("BeforeStatic filter process")
		})

		app.InsertFilter("*", BeforeRouter, func(ctx *context.Context) {
			fmt.Println("BeforeRouter filter process")
		})

		app.InsertFilter("*", BeforeExec, func(ctx *context.Context) {
			fmt.Println("BeforeExec filter process")
		})

		// need to set the WithReturnOnOutput false
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process")
		}, WithReturnOnOutput(false))

		// need to set the WithReturnOnOutput false
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))

	})
	// Output:
	// BeforeStatic filter process
	// BeforeRouter filter process
	// BeforeExec filter process
	// hello world
	// AfterExec filter process
	// FinishRouter filter process
}

// ExampleInsertFilter_withReturnOnOutputFirst is an example of how to use InsertFilter use withReturnOnOutput opts
// If you set WithReturnOnOutput to true at the beginning, all subsequent filters will be skipped.
// Note that WithReturnOnOutput only takes effect on filters at the AfterExec and FinishRouter positions.
func ExampleInsertFilter_withReturnOnOutputFirst() {

	doBizWithFilter(func(app *HttpServer) {
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process first")
		}, WithReturnOnOutput(true))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process second")
		}, WithReturnOnOutput(false))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))
	})

	// Output:
	// hello world
}

// ExampleInsertFilter_withReturnOnOutput is an example of how to use InsertFilter use withReturnOnOutput opts
// If you set WithReturnOnOutput to false at the beginning, the current filter will take effect.
// Note that WithReturnOnOutput only takes effect on filters at the AfterExec and FinishRouter positions.
func ExampleInsertFilter_withReturnOnOutput() {

	doBizWithFilter(func(app *HttpServer) {

		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process second")
		}, WithReturnOnOutput(false))

		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process first")
		}, WithReturnOnOutput(true))

		// had set WithReturnOnOutput(true) this filter will be ignored
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))

	})

	// Output:
	// hello world
	// AfterExec filter process second
}

// ExampleInsertFilter is an example of how to use InsertFilter
func ExampleInsertFilter() {

	doBizWithFilter(func(app *HttpServer) {
		app.InsertFilter("*", BeforeStatic, func(ctx *context.Context) {
			fmt.Println("BeforeStatic filter process")
		})

		app.InsertFilter("*", BeforeRouter, func(ctx *context.Context) {
			fmt.Println("BeforeRouter filter process")
		})

		app.InsertFilter("*", BeforeExec, func(ctx *context.Context) {
			fmt.Println("BeforeExec filter process")
		})

		// need to set the WithReturnOnOutput false
		app.InsertFilter("*", AfterExec, func(ctx *context.Context) {
			fmt.Println("AfterExec filter process")
		}, WithReturnOnOutput(false))

		// need to set the WithReturnOnOutput false
		app.InsertFilter("*", FinishRouter, func(ctx *context.Context) {
			fmt.Println("FinishRouter filter process")
		}, WithReturnOnOutput(false))

	})
	// Output:
	// BeforeStatic filter process
	// BeforeRouter filter process
	// BeforeExec filter process
	// hello world
	// AfterExec filter process
	// FinishRouter filter process
}

func doBizWithFilter(addFilter func(app *HttpServer)) {
	app := NewHttpServerWithCfg(newBConfig())
	app.Cfg.CopyRequestBody = true
	path := "/api/hello"
	app.Get(path, func(ctx *context.Context) {
		s := "hello world"
		fmt.Println(s)
		_ = ctx.Resp(s)
	})

	addFilter(app)

	reader := strings.NewReader("")
	req := httptest.NewRequest("GET", path, reader)
	req.Header.Set("Accept", "*/*")

	w := httptest.NewRecorder()
	app.Handlers.ServeHTTP(w, req)
}

// A listener that fails to start in graceful mode must roll back the
// listeners that did start, instead of leaving the process half-closed.
func TestGracefulRunRollsBackOnPartialListenerFailure(t *testing.T) {
	// app.Run locks the view paths globally via initBeforeHTTPRun;
	// restore the package state so later tests are unaffected
	defer func() { beeViewPathTemplateLocked = false }()

	freePort := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}

	cfg := newBConfig()
	cfg.Listen.Graceful = true
	cfg.Listen.EnableHTTP = true
	cfg.Listen.EnableHTTPS = true
	cfg.Listen.HTTPAddr = "127.0.0.1"
	cfg.Listen.HTTPSAddr = "127.0.0.1"
	cfg.Listen.HTTPPort = freePort()
	cfg.Listen.HTTPSPort = freePort()
	// the HTTPS listener fails to start: the cert files do not exist
	cfg.Listen.HTTPSCertFile = "testdata/not-exist-cert.pem"
	cfg.Listen.HTTPSKeyFile = "testdata/not-exist-key.pem"

	app := NewHttpServerWithCfg(cfg)

	done := make(chan struct{})
	go func() {
		app.Run("")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not return after a partial listener failure")
	}

	// the HTTP listener must have been rolled back
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.Listen.HTTPPort), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("HTTP listener is still open after the rollback")
	}
}
