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
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beego/beego/v2/server/web/context"
)

// newViewRoot creates a view directory, registers it and returns its path.
func newViewRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, full, content)
	}
	if err := AddViewPath(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTemplateIncludeCannotEscapeViewRoot(t *testing.T) {
	viewsParent := t.TempDir()
	views := filepath.Join(viewsParent, "views")
	secret := filepath.Join(viewsParent, "secret.tpl")
	writeFile(t, secret, "SECRET")
	if err := os.MkdirAll(filepath.Join(views, "page"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(views, "page", "index.tpl"),
		`start {{template "../../secret.tpl"}} end`)

	// Building must reject the include instead of reading the file outside the
	// view root. AddViewPath surfaces the build error.
	if err := AddViewPath(views); err == nil {
		if tmpl, ok := beeViewPathTemplates[views]["page/index.tpl"]; ok {
			var buf strings.Builder
			_ = tmpl.ExecuteTemplate(&buf, "page/index.tpl", nil)
			if strings.Contains(buf.String(), "SECRET") {
				t.Fatal("template include escaped the view root")
			}
		}
	}
}

func TestTemplateIncludePathConfined(t *testing.T) {
	cases := []struct {
		parent, file string
		ok           bool
		want         string
	}{
		{"page/index.tpl", "../partials/menu.tpl", true, "partials/menu.tpl"},
		{"page/index.tpl", "blocks/block.tpl", true, "blocks/block.tpl"},
		{"page/index.tpl", "../../secret.tpl", false, ""},
		{"", "../secret.tpl", false, ""},
		{"a/b/c.tpl", "../../../etc/passwd", false, ""},
		{"a/b/c.tpl", "../../d/e.tpl", true, "d/e.tpl"},
	}
	for _, tc := range cases {
		rel, _, err := templateIncludePath("views", tc.parent, tc.file)
		if tc.ok {
			if err != nil || rel != tc.want {
				t.Fatalf("templateIncludePath(%q, %q) = %q, %v; want %q", tc.parent, tc.file, rel, err, tc.want)
			}
			continue
		}
		if !errors.Is(err, errTemplateOutsideRoot) {
			t.Fatalf("templateIncludePath(%q, %q) err = %v; want escaped-root error", tc.parent, tc.file, err)
		}
	}
}

func TestTemplateIncludeInsideRootStillAllowed(t *testing.T) {
	dir := newViewRoot(t, map[string]string{
		"page/index.tpl":    `{{template "../partials/menu.tpl" .}}`,
		"partials/menu.tpl": `<p>{{.Title}}</p>`,
	})
	tmpl := beeViewPathTemplates[dir]["page/index.tpl"]
	if tmpl == nil {
		t.Fatal("template was not built")
	}
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, "page/index.tpl", map[string]string{"Title": "hello"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "<p>hello</p>") {
		t.Fatalf("unexpected output: %q", buf.String())
	}
}

// failingWriter records how many bytes reached it and fails the first write.
type failingWriter struct {
	written int
}

func (f *failingWriter) Write(p []byte) (int, error) {
	f.written += len(p)
	return 0, errors.New("write failed")
}

func TestExecuteViewPathTemplateDoesNotEmitPartialOutput(t *testing.T) {
	dir := newViewRoot(t, map[string]string{
		"broken.tpl": `before text {{call .Boom}} after text`,
	})

	// Calling a nil func fails after the leading literal was rendered.
	var buf strings.Builder
	err := ExecuteViewPathTemplate(&buf, "broken.tpl", dir, map[string]interface{}{"Boom": nil})
	if err == nil {
		t.Fatal("expected template execution to fail")
	}
	if buf.Len() != 0 {
		t.Fatalf("partial output was written on error: %q", buf.String())
	}
}

func TestExecuteViewPathTemplateWritesFullOutput(t *testing.T) {
	dir := newViewRoot(t, map[string]string{
		"ok.tpl": `<h1>{{.Title}}</h1>`,
	})
	var buf strings.Builder
	if err := ExecuteViewPathTemplate(&buf, "ok.tpl", dir, map[string]string{"Title": "Hi"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "<h1>Hi</h1>" {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestExecuteViewPathTemplateReportsWriterError(t *testing.T) {
	dir := newViewRoot(t, map[string]string{
		"ok.tpl": `<h1>{{.Title}}</h1>`,
	})
	w := &failingWriter{}
	err := ExecuteViewPathTemplate(w, "ok.tpl", dir, map[string]string{"Title": "Hi"})
	if err == nil {
		t.Fatal("expected the writer error to be returned")
	}
}

func TestTemplateRenderFailsBeforeWritingResponse(t *testing.T) {
	dir := newViewRoot(t, map[string]string{
		"partial.tpl": `before text {{index .Missing 0}} after text`,
	})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := context.NewContext()
	ctx.Reset(w, r)

	ctrl := &Controller{Ctx: ctx, TplName: "partial.tpl", ViewPath: dir}
	ctrl.EnableRender = true
	ctrl.Data = map[interface{}]interface{}{"Missing": []int{}}

	if err := ctrl.Render(); err == nil {
		t.Fatal("expected the template execution to fail")
	}
	if w.Body.Len() != 0 {
		t.Fatalf("a failed render wrote a partial page: %q", w.Body.String())
	}
	if w.Code != http.StatusOK {
		t.Fatalf("a failed render must not write a status code, got %d", w.Code)
	}
}
