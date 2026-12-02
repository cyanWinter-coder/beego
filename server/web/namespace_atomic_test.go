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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/beego/beego/v2/server/web/context"
)

func atomicServe(h *ControllerRegister, method, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func atomicBody(body string) HandleFunc {
	return func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte(body))
	}
}

// TestNamespaceAtomicDuplicatePatterns verifies that a group containing the
// same resolved pattern twice is rejected before any tree mutation, and that
// the error names the namespace chain.
func TestNamespaceAtomicDuplicatePatterns(t *testing.T) {
	parent := NewNamespace("/api")
	c1 := NewNamespace("/shop").Get("/order/:id", atomicBody("one"))
	c2 := NewNamespace("/shop").Get("/order/:id", atomicBody("two"))
	c3 := NewNamespace("/other").Get("/item", atomicBody("three"))

	err := parent.NamespaceE(c1, c2, c3)
	require.Error(t, err)

	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictDuplicatePattern, conflict.Kind)
	assert.Equal(t, http.MethodGet, conflict.Method)
	assert.Contains(t, conflict.Pattern, "/shop/order/:id")

	msg := err.Error()
	assert.Contains(t, msg, "conflict")
	assert.Contains(t, msg, "/api")
	assert.Contains(t, msg, "/shop")
	assert.Contains(t, msg, "namespace chain")

	// Atomicity: none of the three children was merged into the receiver.
	assert.Empty(t, parent.handlers.routers)
	assert.Empty(t, parent.children)

	// And the receiver cannot serve any of the group's routes.
	w := atomicServe(parent.handlers, http.MethodGet, "/shop/order/7")
	assert.Equal(t, http.StatusNotFound, w.Code)
	w = atomicServe(parent.handlers, http.MethodGet, "/other/item")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// TestNamespaceAtomicDuplicateParamShapes checks that ":id" and ":name" at
// the same tree position are treated as the same pattern shape.
func TestNamespaceAtomicDuplicateParamShapes(t *testing.T) {
	parent := NewNamespace("/api")
	err := parent.NamespaceE(
		NewNamespace("/p").Get("/user/:id", atomicBody("id")),
		NewNamespace("/p").Get("/user/:name", atomicBody("name")),
	)
	require.Error(t, err)
	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictDuplicatePattern, conflict.Kind)
	assert.Empty(t, parent.handlers.routers)
}

// TestNamespaceAtomicDifferentControllerMethods verifies that the same route
// key bound to different controller actions is reported as a controller-method
// conflict with both bindings and the chain.
func TestNamespaceAtomicDifferentControllerMethods(t *testing.T) {
	parent := NewNamespace("/api")
	c1 := NewNamespace("/shop").Router("/user", &ExampleController{}, "get:Ping")
	c2 := NewNamespace("/shop").Router("/user", &ExampleController{}, "get:PingPointer")

	err := parent.NamespaceE(c1, c2)
	require.Error(t, err)

	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictControllerMethod, conflict.Kind)

	msg := err.Error()
	assert.Contains(t, msg, "/api -> /shop")
	assert.Contains(t, msg, "ExampleController.Ping")
	assert.Contains(t, msg, "ExampleController.PingPointer")
	assert.Empty(t, parent.handlers.routers)
}

// TestNamespaceAtomicDifferentMethodsAreCompatible ensures that the same path
// registered for different HTTP methods remains a valid, working REST setup.
func TestNamespaceAtomicDifferentMethodsAreCompatible(t *testing.T) {
	parent := NewNamespace("/api")
	require.NoError(t, parent.NamespaceE(
		NewNamespace("/x").Router("/y", &ExampleController{}, "get:Ping"),
		NewNamespace("/x").Router("/y", &ExampleController{}, "post:PingPointer"),
	))

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, parent))

	w := atomicServe(h, http.MethodGet, "/api/x/y")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, exampleBody, w.Body.String())

	w = atomicServe(h, http.MethodPost, "/api/x/y")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, examplePointerBody, w.Body.String())
}

// TestNamespaceAtomicNestedParamRoutes verifies normal parameter routing
// still works through the atomic validate-and-publish path.
func TestNamespaceAtomicNestedParamRoutes(t *testing.T) {
	root := NewNamespace("/v1")
	require.NoError(t, root.NamespaceE(
		NewNamespace("/admin").
			Get("/order/:id", func(ctx *context.Context) {
				_ = ctx.Output.Body([]byte(ctx.Input.Param(":id")))
			}),
	))

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, root))

	w := atomicServe(h, http.MethodGet, "/v1/admin/order/123")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "123", w.Body.String())
}

