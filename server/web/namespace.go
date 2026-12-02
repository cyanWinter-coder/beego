// Copyright 2014 beego Author. All Rights Reserved.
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
	"path"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"

	beecontext "github.com/beego/beego/v2/server/web/context"
)

type namespaceCond func(*beecontext.Context) bool

// LinkNamespace used as link action
type LinkNamespace func(*Namespace)

// Namespace is store all the info
type Namespace struct {
	prefix   string
	handlers *ControllerRegister

	// chain is the canonical prefix chain from the registration root to this
	// namespace (e.g. ["/api", "/v1"]). It is used to render conflict
	// diagnostics that point at the nested namespace chain.
	chain []string
	// children keeps the direct sub-namespaces merged through Namespace so
	// that chain metadata can be re-stamped when the tree is attached.
	children []*Namespace
}

// NewNamespace get new Namespace
func NewNamespace(prefix string, params ...LinkNamespace) *Namespace {
	ns := &Namespace{
		prefix:   prefix,
		handlers: NewControllerRegister(),
		chain:    []string{normalizeChainSegment(prefix)},
	}
	// Routes registered directly on this namespace inherit its chain.
	ns.handlers.nsChain = append([]string(nil), ns.chain...)
	for _, p := range params {
		p(ns)
	}
	return ns
}

// Cond set condition function
// if cond return true can run this namespace, else can't
// usage:
//
//	ns.Cond(func (ctx *context.Context) bool{
//	      if ctx.Input.Domain() == "api.beego.vip" {
//	        return true
//	      }
//	      return false
//	  })
//
// Cond as the first filter
func (n *Namespace) Cond(cond namespaceCond) *Namespace {
	fn := func(ctx *beecontext.Context) {
		if !cond(ctx) {
			exception("405", ctx)
		}
	}
	if v := n.handlers.filters[BeforeRouter]; len(v) > 0 {
		mr := new(FilterRouter)
		mr.tree = NewTree()
		mr.pattern = "*"
		mr.filterFunc = fn
		mr.tree.AddRouter("*", true)
		n.handlers.filters[BeforeRouter] = append([]*FilterRouter{mr}, v...)
	} else {
		n.handlers.InsertFilter("*", BeforeRouter, fn)
	}
	return n
}

// Filter add filter in the Namespace
// action has before & after
// FilterFunc
// usage:
//
//	Filter("before", func (ctx *context.Context){
//	      _, ok := ctx.Input.Session("uid").(int)
//	      if !ok && ctx.Request.RequestURI != "/login" {
//	         ctx.Redirect(302, "/login")
//	       }
//	  })
func (n *Namespace) Filter(action string, filter ...FilterFunc) *Namespace {
	var a int
	if action == "before" {
		a = BeforeRouter
	} else if action == "after" {
		a = FinishRouter
	}
	for _, f := range filter {
		n.handlers.InsertFilter("*", a, f, WithReturnOnOutput(true))
	}
	return n
}

// Router same as beego.Rourer
// refer: https://godoc.org/github.com/beego/beego/v2#Router
func (n *Namespace) Router(rootpath string, c ControllerInterface, mappingMethods ...string) *Namespace {
	n.handlers.Add(rootpath, c, WithRouterMethods(c, mappingMethods...))
	return n
}

// AutoRouter same as beego.AutoRouter
// refer: https://godoc.org/github.com/beego/beego/v2#AutoRouter
func (n *Namespace) AutoRouter(c ControllerInterface) *Namespace {
	n.handlers.AddAuto(c)
	return n
}

// AutoPrefix same as beego.AutoPrefix
// refer: https://godoc.org/github.com/beego/beego/v2#AutoPrefix
func (n *Namespace) AutoPrefix(prefix string, c ControllerInterface) *Namespace {
	n.handlers.AddAutoPrefix(prefix, c)
	return n
}

// Get same as beego.Get
// refer: https://godoc.org/github.com/beego/beego/v2#Get
func (n *Namespace) Get(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Get(rootpath, f)
	return n
}

// Post same as beego.Post
// refer: https://godoc.org/github.com/beego/beego/v2#Post
func (n *Namespace) Post(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Post(rootpath, f)
	return n
}

// Delete same as beego.Delete
// refer: https://godoc.org/github.com/beego/beego/v2#Delete
func (n *Namespace) Delete(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Delete(rootpath, f)
	return n
}

