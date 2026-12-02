package grace

import (
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func testHandler(block <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if block != nil {
			<-block
		}
		_, _ = w.Write([]byte("ok"))
	})
}

// Shutdown on a server that never started must not block.
func TestShutdownNotRunning(t *testing.T) {
	srv := NewServer("127.0.0.1:18081", testHandler(nil))

	done := make(chan struct{})
	go func() {
		srv.Shutdown()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown blocked on a server that is not running")
	}
}

// A shutdown requested before the serve loop starts must take effect as
// soon as the loop runs, instead of being lost.
func TestShutdownRequestedBeforeServe(t *testing.T) {
	srv := NewServer("127.0.0.1:18082", testHandler(nil))
	srv.Shutdown()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- srv.ServeWithListener(ln)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal("serve loop returned unexpected error:", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve loop did not stop after a pre-requested shutdown")
	}
}

// Shutdown only waits for requests still in flight: it must not return
// while a request is being handled, and must finish once it completes.
func TestShutdownWaitsOnlyForInflightRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-release
		_, _ = w.Write([]byte("ok"))
	})

	srv := NewServer("127.0.0.1:18083", handler)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.ServeWithListener(ln)
	}()

	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	<-started

	shutdownDone := make(chan struct{})
	go func() {
		srv.Shutdown()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
		t.Fatal("shutdown returned while a request was still in flight")
	case <-time.After(300 * time.Millisecond):
	}

	close(release)

	select {
	case <-shutdownDone:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not finish after the in-flight request completed")
	}

	if err := <-serveDone; err != nil {
		t.Fatal("serve loop returned unexpected error:", err)
	}
}

// A failed fork must roll back: return an error, keep serving and allow a
// later retry instead of killing the process.
func TestForkRollbackWhenListenerNotTCP(t *testing.T) {
	srv := NewServer("127.0.0.1:18084", testHandler(nil))
	// srv.ln is nil, i.e. not a *net.TCPListener
	if err := srv.fork(); err == nil {
		t.Fatal("expected fork to fail for a server without a TCP listener")
	}
	if runningServersForked {
		t.Fatal("runningServersForked must be reset after a failed fork")
	}
}