// TestNamespaceAtomicAutoRouter verifies AutoRouter registration and matching
// stay compatible with the atomic group path.
func TestNamespaceAtomicAutoRouter(t *testing.T) {
	root := NewNamespace("/v1")
	root.AutoRouter(&TestController{})

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, root))

	w := atomicServe(h, http.MethodGet, "/v1/test/list")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "i am list", w.Body.String())
}

// TestNamespaceAtomicCond405 verifies the namespace Cond policy still emits
// 405 through the atomic publish path.
func TestNamespaceAtomicCond405(t *testing.T) {
	ns := NewNamespace("/v2")
	ns.Cond(func(ctx *context.Context) bool {
		return ctx.Input.Domain() == "beego.vip"
	}).AutoRouter(&TestController{})

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, ns))

	w := atomicServe(h, http.MethodGet, "/v2/test/list")
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

// TestNamespaceAtomicPolicyConflict covers policy collisions inside a group
// and successful namespace-scoped policy merging/execution.
func TestNamespaceAtomicPolicyConflict(t *testing.T) {
	parent := NewNamespace("/api")
	c1 := NewNamespace("/p").Policy("/secure", http.MethodGet, func(*context.Context) {})
	c2 := NewNamespace("/p").Policy("/secure", http.MethodGet, func(*context.Context) {})

	err := parent.NamespaceE(c1, c2)
	require.Error(t, err)
	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictPolicy, conflict.Kind)
	assert.Contains(t, err.Error(), "/api -> /p")
	assert.Empty(t, parent.handlers.policies)
}

func TestNamespaceAtomicPolicyMergedAndExecuted(t *testing.T) {
	root := NewNamespace("/api",
		NSPolicy("/secure", http.MethodGet, func(ctx *context.Context) {
			ctx.Output.Header("X-Ns-Policy", "applied")
		}),
		NSGet("/secure", atomicBody("secured")),
	)

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, root))
	_, ok := h.policies[http.MethodGet]
	require.True(t, ok, "policy tree should be published")

	w := atomicServe(h, http.MethodGet, "/api/secure")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "applied", w.Header().Get("X-Ns-Policy"))
	assert.Equal(t, "secured", w.Body.String())
}

// TestNamespaceAtomicLegacyNamespacePanic ensures the fluent Namespace entry
// point panics with the chain-rich conflict message in beego's convention.
func TestNamespaceAtomicLegacyNamespacePanic(t *testing.T) {
	parent := NewNamespace("/api")
	c1 := NewNamespace("/shop").Get("/dup", atomicBody("a"))
	c2 := NewNamespace("/shop").Get("/dup", atomicBody("b"))

	var panicked interface{}
	func() {
		defer func() { panicked = recover() }()
		parent.Namespace(c1, c2)
	}()
	require.NotNil(t, panicked)
	msg, ok := panicked.(string)
	require.True(t, ok, "legacy registration panics with a string message, got %T", panicked)
	assert.Contains(t, msg, "conflict")
	assert.Contains(t, msg, "/api -> /shop")
	assert.Empty(t, parent.handlers.routers)
}

// TestNamespaceAtomicDeclarativeLinksPanicWithChain exercises the
// NewNamespace(prefix, NSNamespace(...)) construction style where the
// collision is detected while applying the nested links.
func TestNamespaceAtomicDeclarativeLinksPanicWithChain(t *testing.T) {
	var panicked interface{}
	func() {
		defer func() { panicked = recover() }()
		_ = NewNamespace("/api",
			NSNamespace("/shop", NSGet("/x", atomicBody("a"))),
			NSNamespace("/shop", NSGet("/x", atomicBody("b"))),
		)
	}()
	require.NotNil(t, panicked)
	msg := fmt.Sprint(panicked)
	assert.Contains(t, msg, "conflict")
	assert.Contains(t, msg, "/api")
	assert.Contains(t, msg, "/shop")
}

// TestNamespaceAtomicAddNamespaceBatch verifies the package-level group
// entry validates the whole batch before publishing to the active app.
func TestNamespaceAtomicAddNamespaceBatch(t *testing.T) {
	h := NewControllerRegister()
	old := BeeApp.Handlers
	BeeApp.Handlers = h
	defer func() { BeeApp.Handlers = old }()

	n1 := NewNamespace("/atomic-add").Get("/ok", atomicBody("one"))
	n2 := NewNamespace("/atomic-add").Get("/ok", atomicBody("two"))

	var panicked interface{}
	func() {
		defer func() { panicked = recover() }()
		AddNamespace(n1, n2)
	}()
	require.NotNil(t, panicked)
	assert.Contains(t, fmt.Sprint(panicked), "conflict")

	// Nothing from the batch reached the active register.
	assert.Empty(t, h.routers)
	w := atomicServe(h, http.MethodGet, "/atomic-add/ok")
	assert.Equal(t, http.StatusNotFound, w.Code)

	// AddNamespaceE reports the typed error instead of panicking.
	err := AddNamespaceE(n1, n2)
	require.Error(t, err)
	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Empty(t, h.routers)
}

