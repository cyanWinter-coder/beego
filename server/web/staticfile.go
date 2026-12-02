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
	"bytes"
	"errors"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/utils"
	"github.com/beego/beego/v2/server/web/context"
)

var (
	errNotStaticRequest = errors.New("request not a static file request")
	// errOutsideStaticRoot is returned when a request would resolve to a file
	// outside the configured static root, for example through a symbolic link.
	errOutsideStaticRoot = errors.New("static file is outside the configured root")
)

// defaultStaticContentType is used when the file extension is unknown. Static
// responses must not be sniffed: a sniffed text/html response would let any file
// that is dropped into a public directory run as a page on the application origin.
const defaultStaticContentType = "application/octet-stream"

func serverStaticRouter(ctx *context.Context) {
	if ctx.Input.Method() != "GET" && ctx.Input.Method() != "HEAD" {
		return
	}

	fbd, filePath, fileInfo, err := lookupFile(ctx)
	if err == errNotStaticRequest {
		return
	}

	if fbd {
		exception("403", ctx)
		return
	}

	if filePath == "" || fileInfo == nil {
		if BConfig.RunMode == DEV {
			logs.Warn("Can't find/open the file:", filePath, err)
		}
		http.NotFound(ctx.ResponseWriter, ctx.Request)
		return
	}
	if fileInfo.IsDir() {
		// requestPath is the canonical form of the URL path, so the redirect and
		// the directory listing never contain dot segments or decoded ".." parts.
		requestPath := normalizeRequestPath(ctx.Input.URL())
		if !strings.HasSuffix(ctx.Input.URL(), "/") {
			redirectURL := canonicalDirURL(requestPath)
			if ctx.Request.URL.RawQuery != "" {
				redirectURL = redirectURL + "?" + ctx.Request.URL.RawQuery
			}
			ctx.Redirect(302, redirectURL)
		} else {
			// serveFile will list dir; use a request whose URL path has already been
			// normalized so http.ServeFile's own dot-dot check sees the safe form.
			http.ServeFile(ctx.ResponseWriter, requestWithPath(ctx.Request, requestPath), filePath)
		}
		return
	}

	setStaticContentHeaders(ctx, filePath)

	if fileInfo.Size() > int64(BConfig.WebConfig.StaticCacheFileSize) {
		// Over size file: delegate the response to http.ServeContent so Range,
		// If-Modified-Since and Content-Length keep working, but open the already
		// validated path without following a last-moment symlink swap.
		file, err := utils.OpenFileSecure(filePath, os.O_RDONLY, 0)
		if err != nil {
			if BConfig.RunMode == DEV {
				logs.Warn("Can't open the file:", filePath, err)
			}
			http.NotFound(ctx.ResponseWriter, ctx.Request)
			return
		}
		defer file.Close()
		fi, err := file.Stat()
		if err != nil {
			http.NotFound(ctx.ResponseWriter, ctx.Request)
			return
		}
		http.ServeContent(ctx.ResponseWriter, requestWithPath(ctx.Request, normalizeRequestPath(ctx.Input.URL())), filePath, fi.ModTime(), file)
		return
	}

	enableCompress := BConfig.EnableGzip && isStaticCompress(filePath)
	var acceptEncoding string
	if enableCompress {
		acceptEncoding = context.ParseEncoding(ctx.Request)
	}
	b, n, sch, reader, err := openFile(filePath, fileInfo, acceptEncoding)
	if err != nil {
		if BConfig.RunMode == DEV {
			logs.Warn("Can't compress the file:", filePath, err)
		}
		http.NotFound(ctx.ResponseWriter, ctx.Request)
		return
	}

	if b {
		ctx.Output.Header("Content-Encoding", n)
	} else {
		ctx.Output.Header("Content-Length", strconv.FormatInt(sch.size, 10))
	}

	http.ServeContent(ctx.ResponseWriter, ctx.Request, filePath, sch.modTime, reader)
}

// setStaticContentHeaders sets a content type derived from the file name and
// forbids the browser from sniffing a different one. This keeps a static file
// from being executed as HTML (or another active type) merely because of its
// content while preserving the extension based types for regular assets.
func setStaticContentHeaders(ctx *context.Context, filePath string) {
	ctx.Output.Header("X-Content-Type-Options", "nosniff")
	if ctx.ResponseWriter.Header().Get("Content-Type") == "" {
		ctx.Output.Header("Content-Type", staticContentType(filePath))
	}
}

func staticContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ext == "" {
		return defaultStaticContentType
	}
	if ctype := mime.TypeByExtension(ext); ctype != "" {
		return ctype
	}
	return defaultStaticContentType
}

// normalizeRequestPath returns the canonical form of a request path. It is the
// single place where URL paths are normalized before a filesystem lookup, so
// percent-decoded dot segments ("..") can never be interpreted differently by
// the static router and the code that finally opens the file.
func normalizeRequestPath(raw string) string {
	// On Windows a backslash is a path separator too; treat it as one here so
	// "..\" reaches path.Clean instead of becoming a literal file name.
	if os.PathSeparator == '\\' {
		raw = strings.ReplaceAll(raw, "\\", "/")
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return path.Clean(raw)
}

func canonicalDirURL(requestPath string) string {
	if strings.HasSuffix(requestPath, "/") {
		return requestPath
	}
	return requestPath + "/"
}

func requestWithPath(r *http.Request, requestPath string) *http.Request {
	clone := new(http.Request)
	*clone = *r
	u := *r.URL
	u.Path = requestPath
	u.RawPath = ""
	clone.URL = &u
	return clone
}

// matchStaticPrefix reports whether requestPath is served by prefix and returns
// the part to look up below the static root. Prefix matching is done on path
// segments: "/staticx" must not be served from a mapping registered for "/static".
func matchStaticPrefix(requestPath, prefix string) (string, bool) {
	if prefix == "" || prefix == "/" {
		return requestPath, true
	}
	prefix = strings.TrimRight(prefix, "/")
	if requestPath == prefix {
		return "/", true
	}
	if strings.HasPrefix(requestPath, prefix+"/") {
		return requestPath[len(prefix):], true
	}
	return "", false
}

// resolveStaticPath joins rel onto root and returns the real path of the file
// together with the real root that contains it. Symbolic links are resolved
// before the containment check so that a link in a public directory cannot
// expose a file outside of that root. The returned path is canonical and is the
// only path the caller should open.
func resolveStaticPath(root, rel string) (filePath string, info os.FileInfo, realRoot string, err error) {
	relPath, ok := cleanStaticRel(rel)
	if !ok {
		return "", nil, "", errOutsideStaticRoot
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", nil, "", err
	}
	realRoot, err = filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", nil, "", err
	}

	target := filepath.Join(realRoot, filepath.FromSlash(relPath))
	realPath, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", nil, "", err
	}
	if !pathWithinRoot(realRoot, realPath) {
		return "", nil, "", errOutsideStaticRoot
	}
	info, err = os.Stat(realPath)
	if err != nil {
		return "", nil, "", err
	}
	return realPath, info, realRoot, nil
}

// cleanStaticRel normalizes a static lookup path relative to its root. It never
// lets ".." climb above the root; such a path is rejected instead of being
// silently clamped, because clamping would serve an unintended file.
func cleanStaticRel(rel string) (string, bool) {
	cleaned := path.Clean(strings.TrimLeft(filepath.ToSlash(rel), "/"))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	if cleaned == "." {
		return "", true
	}
	return cleaned, true
}

// pathWithinRoot reports whether target is root itself or a descendant of it.
func pathWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type serveContentHolder struct {
	data       []byte
	modTime    time.Time
	size       int64
	originSize int64 // original file size:to judge file changed
	encoding   string
}

type serveContentReader struct {
	*bytes.Reader
}

var (
	staticFileLruCache *lru.Cache
	lruLock            sync.RWMutex
)

func openFile(filePath string, fi os.FileInfo, acceptEncoding string) (bool, string, *serveContentHolder, *serveContentReader, error) {
	if staticFileLruCache == nil {
		// avoid lru cache error
		if BConfig.WebConfig.StaticCacheFileNum >= 1 {
			staticFileLruCache, _ = lru.New(BConfig.WebConfig.StaticCacheFileNum)
		} else {
			staticFileLruCache, _ = lru.New(1)
		}
	}
	mapKey := acceptEncoding + ":" + filePath
	lruLock.RLock()
	var mapFile *serveContentHolder
	if cacheItem, ok := staticFileLruCache.Get(mapKey); ok {
		mapFile = cacheItem.(*serveContentHolder)
	}
	lruLock.RUnlock()
	if isOk(mapFile, fi) {
		reader := &serveContentReader{Reader: bytes.NewReader(mapFile.data)}
		return mapFile.encoding != "", mapFile.encoding, mapFile, reader, nil
	}
	lruLock.Lock()
	defer lruLock.Unlock()
	if cacheItem, ok := staticFileLruCache.Get(mapKey); ok {
		mapFile = cacheItem.(*serveContentHolder)
	}
	if !isOk(mapFile, fi) {
		file, err := utils.OpenFileSecure(filePath, os.O_RDONLY, 0)
		if err != nil {
			return false, "", nil, nil, err
		}
		defer file.Close()
		var bufferWriter bytes.Buffer
		_, n, err := context.WriteFile(acceptEncoding, &bufferWriter, file)
		if err != nil {
			return false, "", nil, nil, err
		}
		mapFile = &serveContentHolder{data: bufferWriter.Bytes(), modTime: fi.ModTime(), size: int64(bufferWriter.Len()), originSize: fi.Size(), encoding: n}
		if isOk(mapFile, fi) {
			staticFileLruCache.Add(mapKey, mapFile)
		}
	}

	reader := &serveContentReader{Reader: bytes.NewReader(mapFile.data)}
	return mapFile.encoding != "", mapFile.encoding, mapFile, reader, nil
}