// Put same as beego.Put
// refer: https://godoc.org/github.com/beego/beego/v2#Put
func (n *Namespace) Put(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Put(rootpath, f)
	return n
}

// Head same as beego.Head
// refer: https://godoc.org/github.com/beego/beego/v2#Head
func (n *Namespace) Head(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Head(rootpath, f)
	return n
}

// Options same as beego.Options
// refer: https://godoc.org/github.com/beego/beego/v2#Options
func (n *Namespace) Options(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Options(rootpath, f)
	return n
}

// Patch same as beego.Patch
// refer: https://godoc.org/github.com/beego/beego/v2#Patch
func (n *Namespace) Patch(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Patch(rootpath, f)
	return n
}

// Any same as beego.Any
// refer: https://godoc.org/github.com/beego/beego/v2#Any
func (n *Namespace) Any(rootpath string, f HandleFunc) *Namespace {
	n.handlers.Any(rootpath, f)
	return n
}

// Handler same as beego.Handler
// refer: https://godoc.org/github.com/beego/beego/v2#Handler
func (n *Namespace) Handler(rootpath string, h http.Handler) *Namespace {
	n.handlers.Handler(rootpath, h)
	return n
}

// Include add include class
// refer: https://godoc.org/github.com/beego/beego/v2#Include
func (n *Namespace) Include(cList ...ControllerInterface) *Namespace {
	n.handlers.Include(cList...)
	return n
}

// CtrlGet same as beego.CtrlGet
func (n *Namespace) CtrlGet(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlGet(rootpath, f)
	return n
}

// CtrlPost same as beego.CtrlPost
func (n *Namespace) CtrlPost(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlPost(rootpath, f)
	return n
}

// CtrlDelete same as beego.CtrlDelete
func (n *Namespace) CtrlDelete(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlDelete(rootpath, f)
	return n
}

// CtrlPut same as beego.CtrlPut
func (n *Namespace) CtrlPut(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlPut(rootpath, f)
	return n
}

// CtrlHead same as beego.CtrlHead
func (n *Namespace) CtrlHead(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlHead(rootpath, f)
	return n
}

// CtrlOptions same as beego.CtrlOptions
func (n *Namespace) CtrlOptions(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlOptions(rootpath, f)
	return n
}

// CtrlPatch same as beego.CtrlPatch
func (n *Namespace) CtrlPatch(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlPatch(rootpath, f)
	return n
}

// Any same as beego.CtrlAny
func (n *Namespace) CtrlAny(rootpath string, f interface{}) *Namespace {
	n.handlers.CtrlAny(rootpath, f)
	return n
}

// Namespace add nest Namespace
// usage:
// ns := beego.NewNamespace(“/v1”).
// Namespace(
//
//	beego.NewNamespace("/shop").
//	    Get("/:id", func(ctx *context.Context) {
//	        ctx.Output.Body([]byte("shopinfo"))
//	}),
//	beego.NewNamespace("/order").
//	    Get("/:id", func(ctx *context.Context) {
//	        ctx.Output.Body([]byte("orderinfo"))
//	}),
//	beego.NewNamespace("/crm").
//	    Get("/:id", func(ctx *context.Context) {
//	        ctx.Output.Body([]byte("crminfo"))
//	}),
//
// )
func (n *Namespace) Namespace(ns ...*Namespace) *Namespace {
	// Validate the whole group (including collisions with routes already
	// merged into n) before touching any tree. On conflict the typed
	// *NamespaceConflictError is returned by NamespaceE; the legacy fluent
	// entry point follows beego's registration-time panic convention and
	// panics with the chain-rich message.
	if err := n.registerChildren(ns); err != nil {
		panic(err.Error())
	}
	return n
}

// AddNamespace register Namespace into beego.Handler
// support multi Namespace
//
// The whole group is validated atomically before publication: duplicate
// patterns, conflicting controller method bindings and policy collisions
// inside the group abort the registration with a panic whose message names
// the namespace chain of every conflicting entry. On failure BeeApp's router
// tree is left untouched. Use AddNamespaceE to handle the error instead of a
// panic, or RegisterNamespaceGroup to additionally validate against routes
// already published in a target ControllerRegister.
func AddNamespace(nl ...*Namespace) {
	if err := addNamespaces(BeeApp.Handlers, nl, false); err != nil {
		panic(err.Error())
	}
}