// TestNamespaceAtomicRegisterGroupStrictTarget checks that
// RegisterNamespaceGroup rejects collisions against routes already published
// in the target and commits only when the full group is clean.
func TestNamespaceAtomicRegisterGroupStrictTarget(t *testing.T) {
	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h,
		NewNamespace("/api").Get("/exists", atomicBody("existing")),
	))

	// A new group colliding with the published route is rejected and the
	// target keeps serving the original registration.
	err := RegisterNamespaceGroup(h,
		NewNamespace("/api").Get("/exists", atomicBody("replacement")),
	)
	require.Error(t, err)
	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictDuplicatePattern, conflict.Kind)

	w := atomicServe(h, http.MethodGet, "/api/exists")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "existing", w.Body.String())

	// A clean additional group commits atomically.
	require.NoError(t, RegisterNamespaceGroup(h,
		NewNamespace("/api").Get("/fresh", atomicBody("fresh")),
	))
	w = atomicServe(h, http.MethodGet, "/api/fresh")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "fresh", w.Body.String())
}

// TestNamespaceAtomicValidGroupCommitsAllChildren ensures a conflict-free
// multi-child batch publishes every branch.
func TestNamespaceAtomicValidGroupCommitsAllChildren(t *testing.T) {
	parent := NewNamespace("/api")
	require.NoError(t, parent.NamespaceE(
		NewNamespace("/shop").Get("/order/:id", func(ctx *context.Context) {
			_ = ctx.Output.Body([]byte("shop-" + ctx.Input.Param(":id")))
		}),
		NewNamespace("/crm").Get("/customer/:id", func(ctx *context.Context) {
			_ = ctx.Output.Body([]byte("crm-" + ctx.Input.Param(":id")))
		}),
	))

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, parent))

	w := atomicServe(h, http.MethodGet, "/api/shop/order/9")
	assert.Equal(t, "shop-9", w.Body.String())
	w = atomicServe(h, http.MethodGet, "/api/crm/customer/3")
	assert.Equal(t, "crm-3", w.Body.String())
}

// TestNamespaceChainString covers chain rendering edge cases.
func TestNamespaceChainString(t *testing.T) {
	assert.Equal(t, "/api -> /v1 -> /shop",
		NamespaceChain{"/api", "/v1", "/shop"}.String())
	assert.Equal(t, "/api -> /shop",
		NamespaceChain{"api", "/shop/"}.String())
	assert.Equal(t, "", NamespaceChain{"/"}.String())
	assert.True(t, strings.Contains(NamespaceChain{"/a", "/b"}.String(), "/a -> /b"))
}

// TestNamespaceAtomicNestedFilter verifies that namespace filters merged
// through the atomic child-group path keep matching nested paths.
func TestNamespaceAtomicNestedFilter(t *testing.T) {
	parent := NewNamespace("/api")
	child := NewNamespace("/shop").
		Filter("before", func(ctx *context.Context) {
			_ = ctx.Output.Body([]byte("filtered"))
		}).
		Get("/order/:id", func(ctx *context.Context) {
			_ = ctx.Output.Body([]byte(ctx.Input.Param(":id")))
		})

	require.NoError(t, parent.NamespaceE(child))

	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, parent))

	w := atomicServe(h, http.MethodGet, "/api/shop/order/9")
	assert.Equal(t, http.StatusOK, w.Code)
	// The before-router filter writes the body and short-circuits the route.
	assert.Equal(t, "filtered", w.Body.String())
}

// TestNamespaceAtomicConflictWithExistingReceiverRoute ensures a collision
// between a new child group and a route already on the receiver aborts the
// batch while leaving the receiver's existing registration intact.
func TestNamespaceAtomicConflictWithExistingReceiverRoute(t *testing.T) {
	parent := NewNamespace("/api")
	parent.Get("/shop/x", atomicBody("direct"))
	child := NewNamespace("/shop").Get("/x", atomicBody("child"))

	err := parent.NamespaceE(child)
	require.Error(t, err)
	var conflict *NamespaceConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, NamespaceConflictDuplicatePattern, conflict.Kind)
	assert.Contains(t, err.Error(), "/api")
	assert.Contains(t, err.Error(), "/shop")

	// The receiver still publishes its original direct route unchanged.
	h := NewControllerRegister()
	require.NoError(t, RegisterNamespaceGroup(h, parent))
	w := atomicServe(h, http.MethodGet, "/api/shop/x")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "direct", w.Body.String())
}
