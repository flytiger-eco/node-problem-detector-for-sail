// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// ---------------------------------------------------------------------------
// Helper: build a lightweight Manager dedicated to Serve tests
// Avoid calling NewManager() (which triggers GPU device detection); set the necessary fields directly.
// ---------------------------------------------------------------------------

func newServeTestManager() *Manager {
	discardLogger := logr.Discard()
	return &Manager{
		logger:        &discardLogger,
		lock:          &sync.Mutex{},
		stubs:         make(map[specs.CheckerName]Stub),
		devices:       map[specs.DeviceType]*specs.DeviceList{},
		ticker:        NewTicker(60), // 60s interval, ensuring the ticker never fires during the test
		checkingItems: []*specs.CheckingItem{},
	}
}

// ---------------------------------------------------------------------------
// TestManagerServe_ImmediateCancel
// When the passed context is cancelled before Serve is called, Serve should return nil immediately.
// ---------------------------------------------------------------------------

func TestManagerServe_ImmediateCancel(t *testing.T) {
	// Ensure LogLevelDir exists, otherwise NewFSWatcher fails
	if _, err := os.Stat(LogLevelDir); os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(LogLevelDir, 0755); mkdirErr != nil {
			t.Skipf("unable to create LogLevelDir %q (root permission may be required): %v", LogLevelDir, mkdirErr)
		}
		// Clean up only if this test created the directory, to avoid deleting a pre-existing system directory
		defer os.RemoveAll(LogLevelDir)
	}

	managerInstance := newServeTestManager()

	// With an already-cancelled context, Serve's select should immediately hit the ctx.Done() branch
	cancelCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn() // cancel before calling Serve

	reportChannel := make(chan *specs.Report, 1)

	serveErr := managerInstance.Serve(cancelCtx, reportChannel)

	if serveErr != nil {
		t.Errorf("Serve() should return nil when the context is already cancelled, got: %v", serveErr)
	}
}

// ---------------------------------------------------------------------------
// TestManagerServe_ImmediateCancel_NoReportsEmitted
// Verify no Report is written to the channel before context cancellation
// ---------------------------------------------------------------------------

func TestManagerServe_ImmediateCancel_NoReportsEmitted(t *testing.T) {
	if _, err := os.Stat(LogLevelDir); os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(LogLevelDir, 0755); mkdirErr != nil {
			t.Skipf("unable to create LogLevelDir %q: %v", LogLevelDir, mkdirErr)
		}
		defer os.RemoveAll(LogLevelDir)
	}

	managerInstance := newServeTestManager()

	cancelCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn()

	// Use a large enough buffer to prevent a full channel from blocking
	reportChannel := make(chan *specs.Report, 10)

	_ = managerInstance.Serve(cancelCtx, reportChannel)

	// ctx is cancelled; the ticker must not fire and the channel must not receive any Report
	if len(reportChannel) != 0 {
		t.Errorf("Serve() should not write any Report to reportChannel when the context is cancelled immediately, but wrote %d", len(reportChannel))
	}
}

// ---------------------------------------------------------------------------
// TestManagerServe_ContextCancelledDuringServe
// Verify that after Serve starts, cancelling the context in another goroutine makes Serve exit correctly and return nil
// ---------------------------------------------------------------------------

func TestManagerServe_ContextCancelledDuringServe(t *testing.T) {
	if _, err := os.Stat(LogLevelDir); os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(LogLevelDir, 0755); mkdirErr != nil {
			t.Skipf("unable to create LogLevelDir %q: %v", LogLevelDir, mkdirErr)
		}
		defer os.RemoveAll(LogLevelDir)
	}

	managerInstance := newServeTestManager()

	cancelCtx, cancelFn := context.WithCancel(context.Background())
	reportChannel := make(chan *specs.Report, 10)

	// Run Serve in a separate goroutine and record the result
	type serveResult struct {
		err error
	}
	resultChan := make(chan serveResult, 1)

	go func() {
		serveErr := managerInstance.Serve(cancelCtx, reportChannel)
		resultChan <- serveResult{err: serveErr}
	}()

	// Cancel immediately (Serve may have just started or be waiting in select)
	cancelFn()

	// Wait for Serve to exit, up to 3 seconds, to prevent the test from hanging
	waitCtx, waitCancelFn := context.WithTimeout(context.Background(), 3*time.Second)
	defer waitCancelFn()

	select {
	case result := <-resultChan:
		if result.err != nil {
			t.Errorf("Serve() should return nil when the context is cancelled, got: %v", result.err)
		}
	case <-waitCtx.Done():
		t.Error("Serve() did not exit within 3 seconds after context cancellation; there may be a blockage")
	}
}
