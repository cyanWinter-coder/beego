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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beego/beego/v2/server/web/context"
)

// staticFixture builds a public directory plus a file that must stay private,
// and registers the public directory as /static for the duration of a test.
type staticFixture struct {
	base string
	pub  string
}

func newStaticFixture(t *testing.T) *staticFixture {
	t.Helper()
	base := t.TempDir()
	pub := filepath.Join(base, "public")
	if err := os.MkdirAll(filepath.Join(pub, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pub, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(pub, "ok.css"), "body{}")
	writeFile(t, filepath.Join(pub, "notes.txt"), "<html><script>alert(1)</script></html>")
	writeFile(t, filepath.Join(pub, "dir", "index.html"), "index")
	writeFile(t, filepath.Join(base, "secret.txt"), "SECRET")
	writeFile(t, filepath.Join(base, "link-target.txt"), "inside")

	old := BConfig.WebConfig.StaticDir
	BConfig.WebConfig.StaticDir = map[string]string{"/static": pub}
	t.Cleanup(func() { BConfig.WebConfig.StaticDir = old })

	return &staticFixture{base: base, pub: pub}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func serveStatic(t *testing.T, handler *ControllerRegister, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, target, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestStaticRejectsEncodedTraversal(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegister()
	// A router fallback must not receive traversal paths either: the static router
	// either rejects them or hands them to the router unchanged, never a file.
	handler.Get("/static/:file", func(ctx *context.Context) {
		ctx.Output.Body([]byte("router"))
	})

	for _, target := range []string{
		"/static/%2e%2e/secret.txt",
		"/static/%2e%2e%2fsecret.txt",
		"/static/..%2fsecret.txt",
		"/static/sub/../../secret.txt",
		"/static/%2e%2e/%2e%2e/etc/passwd",
		"/static/notes.txt/../../secret.txt",
	} {
		w := serveStatic(t, handler, target)
		if strings.Contains(w.Body.String(), "SECRET") {
			t.Fatalf("%s served a file outside the static root", target)
		}
	}
}

func TestStaticDoesNotFollowSymlinkOutOfRoot(t *testing.T) {
	fx := newStaticFixture(t)
	if err := os.Symlink(filepath.Join(fx.base, "secret.txt"), filepath.Join(fx.pub, "escape.txt")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	if err := os.Symlink(filepath.Join(fx.pub, "ok.css"), filepath.Join(fx.pub, "inside.txt")); err != nil {
		t.Fatal(err)
	}

	handler := NewControllerRegister()

	// A link to a file outside the root must not be served.
	w := serveStatic(t, handler, "/static/escape.txt")
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatalf("symlink out of root: status = %d body = %q", w.Code, w.Body.String())
	}

	// A link that points inside the root stays available.
	w = serveStatic(t, handler, "/static/inside.txt")
	if w.Code != http.StatusOK || w.Body.String() != "body{}" {
		t.Fatalf("symlink inside root: status = %d body = %q", w.Code, w.Body.String())
	}
}

func TestStaticSymlinkedIndexDoesNotEscapeRoot(t *testing.T) {
	fx := newStaticFixture(t)
	index := filepath.Join(fx.pub, "dir", "index.html")
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.base, "secret.txt"), index); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	handler := NewControllerRegister()
	w := serveStatic(t, handler, "/static/dir/")
	if strings.Contains(w.Body.String(), "SECRET") {
		t.Fatal("symlinked index.html served a file outside the static root")
	}
}

func TestStaticContentTypeIsNotSniffed(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegister()

	// A text file whose content looks like HTML must not be sniffed into text/html.
	w := serveStatic(t, handler, "/static/notes.txt")
	if got := w.Header().Get("Content-Type"); strings.Contains(got, "text/html") {
		t.Fatalf("text file was sniffed as HTML: Content-Type = %q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}

	// Known extensions keep their normal type so ordinary assets still work.
	w = serveStatic(t, handler, "/static/ok.css")
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Fatalf("css Content-Type = %q, want text/css", got)
	}

	// An unknown extension is served as a non-renderable type instead of being
	// sniffed from its content.
	writeFile(t, filepath.Join(BConfig.WebConfig.StaticDir["/static"], "unknown.blob"), "<html>")
	w = serveStatic(t, handler, "/static/unknown.blob")
	if got := w.Header().Get("Content-Type"); got != defaultStaticContentType {
		t.Fatalf("unknown extension Content-Type = %q, want %q", got, defaultStaticContentType)
	}
}

func TestStaticFallbackToRouterWhenFileMissing(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegisterWithCfg(BeeApp.Cfg)
	handler.Get("/static/missing", func(ctx *context.Context) {
		ctx.Output.Body([]byte("router"))
	})

	w := serveStatic(t, handler, "/static/missing")
	if w.Code != http.StatusOK || w.Body.String() != "router" {
		t.Fatalf("status = %d body = %q, want router fallback", w.Code, w.Body.String())
	}
}

func TestStaticPrefixMatchesOnSegments(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegister()
	handler.Get("/staticx/ok.css", func(ctx *context.Context) {
		ctx.Output.Body([]byte("router"))
	})

	w := serveStatic(t, handler, "/staticx/ok.css")
	if w.Body.String() != "router" {
		t.Fatalf("/staticx must not be served by the /static mapping, body = %q", w.Body.String())
	}
}

func TestStaticDirectoryRedirectIsCanonical(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegister()

	w := serveStatic(t, handler, "/static/sub/")
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for an empty directory with DirectoryIndex disabled", w.Code)
	}

	// A dot-segment path that normalizes to a directory gets a canonical,
	// traversal-free redirect target.
	oldIndex := BConfig.WebConfig.DirectoryIndex
	BConfig.WebConfig.DirectoryIndex = true
	defer func() { BConfig.WebConfig.DirectoryIndex = oldIndex }()

	w = serveStatic(t, handler, "/static/dir/../dir")
	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/static/dir/" {
		t.Fatalf("Location = %q, want canonical /static/dir/", loc)
	}
}

func TestStaticIndexAndCacheHeaders(t *testing.T) {
	newStaticFixture(t)
	handler := NewControllerRegister()

	w := serveStatic(t, handler, "/static/dir/")
	if w.Code != http.StatusOK || w.Body.String() != "index" {
		t.Fatalf("index status = %d body = %q", w.Code, w.Body.String())
	}

	w = serveStatic(t, handler, "/static/ok.css")
	if w.Code != http.StatusOK || w.Body.String() != "body{}" {
		t.Fatalf("static status = %d body = %q", w.Code, w.Body.String())
	}
	if w.Header().Get("Last-Modified") == "" {
		t.Fatal("static response is missing Last-Modified")
	}
}
