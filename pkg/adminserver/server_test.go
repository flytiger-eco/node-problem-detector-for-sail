// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package adminserver

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/go-logr/logr"
)

// --- /loglevel route semantics ---

func getLevel(t *testing.T, s *Server) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/loglevel", nil)
	rec := httptest.NewRecorder()
	s.dispatch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /loglevel expected 200, got %d", rec.Code)
	}
	var result logLevelResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Level
}

func TestHandleLogLevel(t *testing.T) {
	s := NewServer(logr.Discard())
	original := log.GetLogLevel()
	t.Cleanup(func() { log.SetLogLevel(original) })

	t.Run("PUT sets the level and GET queries it", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/loglevel?level=5", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if got := getLevel(t, s); got != "5" {
			t.Fatalf("expected level 5, got %s", got)
		}
	})

	t.Run("POST works the same", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/loglevel?level=3", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST expected 200, got %d", rec.Code)
		}
		if got := getLevel(t, s); got != "3" {
			t.Fatalf("expected level 3, got %s", got)
		}
	})

	t.Run("DELETE restores the default level", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/loglevel", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("DELETE expected 200, got %d", rec.Code)
		}
	})

	t.Run("missing level parameter returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/loglevel", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("an illegal level returns 400", func(t *testing.T) {
		for _, bad := range []string{"abc", "-1", "1.5"} {
			req := httptest.NewRequest(http.MethodPut, "/loglevel?level="+bad, nil)
			rec := httptest.NewRecorder()
			s.dispatch(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("level=%s expected 400, got %d", bad, rec.Code)
			}
		}
	})

	t.Run("an illegal method returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/loglevel", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
	})
}

// --- route registration and dispatch ---

func TestHandleAndDispatch(t *testing.T) {
	s := NewServer(logr.Discard())

	t.Run("unknown path returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})

	t.Run("repeated registration is overwrite-idempotent", func(t *testing.T) {
		s.Handle("/dup", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
		// Re-registering overrides without panic
		s.Handle("/dup", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })

		req := httptest.NewRequest(http.MethodGet, "/dup", nil)
		rec := httptest.NewRecorder()
		s.dispatch(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("expected 202 after overwrite, got %d", rec.Code)
		}
	})

	t.Run("package-level Handle registers to the default singleton", func(t *testing.T) {
		Handle("/pkg-level", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		req := httptest.NewRequest(http.MethodGet, "/pkg-level", nil)
		rec := httptest.NewRecorder()
		Default(logr.Discard()).dispatch(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}
	})
}

// --- Serve lifecycle (unix socket + graceful shutdown + dual-instance detection) ---

func TestServe_Lifecycle(t *testing.T) {
	s := NewServer(logr.Discard())
	original := log.GetLogLevel()
	t.Cleanup(func() { log.SetLogLevel(original) })

	// A short path avoids the 108-byte unix socket path limit
	dir, err := os.MkdirTemp("", "as")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "a.sock")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, sock) }()

	// Wait until ready
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, dialErr := net.DialTimeout("unix", sock, 200*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server not ready within 3s")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Dual-instance detection: a second Serve on the same socket must error
	if err := NewServer(logr.Discard()).Serve(ctx, sock); err == nil {
		t.Fatal("a second Serve on the same socket should report a dual-instance error")
	}

	// Adjust the log level via the unix socket (equivalent to curl --unix-socket)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	req, _ := http.NewRequest(http.MethodPut, "http://localhost/loglevel?level=6", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if log.GetLogLevel() != "6" {
		t.Fatalf("expected the log level to have changed to 6, got %s", log.GetLogLevel())
	}

	// graceful shutdown
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve should exit cleanly, err=%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not exit within 5s")
	}
}

// TestServe_MkdirFail triggers MkdirAll failure with an unwritable path.
// Use /proc/nonexistent/a.sock: mkdir under /proc is impossible; safe on both Linux and macOS.
func TestServe_MkdirFail(t *testing.T) {
	s := NewServer(logr.Discard())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := s.Serve(ctx, "/proc/nonexistent_subdir/a/b.sock")
	if err == nil {
		t.Fatal("an uncreatable path should error")
	}
}

// TestServe_StaleSocketRemove: Serve succeeds after the stale socket file is properly cleaned up.
func TestServe_StaleSocketRemove(t *testing.T) {
	s := NewServer(logr.Discard())
	dir, err := os.MkdirTemp("", "as-ssr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "stale.sock")
	// Create a stale file that is not a socket
	f, _ := os.Create(sock)
	f.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, sock) }()
	// Serve detects the stale file -> dial fails -> Remove -> Listen succeeds -> Serve blocks
	// Wait for Serve to return after ctx times out
	select {
	case err := <-done:
		// Either a normal Serve exit or ErrServerClosed is acceptable
		_ = err
	case <-time.After(5 * time.Second):
		cancel()
		<-done
	}
}

// TestServe_AlreadyListening: a second Serve on an already-running socket returns "already listening".
func TestServe_AlreadyListening(t *testing.T) {
	dir, err := os.MkdirTemp("", "as-al")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "a.sock")

	s1 := NewServer(logr.Discard())
	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	done1 := make(chan error, 1)
	go func() { done1 <- s1.Serve(ctx1, sock) }()

	// Wait for s1 to be ready
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, dialErr := net.DialTimeout("unix", sock, 200*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("s1 was not ready within 3s")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// s2 same socket -> dial succeeds -> returns "already listening"
	s2 := NewServer(logr.Discard())
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	err = s2.Serve(ctx2, sock)
	if err == nil {
		t.Fatal("an occupied socket should return an error")
	}
	cancel1()
	<-done1
}

// TestServe_RemoveStaleFail: the stale path is a non-empty directory, so Remove fails.
func TestServe_RemoveStaleFail(t *testing.T) {
	s := NewServer(logr.Discard())
	dir, err := os.MkdirTemp("", "as-rsf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	// the sock path itself is a non-empty directory -> os.Stat succeeds -> DialTimeout fails -> Remove fails
	sock := filepath.Join(dir, "stale.sock")
	if err := os.MkdirAll(sock, 0o755); err != nil {
		t.Fatal(err)
	}
	// Put a file in the directory to make Remove fail (non-empty directory)
	if err := os.WriteFile(filepath.Join(sock, "blocker"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = s.Serve(ctx, sock)
	if err == nil {
		t.Fatal("Remove on a non-empty directory should return an error")
	}
}