func addPrefix(t *Tree, prefix string) {
	for _, v := range t.fixrouters {
		addPrefix(v, prefix)
	}
	if t.wildcard != nil {
		addPrefix(t.wildcard, prefix)
	}
	for _, l := range t.leaves {
		if c, ok := l.runObject.(*ControllerInfo); ok {
			if !strings.HasPrefix(c.pattern, prefix) {
				c.pattern = prefix + c.pattern
			}
		}
	}
}

// NSCond is Namespace Condition
func NSCond(cond namespaceCond) LinkNamespace {
	return func(ns *Namespace) {
		ns.Cond(cond)
	}
}

// NSBefore Namespace BeforeRouter filter
func NSBefore(filterList ...FilterFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Filter("before", filterList...)
	}
}

// NSAfter add Namespace FinishRouter filter
func NSAfter(filterList ...FilterFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Filter("after", filterList...)
	}
}

// NSInclude Namespace Include ControllerInterface
func NSInclude(cList ...ControllerInterface) LinkNamespace {
	return func(ns *Namespace) {
		ns.Include(cList...)
	}
}

// NSRouter call Namespace Router
func NSRouter(rootpath string, c ControllerInterface, mappingMethods ...string) LinkNamespace {
	return func(ns *Namespace) {
		ns.Router(rootpath, c, mappingMethods...)
	}
}

// NSGet call Namespace Get
func NSGet(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Get(rootpath, f)
	}
}

// NSPost call Namespace Post
func NSPost(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Post(rootpath, f)
	}
}

// NSHead call Namespace Head
func NSHead(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Head(rootpath, f)
	}
}

// NSPut call Namespace Put
func NSPut(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Put(rootpath, f)
	}
}

// NSDelete call Namespace Delete
func NSDelete(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Delete(rootpath, f)
	}
}

// NSAny call Namespace Any
func NSAny(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Any(rootpath, f)
	}
}

// NSOptions call Namespace Options
func NSOptions(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Options(rootpath, f)
	}
}

// NSPatch call Namespace Patch
func NSPatch(rootpath string, f HandleFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Patch(rootpath, f)
	}
}

// NSCtrlGet call Namespace CtrlGet
func NSCtrlGet(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlGet(rootpath, f)
	}
}

// NSCtrlPost call Namespace CtrlPost
func NSCtrlPost(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlPost(rootpath, f)
	}
}

// NSCtrlHead call Namespace CtrlHead
func NSCtrlHead(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlHead(rootpath, f)
	}
}

// NSCtrlPut call Namespace CtrlPut
func NSCtrlPut(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlPut(rootpath, f)
	}
}

// NSCtrlDelete call Namespace CtrlDelete
func NSCtrlDelete(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlDelete(rootpath, f)
	}
}

// NSCtrlAny call Namespace CtrlAny
func NSCtrlAny(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlAny(rootpath, f)
	}
}

// NSCtrlOptions call Namespace CtrlOptions
func NSCtrlOptions(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlOptions(rootpath, f)
	}
}

// NSCtrlPatch call Namespace CtrlPatch
func NSCtrlPatch(rootpath string, f interface{}) LinkNamespace {
	return func(ns *Namespace) {
		ns.CtrlPatch(rootpath, f)
	}
}

// NSAutoRouter call Namespace AutoRouter
func NSAutoRouter(c ControllerInterface) LinkNamespace {
	return func(ns *Namespace) {
		ns.AutoRouter(c)
	}
}

// NSAutoPrefix call Namespace AutoPrefix
func NSAutoPrefix(prefix string, c ControllerInterface) LinkNamespace {
	return func(ns *Namespace) {
		ns.AutoPrefix(prefix, c)
	}
}

// NSNamespace add sub Namespace
func NSNamespace(prefix string, params ...LinkNamespace) LinkNamespace {
	return func(ns *Namespace) {
		n := NewNamespace(prefix, params...)
		ns.Namespace(n)
	}
}

// NSHandler add handler
func NSHandler(rootpath string, h http.Handler) LinkNamespace {
	return func(ns *Namespace) {
		ns.Handler(rootpath, h)
	}
}

// NamespaceChain is the ordered list of namespace prefixes that lead to a
// registered route or policy. For a registration built as
//
//	NewNamespace("/api", NSNamespace("/v1", NSGet("/user/:id", h)))
//
// the chain is ["/api", "/v1"]. The chain is attached to conflict reports so
// that a collision can be located inside the nested namespace tree instead
// of only showing the final request path.
type NamespaceChain []string

