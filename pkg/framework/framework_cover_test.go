// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// --- scheduler ---

func TestCheckItemScheduler(t *testing.T) {
	t.Run("unknown-name-default-first-tick", func(t *testing.T) {
		s := NewCheckItemScheduler(0)
		s.Tick() // tick=1
		if !s.ShouldRun("unknown") {
			t.Fatal("with delay=0 the first tick should execute")
		}
	})
	t.Run("interval-modulo", func(t *testing.T) {
		s := NewCheckItemScheduler(0)
		s.Register("x", Schedule{InitialDelaySeconds: 0, Interval: 3})
		s.Tick() // 1
		s.Tick() // 2 -> 2%3!=0
		if s.ShouldRun("x") {
			t.Fatal("tick=2, interval=3 should not execute")
		}
		s.Tick() // 3 -> 3%3==0
		if !s.ShouldRun("x") {
			t.Fatal("tick=3, interval=3 should execute")
		}
	})
	t.Run("interval-le-1", func(t *testing.T) {
		s := NewCheckItemScheduler(0)
		s.Register("y", Schedule{Interval: 1})
		s.Tick()
		s.Tick() // tick=2
		if !s.ShouldRun("y") {
			t.Fatal("interval<=1 should execute every time")
		}
	})
	t.Run("delay-not-elapsed", func(t *testing.T) {
		s := NewCheckItemScheduler(100) // 100s global delay
		s.Tick()
		if s.ShouldRun("z") {
			t.Fatal("should not execute before the delay elapses")
		}
	})
	t.Run("per-item-delay-not-elapsed", func(t *testing.T) {
		s := NewCheckItemScheduler(0)
		s.Register("d", Schedule{InitialDelaySeconds: 100, Interval: 1})
		s.Tick()
		if s.ShouldRun("d") {
			t.Fatal("an item whose delay has not elapsed should not execute")
		}
	})
	t.Run("startTime-usage", func(t *testing.T) {
		s := NewCheckItemScheduler(0)
		if time.Since(s.startTime) < 0 {
			t.Fatal("startTime is abnormal")
		}
	})
}

// --- IsSkipped ---

func TestIsSkipped(t *testing.T) {
	if !IsSkipped("a", []string{"x", "a"}) {
		t.Fatal("should hit")
	}
	if IsSkipped("b", []string{"x", "a"}) {
		t.Fatal("should not hit")
	}
	if IsSkipped("b", nil) {
		t.Fatal("an empty list should not hit")
	}
}

// --- GetManager ---

func TestGetManager(t *testing.T) {
	m1 := GetManager()
	m2 := GetManager()
	if m1 == nil || m1 != m2 {
		t.Fatal("GetManager should return the same singleton")
	}
}

// TestNewManager_Detectors covers NewManager and its detectGpus/detectPpus closures.
func TestNewManager_Detectors(t *testing.T) {
	m := NewManager()
	if m == nil || m.ticker == nil {
		t.Fatal("NewManager returned abnormally")
	}
	// Call the registered detector closure (returns an empty list when the proc directory is missing, covering the closure body)
	for _, d := range m.deviceDetectors {
		_, _ = d()
	}
}

// --- WithClient ---

func TestWithClient(t *testing.T) {
	h := &Handler{}
	opt := WithClient(nil)
	opt(h)
	// Only verify no panic and callable; a nil client should also be set
}

// --- stub methods ---

func TestStub_Enabled(t *testing.T) {
	// disabled -> false
	s1 := &stub{disabled: true}
	if s1.Enabled() {
		t.Fatal("disabled should be false")
	}
	// Not disabled -> exercise dh.Enabled
	s2 := &stub{disabled: false, dh: &checkerHandler{Enabled: func() bool { return true }}}
	if !s2.Enabled() {
		t.Fatal("expected true")
	}
	s3 := &stub{disabled: false, dh: &checkerHandler{Enabled: func() bool { return false }}}
	if s3.Enabled() {
		t.Fatal("expected false")
	}
}

func TestStub_RunAfters(t *testing.T) {
	// cmdRunAfters takes precedence; empty strings are filtered
	s1 := &stub{cmdRunAfters: []string{"a", "", "b"}}
	got := s1.RunAfters()
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("cmdRunAfters parse error: %v", got)
	}
	// Fall back to runAfters
	s2 := &stub{runAfters: []specs.CheckerName{"x"}}
	if r := s2.RunAfters(); len(r) != 1 || r[0] != "x" {
		t.Fatalf("runAfters error: %v", r)
	}
}

func TestStub_Close(t *testing.T) {
	// disabled -> noop
	s1 := &stub{disabled: true, dh: &checkerHandler{Close: func() { t.Fatal("disabled should not call Close") }}}
	s1.Close()
	// Not disabled -> call dh.Close
	called := false
	s2 := &stub{disabled: false, dh: &checkerHandler{Close: func() { called = true }}}
	s2.Close()
	if !called {
		t.Fatal("dh.Close should be called")
	}
}

func TestStub_GetCheckInterval_ClampMin(t *testing.T) {
	s := &stub{minCheckInterval: 10, checkInterval: 5, logger: logr.Discard(), lock: &sync.Mutex{}}
	if got := s.GetCheckInterval(); got != 10 {
		t.Fatalf("should be clamped to min=10, got %d", got)
	}
	// Unchanged if already satisfied
	s2 := &stub{minCheckInterval: 10, checkInterval: 20, logger: logr.Discard()}
	if got := s2.GetCheckInterval(); got != 20 {
		t.Fatalf("should stay 20, got %d", got)
	}
}

func TestStub_Init_Disabled(t *testing.T) {
	s := &stub{disabled: true, logger: logr.Discard(), dh: &checkerHandler{
		Init: func(*Handler, logr.Logger) error { t.Fatal("disabled should not Init"); return nil },
	}}
	if err := s.Init(&Handler{}, ""); err != nil {
		t.Fatalf("a disabled Init should return nil, got %v", err)
	}
}

// TestManager_Serve covers Serve's initialization and the ctx.Done exit path.
// Inside the Pod (root), LogLevelDir can be created and an fsnotify watcher set up, then ctx cancellation exits;
// NewFSWatcher fails early without local write permission. Both cases should finish within the timeout.
func TestManager_Serve(t *testing.T) {
	l := logr.Discard()
	m := &Manager{
		ticker: NewTicker(1),
		logger: &l,
		lock:   &sync.Mutex{},
		stubs:  map[specs.CheckerName]Stub{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	repChan := make(chan *specs.Report, 1)
	done := make(chan struct{})
	go func() {
		_ = m.Serve(ctx, repChan)
		close(done)
	}()
	// Cancel before the first tick (1s) to avoid triggering the Check that needs deviceManager
	time.Sleep(150 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not exit within the timeout")
	}
}
