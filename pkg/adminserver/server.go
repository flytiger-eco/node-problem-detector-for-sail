// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// Package adminserver implements the process-level unified management entry: an HTTP service listening on a unix socket,
// Aggregates operational routes of components (dmesg manual resolution, dynamic log level adjustment, etc.),
// Supports direct in-container invocation via curl --unix-socket.
//
// Usage (inside the container):
//
//	SOCK=/var/run/node-problem-detector-for-sail/admin.sock
//	curl --unix-socket $SOCK http://localhost/loglevel
//	curl --unix-socket $SOCK -X PUT 'http://localhost/loglevel?level=5'
//	curl --unix-socket $SOCK -X DELETE http://localhost/loglevel
//	curl --unix-socket $SOCK -X POST 'http://localhost/dmesg/resolve?xid=79'
//
// Design doc: docs/designs/unified-admin-socket-server.md

package adminserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
)

// DefaultSockPath is the admin server's default unix socket path.
const DefaultSockPath = "/var/run/node-problem-detector-for-sail/admin.sock"

// Server is the unified management HTTP service listening on a unix socket.
// The route table is self-maintained (overwrite-style registration, idempotent); registration and startup order do not matter.
type Server struct {
	logger atomic.Value // logr.Logger, atomically read/written to avoid data races

	mu     sync.RWMutex
	routes map[string]http.HandlerFunc

	http *http.Server
}

// NewServer creates the admin server with the built-in /loglevel route.
func NewServer(logger logr.Logger) *Server {
	s := &Server{
		routes: map[string]http.HandlerFunc{},
	}
	s.logger.Store(logger)
	s.http = &http.Server{Handler: http.HandlerFunc(s.dispatch)}
	s.Handle("/loglevel", s.handleLogLevel)
	return s
}

// Handle registers (or overrides) a route. Idempotent, never panics, callable any time before or after Serve.
func (s *Server) Handle(pattern string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[pattern] = h
}

// dispatch routes by exact path; unknown paths get 404.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	h, ok := s.routes[r.URL.Path]
	s.mu.RUnlock()
	if !ok {
		http.Error(w, fmt.Sprintf("unknown path %q", r.URL.Path), http.StatusNotFound)
		return
	}
	h(w, r)
}

// Serve listens and serves on sockPath until ctx is cancelled.
// Stale socket handling: if connectable, another instance is already running — error out (avoid dual instances);
// Otherwise, delete the stale file and re-watch.
func (s *Server) Serve(ctx context.Context, sockPath string) error {
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o755); err != nil {
		return fmt.Errorf("failed to create socket dir: %w", err)
	}
	if _, err := os.Stat(sockPath); err == nil {
		conn, dialErr := net.DialTimeout("unix", sockPath, 500*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			return fmt.Errorf("admin server already listening on %s", sockPath)
		}
		if err := os.Remove(sockPath); err != nil {
			return fmt.Errorf("failed to remove stale socket %s: %w", sockPath, err)
		}
	}

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", sockPath, err)
	}
	s.getLogger().Info("admin server started", "sock", sockPath, "routes", s.routePatterns())

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.http.Shutdown(shutdownCtx)
	}()

	if err := s.http.Serve(ln); err != nil && err != http.ErrServerClosed {
		_ = os.Remove(sockPath)
		return err
	}
	_ = os.Remove(sockPath)
	return nil
}

// getLogger atomically reads the logger for safe handler use.
func (s *Server) getLogger() logr.Logger {
	if l, ok := s.logger.Load().(logr.Logger); ok {
		return l
	}
	return logr.Discard()
}

func (s *Server) routePatterns() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	patterns := make([]string, 0, len(s.routes))
	for p := range s.routes {
		patterns = append(patterns, p)
	}
	return patterns
}

// ---------------------------------------------------------------------------
// Package-level default singleton: components register routes via Handle, and main starts it via Serve.
// ---------------------------------------------------------------------------

var (
	defaultOnce   sync.Once
	defaultServer *Server
)

// Default returns the process-level default admin server singleton.
func Default(logger logr.Logger) *Server {
	defaultOnce.Do(func() {
		defaultServer = NewServer(logger)
	})
	return defaultServer
}

// Handle registers a route on the default singleton (lazily created with a discard logger when uninitialized).
func Handle(pattern string, h http.HandlerFunc) {
	Default(logr.Discard()).Handle(pattern, h)
}

// Serve starts the default singleton.
func Serve(ctx context.Context, logger logr.Logger, sockPath string) error {
	s := Default(logger)
	// Fill in the real logger on the lazy-creation path (atomic write, avoiding a data race with concurrent handlers).
	s.logger.Store(logger)
	return s.Serve(ctx, sockPath)
}
