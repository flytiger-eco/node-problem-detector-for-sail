// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// TestManagerServe_TickAndWatcher covers Serve's ticker.C branch (triggering Check→repChan)
// And the watcher event branches (loglevel file write/delete). Uses the real LogLevelDir (a constant, not redirectable).
func TestManagerServe_TickAndWatcher(t *testing.T) {
	if _, err := os.Stat(LogLevelDir); os.IsNotExist(err) {
		if mkErr := os.MkdirAll(LogLevelDir, 0755); mkErr != nil {
			t.Skipf("unable to create LogLevelDir %q: %v", LogLevelDir, mkErr)
		}
		defer os.RemoveAll(LogLevelDir)
	}

	l := logr.Discard()
	failing := &mockStub{
		name:     "serve-checker",
		enabled:  true,
		internal: 1,
		runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
			cb([]*specs.CheckingItem{{Id: "x", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}}},
				&Acceptor{})
			return &specs.Result{State: specs.Failed, Message: "boom"}
		},
	}
	m := &Manager{
		logger:        &l,
		lock:          &sync.Mutex{},
		stubs:         map[specs.CheckerName]Stub{"serve-checker": failing},
		devices:       map[specs.DeviceType]*specs.DeviceList{},
		ticker:        NewTicker(1),
		checkingItems: []*specs.CheckingItem{},
	}

	ctx, cancel := context.WithCancel(context.Background())
	repChan := make(chan *specs.Report, 8)

	done := make(chan struct{})
	go func() {
		_ = m.Serve(ctx, repChan)
		close(done)
	}()

	// Wait for at least one tick to trigger Check
	select {
	case <-repChan:
	case <-time.After(3 * time.Second):
	}

	// Trigger watcher write + delete events
	levelFile := filepath.Join(LogLevelDir, LogLevelFile)
	_ = os.WriteFile(levelFile, []byte("5\n"), 0644)
	time.Sleep(600 * time.Millisecond)
	_ = os.Remove(levelFile)
	time.Sleep(600 * time.Millisecond)

	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not exit after cancel")
	}
}