func isOk(s *serveContentHolder, fi os.FileInfo) bool {
	if s == nil {
		return false
	} else if s.size > int64(BConfig.WebConfig.StaticCacheFileSize) {
		return false
	}
	return s.modTime == fi.ModTime() && s.originSize == fi.Size()
}

// isStaticCompress detect static files
func isStaticCompress(filePath string) bool {
	for _, statExtension := range BConfig.WebConfig.StaticExtensionsToGzip {
		if strings.HasSuffix(strings.ToLower(filePath), strings.ToLower(statExtension)) {
			return true
		}
	}
	return false
}

// searchFile search the file by url path
// if none the static file prefix matches ,return notStaticRequestErr
// The returned path is canonical: it has no symlinked prefix and is guaranteed to
// stay within the real static root that served it, which is returned as well.
func searchFile(ctx *context.Context) (string, os.FileInfo, string, error) {
	requestPath := normalizeRequestPath(ctx.Request.URL.Path)
	// special processing : favicon.ico/robots.txt  can be in any static dir
	if requestPath == "/favicon.ico" || requestPath == "/robots.txt" {
		// Serve them from the working directory first, then from each static root,
		// but always through the same containment check as any other static file.
		if filePath, fi, realRoot, err := resolveStaticPath(".", requestPath); err == nil {
			return filePath, fi, realRoot, nil
		}
		for _, staticDir := range BConfig.WebConfig.StaticDir {
			filePath, fi, realRoot, err := resolveStaticPath(staticDir, requestPath)
			if err == nil {
				return filePath, fi, realRoot, nil
			}
		}
		return "", nil, "", errNotStaticRequest
	}

	for prefix, staticDir := range BConfig.WebConfig.StaticDir {
		rel, ok := matchStaticPrefix(requestPath, prefix)
		if !ok {
			continue
		}
		// resolveStaticPath fails for a missing file, a broken link or a link that
		// points outside of staticDir; in all cases this mapping cannot serve the
		// request and the next one (or the regular router) gets a chance.
		filePath, fi, realRoot, err := resolveStaticPath(staticDir, rel)
		if err == nil {
			return filePath, fi, realRoot, nil
		}
	}
	return "", nil, "", errNotStaticRequest
}

// lookupFile find the file to serve
// if the file is dir ,search the index.html as default file( MUST NOT A DIR also)
// if the index.html not exist or is a dir, give a forbidden response depending on  DirectoryIndex
func lookupFile(ctx *context.Context) (bool, string, os.FileInfo, error) {
	fp, fi, realRoot, err := searchFile(ctx)
	if fp == "" || fi == nil {
		return false, "", nil, err
	}
	if !fi.IsDir() {
		return false, fp, fi, err
	}
	if strings.HasSuffix(ctx.Input.URL(), "/") {
		if ifi, serr := os.Stat(filepath.Join(fp, "index.html")); serr == nil && ifi.Mode().IsRegular() {
			// Re-resolve the index file through the same containment check against
			// the serving root: a symlinked index.html must not escape it either.
			if rel, rerr := filepath.Rel(realRoot, filepath.Join(fp, "index.html")); rerr == nil {
				if resolved, rfi, _, rerr := resolveStaticPath(realRoot, rel); rerr == nil {
					return false, resolved, rfi, nil
				}
			}
			// The index exists but can not be served safely. Report a forbidden
			// response instead of a directory listing: http.ServeFile would follow
			// the same index.html on its own.
			return true, fp, fi, errOutsideStaticRoot
		}
	}
	return !BConfig.WebConfig.DirectoryIndex, fp, fi, err
}