// normalizeChainSegment canonicalizes one chain segment: surrounding spaces
// are trimmed and a leading slash is guaranteed.
func normalizeChainSegment(seg string) string {
	seg = strings.TrimSpace(seg)
	if seg == "" {
		return ""
	}
	if !strings.HasPrefix(seg, "/") {
		seg = "/" + seg
	}
	return strings.TrimRight(seg, "/")
}

// String renders the chain as "/api -> /v1 -> /shop".
func (c NamespaceChain) String() string {
	parts := make([]string, 0, len(c))
	for _, seg := range c {
		if normalized := normalizeChainSegment(seg); normalized != "" {
			parts = append(parts, normalized)
		}
	}
	return strings.Join(parts, " -> ")
}

// joinChain concatenates two chains and normalizes every segment.
func joinChain(head, tail NamespaceChain) NamespaceChain {
	out := make(NamespaceChain, 0, len(head)+len(tail))
	for _, seg := range head {
		if normalized := normalizeChainSegment(seg); normalized != "" {
			out = append(out, normalized)
		}
	}
	for _, seg := range tail {
		if normalized := normalizeChainSegment(seg); normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

// NamespaceConflictKind classifies the kind of collision found while
// validating a namespace registration group.
type NamespaceConflictKind string

const (
	// NamespaceConflictDuplicatePattern means the same HTTP method and the
	// same resolved pattern is registered more than once in the group.
	NamespaceConflictDuplicatePattern NamespaceConflictKind = "duplicate-pattern"
	// NamespaceConflictControllerMethod means the same route key is bound to
	// different controller types or controller action methods.
	NamespaceConflictControllerMethod NamespaceConflictKind = "different-controller-method"
	// NamespaceConflictPolicy means two namespace policies collide on the
	// same method and pattern.
	NamespaceConflictPolicy NamespaceConflictKind = "policy-conflict"
)

// NamespaceConflictEntry describes one registration participating in a
// conflict.
type NamespaceConflictEntry struct {
	// Chain is the namespace chain of the entry.
	Chain NamespaceChain
	// Method is the upper-cased HTTP method the entry is registered for.
	Method string
	// Pattern is the resolved pattern (namespace prefixes included).
	Pattern string
	// Binding describes the bound handler, e.g. "controller ExampleController.Ping".
	Binding string
}

// NamespaceConflictError describes an atomic namespace group that cannot be
// published because it contains conflicting registrations. The error text
// lists every participating namespace chain.
//
// The legacy registration entry points (Namespace.Namespace and
// AddNamespace) panic with the error's string form, matching beego's
// convention of reporting invalid registration at setup time; the *E
// variants return the typed error instead.
type NamespaceConflictError struct {
	Kind    NamespaceConflictKind
	Method  string
	Pattern string
	Entries []NamespaceConflictEntry
}

// Error implements error and renders the conflict together with the
// namespace chains of all conflicting entries.
func (e *NamespaceConflictError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "namespace registration conflict (%s): %s %s is registered by multiple entries in the same namespace group",
		e.Kind, e.Method, e.Pattern)
	for i, en := range e.Entries {
		chain := en.Chain.String()
		if chain == "" {
			chain = "<root>"
		}
		fmt.Fprintf(&b, "\n  conflict #%d: namespace chain [%s], method %s, pattern %q, binding %s",
			i+1, chain, en.Method, en.Pattern, en.Binding)
	}
	return b.String()
}

// nsRouteRef is one normalized registration candidate collected from a
// namespace tree.
type nsRouteRef struct {
	method   string
	key      string
	pattern  string
	chain    NamespaceChain
	binding  string
	info     *ControllerInfo
	isPolicy bool
}

// paramNameRe replaces parameter names inside a pattern segment while keeping
// the segment shape (constraints, literals and wildcards) intact, so that
// "/user/:id" and "/user/:name" are recognized as the same route shape.
var paramNameRe = regexp.MustCompile(`:[A-Za-z0-9_]+`)

// canonicalPatternKey returns a grouping key for a registered pattern.
// Parameter names are normalized away and path-equivalent forms ("//",
// "./", "../") are folded together; the original pattern is still used in
// conflict reports.
func canonicalPatternKey(pattern string, caseSensitive bool) string {
	p := strings.TrimSpace(pattern)
	if !caseSensitive {
		p = strings.ToLower(p)
	}
	segments := splitPath(p)
	for i, seg := range segments {
		segments[i] = canonicalSegmentKey(seg)
	}
	key := "/" + strings.Join(segments, "/")
	return path.Clean(key)
}

func canonicalSegmentKey(seg string) string {
	if seg == "" {
		return seg
	}
	isWild, _, _ := splitSegment(seg)
	if !isWild {
		return seg
	}
	return paramNameRe.ReplaceAllString(seg, ":p")
}

// applyNamespacePrefix mirrors the prefix concatenation performed by
// addPrefix when a child namespace tree is merged, but works on a pattern
// string during validation (without mutating any tree).
func applyNamespacePrefix(pattern, prefix string) string {
	prefix = normalizeChainSegment(prefix)
	if prefix == "" {
		return pattern
	}
	if pattern == "" {
		return prefix
	}
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	// addPrefix only prepends when the pattern does not already start with
	// the prefix; keep the same guard for the computed key.
	if strings.HasPrefix(pattern, prefix) {
		return pattern
	}
	return prefix + pattern
}

// controllerBinding renders a human-readable description of the action bound
// to a ControllerInfo for the given HTTP method.
func controllerBinding(c *ControllerInfo, method string) string {
	switch c.routerType {
	case routerTypeBeego:
		name := ""
		if c.controllerType != nil {
			name = c.controllerType.Name()
		}
		action := method
		if mapped, ok := c.methods[method]; ok && mapped != "" {
			action = mapped
		} else if mapped, ok := c.methods["*"]; ok && mapped != "" {
			action = mapped
		}
		if name == "" {
			return "controller action " + action
		}
		return "controller " + name + "." + action
	case routerTypeRESTFul:
		if c.runFunction != nil {
			if fn := runtime.FuncForPC(reflect.ValueOf(c.runFunction).Pointer()); fn != nil {
				return "handler " + fn.Name()
			}
		}
		return "HandleFunc"
	case routerTypeHandler:
		if c.handler != nil {
			return fmt.Sprintf("http.Handler %T", c.handler)
		}
		return "http.Handler"
	default:
		return "route"
	}
}

// collectControllerRefs walks a method tree and appends one ref per
// ControllerInfo leaf. The grouping key is derived from the leaf's actual
// position in the tree (fixed prefixes plus wildcard positions), because a
// single ControllerInfo can be attached to several pattern variants - for
// example AutoRouter registers the same controller action at the wildcard
// and fixed, lower-case and original-case forms.
//
// prefix is the namespace prefix that the upcoming merge prepends to the
// subtree (the child namespace's own prefix); pass "" for a tree whose
// patterns are already fully resolved. head is prepended to the chain stored
// on the ControllerInfo (used when validating a child group against a parent
// namespace); fallback is used when the ControllerInfo carries no chain.
func collectControllerRefs(t *Tree, method, prefix string, head, fallback NamespaceChain,
	caseSensitive bool, out *[]nsRouteRef) {
	if t == nil {
		return
	}
	baseKey := ""
	if prefix != "" {
		baseKey = canonicalPatternKey(prefix, caseSensitive)
	}
	var walk func(node *Tree, key string)
	walk = func(node *Tree, key string) {
		if node == nil {
			return
		}
		for _, l := range node.leaves {
			c, ok := l.runObject.(*ControllerInfo)
			if !ok || c == nil {
				continue
			}
			pattern := c.pattern
			if prefix != "" {
				pattern = applyNamespacePrefix(c.pattern, prefix)
			}
			chain := fallback
			if len(c.chain) > 0 {
				chain = joinChain(head, NamespaceChain(c.chain))
			} else if len(head) > 0 {
				chain = joinChain(head, fallback)
			}
			*out = append(*out, nsRouteRef{
				method:  strings.ToUpper(method),
				key:     "route " + strings.ToUpper(method) + " " + canonicalPatternKey(key, caseSensitive),
				pattern: pattern,
				chain:   append(NamespaceChain(nil), chain...),
				binding: controllerBinding(c, strings.ToUpper(method)),
				info:    c,
			})
		}
		for _, sub := range node.fixrouters {
			token := sub.prefix
			if !caseSensitive {
				token = strings.ToLower(token)
			}
			walk(sub, joinPatternKey(key, token))
		}
		if node.wildcard != nil {
			walk(node.wildcard, joinPatternKey(key, ":p"))
		}
	}
	walk(t, baseKey)
}

// joinPatternKey appends one structural segment token to a policy-tree key.
func joinPatternKey(base, token string) string {
	token = strings.Trim(token, "/")
	if base == "" {
		if token == "" {
			return "/"
		}
		return "/" + token
	}
	return base + "/" + token
}

// collectPolicyRefs walks a policy tree and appends one ref per policy leaf.
// Policy leaves do not retain their original pattern string, so the key is
// reconstructed from the tree structure (fixed prefixes and wildcard
// positions); static patterns - the common case - are reconstructed exactly.
func collectPolicyRefs(t *Tree, method, prefix string, chain NamespaceChain,
	caseSensitive bool, out *[]nsRouteRef) {
	if t == nil {
		return
	}
	var walk func(node *Tree, key string)
	walk = func(node *Tree, key string) {
		if node == nil {
			return
		}
		for _, l := range node.leaves {
			if _, ok := l.runObject.([]PolicyFunc); !ok {
				continue
			}
			pattern := key
			if prefix != "" {
				pattern = applyNamespacePrefix(key, prefix)
			}
			*out = append(*out, nsRouteRef{
				method:   strings.ToUpper(method),
				key:      "policy " + strings.ToUpper(method) + " " + canonicalPatternKey(pattern, caseSensitive),
				pattern:  pattern,
				chain:    append(NamespaceChain(nil), chain...),
				binding:  "policy func",
				isPolicy: true,
			})
		}
		for _, sub := range node.fixrouters {
			token := sub.prefix
			if !caseSensitive {
				token = strings.ToLower(token)
			}
			walk(sub, joinPatternKey(key, token))
		}
		if node.wildcard != nil {
			walk(node.wildcard, joinPatternKey(key, ":p"))
		}
	}
	walk(t, "")
}

// firstNamespaceConflict groups refs by (method, canonical pattern) and
// returns a report for the first colliding group in deterministic key order.
func firstNamespaceConflict(refs []nsRouteRef) *NamespaceConflictError {
	groups := make(map[string][]nsRouteRef)
	keys := make([]string, 0)
	for _, r := range refs {
		if _, ok := groups[r.key]; !ok {
			keys = append(keys, r.key)
		}
		groups[r.key] = append(groups[r.key], r)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		return buildNamespaceConflict(group)
	}
	return nil
}

func buildNamespaceConflict(group []nsRouteRef) *NamespaceConflictError {
	kind := NamespaceConflictDuplicatePattern
	allPolicy := true
	hasController := false
	bindings := make(map[string]struct{})
	for _, r := range group {
		if !r.isPolicy {
			allPolicy = false
		}
		if r.info != nil && r.info.routerType == routerTypeBeego {
			hasController = true
		}
		bindings[r.binding] = struct{}{}
	}
	switch {
	case allPolicy:
		kind = NamespaceConflictPolicy
	case hasController && len(bindings) > 1:
		kind = NamespaceConflictControllerMethod
	}

	entries := make([]NamespaceConflictEntry, 0, len(group))
	for _, r := range group {
		entries = append(entries, NamespaceConflictEntry{
			Chain:   append(NamespaceChain(nil), r.chain...),
			Method:  r.method,
			Pattern: r.pattern,
			Binding: r.binding,
		})
	}
	return &NamespaceConflictError{
		Kind:    kind,
		Method:  group[0].method,
		Pattern: group[0].pattern,
		Entries: entries,
	}
}

func registerCaseSensitive(h *ControllerRegister) bool {
	if h != nil && h.cfg != nil {
		return h.cfg.RouterCaseSensitive
	}
	return true
}

// registerChildren atomically validates the group of child namespaces against
// the current state of n and the group itself, then merges all children.
// On conflict it returns *NamespaceConflictError without mutating n or any
// child namespace.
func (n *Namespace) registerChildren(children []*Namespace) error {
	caseSensitive := registerCaseSensitive(n.handlers)

	refs := make([]nsRouteRef, 0, 64)

	// Routes and policies already committed on the receiver.
	for method, t := range n.handlers.routers {
		collectControllerRefs(t, method, "", nil, NamespaceChain(n.chain), caseSensitive, &refs)
	}
	for method, t := range n.handlers.policies {
		collectPolicyRefs(t, method, "", NamespaceChain(n.chain), caseSensitive, &refs)
	}

	// The whole incoming group, each child resolved with its own prefix and
	// the receiver's chain as context.
	for _, ni := range children {
		if ni == nil || ni.handlers == nil {
			continue
		}
		childFallback := joinChain(NamespaceChain(n.chain), NamespaceChain{ni.prefix})
		for method, t := range ni.handlers.routers {
			collectControllerRefs(t, method, ni.prefix, NamespaceChain(n.chain), childFallback,
				caseSensitive, &refs)
		}
		for method, t := range ni.handlers.policies {
			collectPolicyRefs(t, method, ni.prefix, childFallback, caseSensitive, &refs)
		}
	}

	if conflict := firstNamespaceConflict(refs); conflict != nil {
		return conflict
	}

	// Validation passed: commit the entire group. Every merge is the same
	// tree attachment the legacy code performed, so matching behavior is
	// unchanged for valid registrations.
	for _, ni := range children {
		if ni == nil || ni.handlers == nil {
			continue
		}
		n.mergeChildNamespace(ni)
		n.children = append(n.children, ni)
	}
	return nil
}

// mergeChildNamespace merges one child namespace into n.handlers using the
// historical attachment rules, and records chain metadata for diagnostics.
func (n *Namespace) mergeChildNamespace(ni *Namespace) {
	niChain := joinChain(NamespaceChain(n.chain), NamespaceChain{ni.prefix})
	restampNamespaceChain(ni, niChain)

	// Routes: attach each method tree under the child prefix.
	chainsAnnotated := make(map[*ControllerInfo]struct{})
	for k, v := range ni.handlers.routers {
		if _, ok := n.handlers.routers[k]; ok {
			addPrefix(v, ni.prefix)
			n.handlers.routers[k].AddTree(ni.prefix, v)
		} else {
			t := NewTree()
			t.AddTree(ni.prefix, v)
			addPrefix(t, ni.prefix)
			n.handlers.routers[k] = t
		}
		// Same ControllerInfo is shared by every method tree of a wildcard
		// mapping, so annotate each distinct info once.
		prependControllerChain(v, NamespaceChain(n.chain), chainsAnnotated)
	}

	// Policies follow the same prefix attachment as routes.
	for method, pt := range ni.handlers.policies {
		if n.handlers.policies == nil {
			n.handlers.policies = make(map[string]*Tree)
		}
		if target, ok := n.handlers.policies[method]; ok {
			target.AddTree(ni.prefix, pt)
		} else {
			t := NewTree()
			t.AddTree(ni.prefix, pt)
			n.handlers.policies[method] = t
		}
		n.handlers.enablePolicy = true
	}

	// Filters are additive (multiple filters may match the same pattern),
	// so they are merged exactly as before and never treated as conflicts.
	if ni.handlers.enableFilter {
		for pos, filterList := range ni.handlers.filters {
			for _, mr := range filterList {
				t := NewTree()
				t.AddTree(ni.prefix, mr.tree)
				mr.tree = t
				_ = n.handlers.insertFilterRouter(pos, mr)
			}
		}
	}
}

// restampNamespaceChain updates the chain metadata of a namespace and all of
// its retained children after the namespace was attached under a new parent.
func restampNamespaceChain(ns *Namespace, chain NamespaceChain) {
	if ns == nil {
		return
	}
	ns.chain = append(NamespaceChain(nil), chain...)
	for _, child := range ns.children {
		if child == nil {
			continue
		}
		childChain := joinChain(chain, NamespaceChain{child.prefix})
		restampNamespaceChain(child, childChain)
	}
}

// prependControllerChain prepends head to the chain of every ControllerInfo
// reachable from t, visiting each ControllerInfo at most once per merge.
func prependControllerChain(t *Tree, head NamespaceChain, visited map[*ControllerInfo]struct{}) {
	if t == nil {
		return
	}
	for _, l := range t.leaves {
		if c, ok := l.runObject.(*ControllerInfo); ok && c != nil {
			if _, seen := visited[c]; !seen {
				visited[c] = struct{}{}
				c.chain = joinChain(head, NamespaceChain(c.chain))
			}
		}
	}
	for _, sub := range t.fixrouters {
		prependControllerChain(sub, head, visited)
	}
	if t.wildcard != nil {
		prependControllerChain(t.wildcard, head, visited)
	}
}

// addNamespaces validates and publishes a group of top-level namespaces into
// target. When strictTarget is true, collisions against routes and policies
// already published in target are also rejected (used by
// RegisterNamespaceGroup). The legacy AddNamespace path only checks the group
// itself, preserving the historical accumulation/override semantics across
// separate registration calls.
func addNamespaces(target *ControllerRegister, roots []*Namespace, strictTarget bool) error {
	if target == nil {
		target = BeeApp.Handlers
	}
	caseSensitive := registerCaseSensitive(target)

	refs := make([]nsRouteRef, 0, 64)
	for _, n := range roots {
		if n == nil || n.handlers == nil {
			continue
		}
		for method, t := range n.handlers.routers {
			collectControllerRefs(t, method, n.prefix, nil, NamespaceChain(n.chain),
				caseSensitive, &refs)
		}
		for method, t := range n.handlers.policies {
			collectPolicyRefs(t, method, n.prefix, NamespaceChain(n.chain), caseSensitive, &refs)
		}
	}

	if strictTarget {
		for method, t := range target.routers {
			collectControllerRefs(t, method, "", nil, nil, caseSensitive, &refs)
		}
		for method, t := range target.policies {
			collectPolicyRefs(t, method, "", nil, caseSensitive, &refs)
		}
	}

	if conflict := firstNamespaceConflict(refs); conflict != nil {
		return conflict
	}

	for _, n := range roots {
		if n != nil && n.handlers != nil {
			publishNamespaceTo(target, n)
		}
	}
	return nil
}

// publishNamespaceTo merges one top-level namespace into target using the
// historical AddNamespace attachment rules.
func publishNamespaceTo(target *ControllerRegister, n *Namespace) {
	for k, v := range n.handlers.routers {
		if _, ok := target.routers[k]; ok {
			addPrefix(v, n.prefix)
			target.routers[k].AddTree(n.prefix, v)
		} else {
			t := NewTree()
			t.AddTree(n.prefix, v)
			addPrefix(t, n.prefix)
			target.routers[k] = t
		}
	}

	for method, pt := range n.handlers.policies {
		if target.policies == nil {
			target.policies = make(map[string]*Tree)
		}
		if existing, ok := target.policies[method]; ok {
			existing.AddTree(n.prefix, pt)
		} else {
			t := NewTree()
			t.AddTree(n.prefix, pt)
			target.policies[method] = t
		}
		target.enablePolicy = true
	}

	if n.handlers.enableFilter {
		for pos, filterList := range n.handlers.filters {
			for _, mr := range filterList {
				t := NewTree()
				t.AddTree(n.prefix, mr.tree)
				mr.tree = t
				_ = target.insertFilterRouter(pos, mr)
			}
		}
	}
}

// NamespaceE is the error-returning counterpart of Namespace. It performs the
// same atomic group validation and merge: on conflict it returns a
// *NamespaceConflictError whose message names the namespace chain of every
// conflicting entry, and the receiver is left unchanged.
func (n *Namespace) NamespaceE(ns ...*Namespace) error {
	return n.registerChildren(ns)
}

// AddNamespaceE is the error-returning counterpart of AddNamespace. The whole
// group is validated before any route, policy or filter is published to
// BeeApp. On conflict it returns *NamespaceConflictError and BeeApp is left
// untouched.
func AddNamespaceE(nl ...*Namespace) error {
	return addNamespaces(BeeApp.Handlers, nl, false)
}

// RegisterNamespaceGroup atomically validates nl both against the group
// itself and against the routes/policies already registered in target, then
// publishes the whole group into target. On any conflict a
// *NamespaceConflictError is returned and neither target nor the namespaces
// are mutated.
func RegisterNamespaceGroup(target *ControllerRegister, nl ...*Namespace) error {
	return addNamespaces(target, nl, true)
}

// Policy registers a policy scoped to this namespace. The namespace prefix
// chain is applied when the group is merged or published, and policy
// collisions inside the atomic group are reported with the namespace chain.
func (n *Namespace) Policy(pattern, method string, policy ...PolicyFunc) *Namespace {
	n.handlers.addToPolicy(method, pattern, policy...)
	return n
}

// NSPolicy is a LinkNamespace that registers a namespace-scoped policy.
func NSPolicy(pattern, method string, policy ...PolicyFunc) LinkNamespace {
	return func(ns *Namespace) {
		ns.Policy(pattern, method, policy...)
	}
}
