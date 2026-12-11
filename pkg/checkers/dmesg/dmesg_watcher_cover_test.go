// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agiledragon/gomonkey/v2"
	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	kmsgwatcher "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/kmsgwatcher"
	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
)

type fakeLogWatcher struct {
	ch      chan *kmsgwatcher.Log
	stopped bool
}

func (f *fakeLogWatcher) Watch() (<-chan *kmsgwatcher.Log, error) { return f.ch, nil }
func (f *fakeLogWatcher) Stop()                                   { f.stopped = true }

func newDmesgTestDB(t *testing.T) (*sql.DB, *dbpkg.DmesgTable) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "d.db")
	db, err := sql.Open("sqlite3", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); os.Remove(f) })
	tbl := dbpkg.NewDmesgTable(db, logr.Discard(), "dmesg_v1", 3600, 100)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	return db, tbl
}

// logLine constructs a test kmsg log line.
func logLine(msg string) *kmsgwatcher.Log {
	return &kmsgwatcher.Log{
		Message:   msg,
		Timestamp: time.Now(),
	}
}

func TestDmesgWatcher_Init(t *testing.T) {
	db, tbl := newDmesgTestDB(t)
	d := NewDmesgWatcher()
	called := false
	if err := d.Init("boot", db, tbl, logr.Discard(), func(bool) { called = true }); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
	if d.db == nil || d.table == nil {
		t.Fatal("fields should be set after Init")
	}
	_ = called
}

func TestDmesgWatcher_run_ParseSaveCallback(t *testing.T) {
	db, tbl := newDmesgTestDB(t)
	ch := make(chan *kmsgwatcher.Log, 1)
	callbackCalled := make(chan bool, 1)
	d := NewDmesgWatcher()
	d.db = db
	d.table = tbl
	d.logger = logr.Discard()
	d.bootId = "boot"
	d.logChan = ch
	d.ctx = context.Background()
	d.callback = func(bool) { callbackCalled <- true }

	done := make(chan bool, 1)
	go func() { done <- d.run() }()

	// Send a parseable PPU XID log line
	ch <- logLine("[alixpu] PPU0011_default_gi Xid (0001:0b:00.0): 2703, err")
	select {
	case <-callbackCalled:
	case <-time.After(3 * time.Second):
		t.Fatal("callback was not invoked")
	}
	// Closing the channel -> run returns true
	close(ch)
	select {
	case ret := <-done:
		if !ret {
			t.Fatal("a closed channel should return true")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return")
	}
}

func TestDmesgWatcher_run_CtxDone(t *testing.T) {
	db, tbl := newDmesgTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	d := NewDmesgWatcher()
	d.db = db
	d.table = tbl
	d.logger = logr.Discard()
	d.logChan = make(chan *kmsgwatcher.Log)
	d.ctx = ctx
	d.callback = func(bool) {}

	done := make(chan bool, 1)
	go func() { done <- d.run() }()
	cancel()
	select {
	case ret := <-done:
		if ret {
			t.Fatal("ctx.Done should return false")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return")
	}
}

func TestDmesgWatcher_Save_Error(t *testing.T) {
	db, tbl := newDmesgTestDB(t)
	d := NewDmesgWatcher()
	d.db = db
	d.table = tbl
	d.logger = logr.Discard()
	db.Close() // Begin fails after close
	err := d.Save([]*dbpkg.DmesgTableRow{{Type: "PpuXid", ErrorCode: "1", DevPciId: "0000:00:00.0"}})
	if err == nil {
		t.Fatal("Save should error after closing the db")
	}
}

func TestDmesgWatcher_Close(t *testing.T) {
	d := NewDmesgWatcher()
	d.logger = logr.Discard()
	d.ctx = context.Background()
	// watcher is nil -> return directly
	d.Close()
	// Set a fake watcher -> exercise the Stop branch
	fw := &fakeLogWatcher{ch: make(chan *kmsgwatcher.Log)}
	d.watcher = fw
	d.Close()
	if !fw.stopped {
		t.Fatal("Close should call watcher.Stop")
	}
}

func TestDmesgWatcher_Run_And_initWatcher(t *testing.T) {
	// Stub New to return a fake watcher, avoiding really opening /dev/kmsg
	fw := &fakeLogWatcher{ch: make(chan *kmsgwatcher.Log)}
	p := gomonkey.ApplyFunc(kmsgwatcher.New, func(kmsgwatcher.WatcherConfig) kmsgwatcher.LogWatcher {
		return fw
	})
	defer p.Reset()

	db, tbl := newDmesgTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel in advance so run() immediately returns false on ctx.Done and Run breaks
	d := NewDmesgWatcher()
	d.db = db
	d.table = tbl
	d.logger = logr.Discard()
	d.ctx = ctx
	d.callback = func(bool) {}

	done := make(chan struct{})
	go func() { d.Run(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit within the timeout")
	}
}
