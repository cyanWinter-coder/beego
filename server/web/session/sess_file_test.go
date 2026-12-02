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

package session

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	sid         = "Session_id"
	sidNew      = "Session_id_new"
	sessionPath = "./_session_runtime"
)

var mutex sync.Mutex

func TestFileProviderSessionInit(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)
	if fp.maxlifetime != 180 {
		t.Error()
	}

	if fp.savePath != sessionPath {
		t.Error()
	}
}

func TestFileProviderSessionExist(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	exists, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if exists {
		t.Error()
	}

	_, err = fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}

	exists, err = fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if !exists {
		t.Error()
	}
}

func TestFileProviderSessionExist2(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	exists, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if exists {
		t.Error()
	}

	exists, err = fp.SessionExist(context.Background(), "")
	if err == nil {
		t.Error()
	}
	if exists {
		t.Error()
	}

	exists, err = fp.SessionExist(context.Background(), "1")
	if err == nil {
		t.Error()
	}
	if exists {
		t.Error()
	}
}

func TestFileProviderSessionRead(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	s, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}

	_ = s.Set(nil, "sessionValue", 18975)
	v := s.Get(nil, "sessionValue")

	if v.(int) != 18975 {
		t.Error()
	}
}

func TestFileProviderSessionRead1(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	_, err := fp.SessionRead(context.Background(), "")
	if err == nil {
		t.Error(err)
	}

	_, err = fp.SessionRead(context.Background(), "1")
	if err == nil {
		t.Error(err)
	}
}

func TestFileProviderSessionAll(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	sessionCount := 546

	for i := 1; i <= sessionCount; i++ {
		_, err := fp.SessionRead(context.Background(), fmt.Sprintf("%s_%d", sid, i))
		if err != nil {
			t.Error(err)
		}
	}

	if fp.SessionAll(nil) != sessionCount {
		t.Error()
	}
}

func TestFileProviderSessionRegenerate(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	_, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}

	exists, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if !exists {
		t.Error()
	}

	_, err = fp.SessionRegenerate(context.Background(), sid, sidNew)
	if err != nil {
		t.Error(err)
	}

	exists, err = fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if exists {
		t.Error()
	}

	exists, err = fp.SessionExist(context.Background(), sidNew)
	if err != nil {
		t.Error(err)
	}
	if !exists {
		t.Error()
	}
}

func TestFileProviderSessionDestroy(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	_, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}

	exists, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if !exists {
		t.Error()
	}

	err = fp.SessionDestroy(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}

	exists, err = fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if exists {
		t.Error()
	}
}

func TestFileProviderSessionGC(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 1, sessionPath)

	sessionCount := 412

	for i := 1; i <= sessionCount; i++ {
		_, err := fp.SessionRead(context.Background(), fmt.Sprintf("%s_%d", sid, i))
		if err != nil {
			t.Error(err)
		}
	}

	time.Sleep(2 * time.Second)

	fp.SessionGC(nil)
	if fp.SessionAll(nil) != 0 {
		t.Error()
	}
}

func TestFileSessionStoreSet(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	sessionCount := 100
	s, _ := fp.SessionRead(context.Background(), sid)
	for i := 1; i <= sessionCount; i++ {
		err := s.Set(nil, i, i)
		if err != nil {
			t.Error(err)
		}
	}
}

func TestFileSessionStoreGet(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	sessionCount := 100
	s, _ := fp.SessionRead(context.Background(), sid)
	for i := 1; i <= sessionCount; i++ {
		_ = s.Set(nil, i, i)

		v := s.Get(nil, i)
		if v.(int) != i {
			t.Error()
		}
	}
}

func TestFileSessionStoreDelete(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	s, _ := fp.SessionRead(context.Background(), sid)
	s.Set(context.Background(), "1", 1)

	if s.Get(context.Background(), "1") == nil {
		t.Error()
	}

	s.Delete(context.Background(), "1")

	if s.Get(context.Background(), "1") != nil {
		t.Error()
	}
}

func TestFileSessionStoreFlush(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	sessionCount := 100
	s, _ := fp.SessionRead(context.Background(), sid)
	for i := 1; i <= sessionCount; i++ {
		_ = s.Set(nil, i, i)
	}

	_ = s.Flush(nil)

	for i := 1; i <= sessionCount; i++ {
		if s.Get(nil, i) != nil {
			t.Error()
		}
	}
}

func TestFileSessionStoreSessionID(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	sessionCount := 85

	for i := 1; i <= sessionCount; i++ {
		s, err := fp.SessionRead(context.Background(), fmt.Sprintf("%s_%d", sid, i))
		if err != nil {
			t.Error(err)
		}
		if s.SessionID(context.Background()) != fmt.Sprintf("%s_%d", sid, i) {
			t.Error(err)
		}
	}
}

func TestFileSessionStoreSessionRelease(t *testing.T) {
	releaseSession(t, false)
}

func TestFileSessionStoreSessionReleaseIfPresent(t *testing.T) {
	releaseSession(t, true)
}

func releaseSession(t *testing.T, requirePresent bool) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)
	filepder.savePath = sessionPath
	sessionCount := 85

	for i := 1; i <= sessionCount; i++ {
		s, err := fp.SessionRead(context.Background(), fmt.Sprintf("%s_%d", sid, i))
		if err != nil {
			t.Error(err)
		}

		s.Set(context.Background(), i, i)
		if requirePresent {
			s.SessionReleaseIfPresent(context.Background(), httptest.NewRecorder())
		} else {
			s.SessionRelease(context.Background(), httptest.NewRecorder())
		}

	}

	for i := 1; i <= sessionCount; i++ {
		s, err := fp.SessionRead(context.Background(), fmt.Sprintf("%s_%d", sid, i))
		if err != nil {
			t.Error(err)
		}

		if s.Get(nil, i).(int) != i {
			t.Error()
		}
	}
}

func TestFileSessionStoreSessionReleaseIfPresentAndSessionDestroy(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}
	s, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		return
	}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)
	filepder.savePath = sessionPath
	if err := fp.SessionDestroy(context.Background(), sid); err != nil {
		t.Error(err)
		return
	}
	wg := sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.SessionReleaseIfPresent(context.Background(), httptest.NewRecorder())
	}()
	wg.Wait()
	exist, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Error(err)
	}
	if exist {
		t.Fatalf("session %s should exist", sid)
	}
}

func TestFileProviderSessionReadCorrupt(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)
	filepder.savePath = sessionPath

	s, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Set(context.Background(), "k", "v"); err != nil {
		t.Fatal(err)
	}
	s.SessionRelease(context.Background(), httptest.NewRecorder())

	// corrupt the session file, e.g. content written by an incompatible version
	sidPath := filepath.Join(sessionPath, string(sid[0]), string(sid[1]), sid)
	if err = os.WriteFile(sidPath, []byte("this is not gob data"), 0o600); err != nil {
		t.Fatal(err)
	}

	// a corrupted session file must safely become an empty session
	s, err = fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Fatal("corrupted session file should not return an error:", err)
	}
	if v := s.Get(context.Background(), "k"); v != nil {
		t.Fatal("corrupted session file should become an empty session")
	}

	// the session recovers on the next release
	if err = s.Set(context.Background(), "k", "v2"); err != nil {
		t.Fatal(err)
	}
	s.SessionRelease(context.Background(), httptest.NewRecorder())
	s, err = fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.Get(context.Background(), "k"); v != "v2" {
		t.Fatal("session should have been persisted after corruption")
	}
}

func TestFileSessionStoreReleaseKeepsBaselineOnFailure(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)
	filepder.savePath = sessionPath

	s, err := fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Set(context.Background(), "k", "baseline"); err != nil {
		t.Fatal(err)
	}
	s.SessionRelease(context.Background(), httptest.NewRecorder())

	// a value that cannot be gob-encoded makes the persistence fail;
	// the previously persisted baseline must be left untouched
	if err = s.Set(context.Background(), "k", make(chan int)); err != nil {
		t.Fatal(err)
	}
	s.SessionRelease(context.Background(), httptest.NewRecorder())

	s, err = fp.SessionRead(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.Get(context.Background(), "k"); v != "baseline" {
		t.Fatalf("baseline should be kept after a failed release, got %v", v)
	}

	// no temporary files may be left behind
	leftover := 0
	_ = filepath.WalkDir(sessionPath, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".tmp") {
			leftover++
		}
		return nil
	})
	if leftover != 0 {
		t.Fatal("temporary session files should not be left behind")
	}
}

func TestWriteFileAtomicFailureKeepsBaseline(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	if err := os.MkdirAll(sessionPath, 0o755); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(sessionPath, "session_file")
	if err := os.WriteFile(target, []byte("baseline"), 0o600); err != nil {
		t.Fatal(err)
	}

	// the temporary file cannot be created inside a path that is a
	// regular file, so the write fails and the baseline must survive
	if err := os.WriteFile(filepath.Join(sessionPath, "blocker"), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	err := writeFileAtomic(filepath.Join(sessionPath, "blocker", "session_file"), []byte("new"))
	if err == nil {
		t.Fatal("expected an error when the temporary file cannot be created")
	}

	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "baseline" {
		t.Fatal("baseline should be kept after a failed atomic write")
	}
}

func TestSanitizeFileError(t *testing.T) {
	secret := filepath.Join(sessionPath, "secret", "sid")
	err := sanitizeFileError("read session", &os.PathError{Op: "open", Path: secret, Err: os.ErrNotExist})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), sessionPath) {
		t.Fatalf("error must not leak file paths: %v", err)
	}

	if sanitizeFileError("read session", nil) != nil {
		t.Fatal("nil error should stay nil")
	}
}

func TestFileProviderSessionRegenerateExistingNoPathLeak(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	if _, err := fp.SessionRead(context.Background(), sid); err != nil {
		t.Fatal(err)
	}
	if _, err := fp.SessionRead(context.Background(), sidNew); err != nil {
		t.Fatal(err)
	}

	_, err := fp.SessionRegenerate(context.Background(), sid, sidNew)
	if err == nil {
		t.Fatal("regenerating to an existing sid should fail")
	}
	if strings.Contains(err.Error(), sessionPath) || strings.Contains(err.Error(), string(os.PathSeparator)) {
		t.Fatalf("error must not leak file paths: %v", err)
	}
}

func TestFileProviderSessionRegenerateCorrupt(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)
	fp := &FileProvider{}

	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	if _, err := fp.SessionRead(context.Background(), sid); err != nil {
		t.Fatal(err)
	}

	// corrupt the old session file
	oldSidPath := filepath.Join(sessionPath, string(sid[0]), string(sid[1]), sid)
	if err := os.WriteFile(oldSidPath, []byte("this is not gob data"), 0o600); err != nil {
		t.Fatal(err)
	}

	// a corrupted old session must safely regenerate into an empty session
	s, err := fp.SessionRegenerate(context.Background(), sid, sidNew)
	if err != nil {
		t.Fatal("corrupted session should regenerate into an empty session:", err)
	}
	if s.Get(context.Background(), "k") != nil {
		t.Fatal("regenerated session should be empty")
	}

	exists, err := fp.SessionExist(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("old session file should be removed")
	}
	exists, err = fp.SessionExist(context.Background(), sidNew)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("new session file should exist")
	}
}

func TestFileProviderSessionDestroyShortSid(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	fp := &FileProvider{}
	_ = fp.SessionInit(context.Background(), 180, sessionPath)

	if err := fp.SessionDestroy(context.Background(), ""); err == nil {
		t.Fatal("destroying an empty sid should fail")
	}
	if err := fp.SessionDestroy(context.Background(), "1"); err == nil {
		t.Fatal("destroying a sid shorter than 2 should fail")
	}
}

func TestFileProviderManagerBadCookie(t *testing.T) {
	mutex.Lock()
	defer mutex.Unlock()
	os.RemoveAll(sessionPath)
	defer os.RemoveAll(sessionPath)

	conf := &ManagerConfig{
		CookieName:     "gosessionid",
		Gclifetime:     3600,
		ProviderConfig: sessionPath,
	}
	globalSessions, err := NewManager("file", conf)
	if err != nil {
		t.Fatal("init file session err", err)
	}

	// a malformed session cookie must safely become a fresh empty session
	r, _ := http.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", "gosessionid=%zz")
	w := httptest.NewRecorder()
	sess, err := globalSessions.SessionStart(w, r)
	if err != nil {
		t.Fatal("bad cookie should not fail the session start:", err)
	}
	if sess == nil {
		t.Fatal("bad cookie should become a fresh empty session")
	}
	if sess.Get(context.Background(), "k") != nil {
		t.Fatal("fresh session should be empty")
	}
}
