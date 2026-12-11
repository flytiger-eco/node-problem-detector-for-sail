// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"runtime"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"k8s.io/client-go/tools/record"
)

// ---------------------------------------------------------------------------
// emitEvents tests
// ---------------------------------------------------------------------------

// TestEmit_NilRecorder_EmptyEventsDoesNotPanic verifies that emitEvents with
// a nil recorder and an empty events slice does not panic.  The recorder is
// only dereferenced inside the iteration loop, so an empty slice is safe.
func TestEmit_NilRecorder_EmptyEventsDoesNotPanic(t *testing.T) {
	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: NewCheckpoint(""),
		// recorder intentionally left nil
	}
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("emitEvents() panicked with nil recorder and empty events: %v", r)
		}
	}()
	notifier.emitEvents([]specs.EventRule{})
}

// TestEmit_NilNode_WithFakeRecorderDoesNotPanic verifies that emitEvents
// handles a nil node gracefully when a valid recorder is provided.  The
// implementation guards n.node with a nil check before setting the UID, so a
// nil node must not cause a panic.
func TestEmit_NilNode_WithFakeRecorderDoesNotPanic(t *testing.T) {
	fakeRecorder := record.NewFakeRecorder(10)
	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: NewCheckpoint(""),
		recorder:   fakeRecorder,
		nodeName:   "test-node",
		node:       nil, // nil node must be tolerated by the implementation
	}
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("emitEvents() panicked with nil node and non-nil recorder: %v", r)
		}
	}()
	notifier.emitEvents([]specs.EventRule{
		{Type: "Warning", Reason: "TestReason", Message: "test message"},
	})
}

// TestEmit_EmptyEvents_IsNoOp verifies that calling emitEvents with an empty
// events slice is completely harmless regardless of the recorder state.
func TestEmit_EmptyEvents_IsNoOp(t *testing.T) {
	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: NewCheckpoint(""),
		// recorder is nil; safe because the loop body is never entered
	}
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("emitEvents() with empty slice panicked: %v", r)
		}
	}()
	notifier.emitEvents([]specs.EventRule{})
}

// TestEmit_MultipleEvents_RecorderCalledForEach verifies that emitEvents
// calls the recorder exactly once per event in the provided slice.
func TestEmit_MultipleEvents_RecorderCalledForEach(t *testing.T) {
	const bufferSize = 10
	fakeRecorder := record.NewFakeRecorder(bufferSize)
	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: NewCheckpoint(""),
		recorder:   fakeRecorder,
		nodeName:   "multi-event-node",
		node:       nil,
	}

	eventRules := []specs.EventRule{
		{Type: "Warning", Reason: "Reason1", Message: "first event"},
		{Type: "Normal", Reason: "Reason2", Message: "second event"},
		{Type: "Warning", Reason: "Reason3", Message: "third event"},
	}

	notifier.emitEvents(eventRules)

	// Drain the buffered channel and count received events.
	receivedCount := 0
	for {
		select {
		case <-fakeRecorder.Events:
			receivedCount++
		default:
			goto done
		}
	}
done:
	if receivedCount != len(eventRules) {
		t.Errorf("expected %d events recorded, got %d", len(eventRules), receivedCount)
	}
}

// ---------------------------------------------------------------------------
// GetBootId tests
// ---------------------------------------------------------------------------

// TestGetBootId_Availability verifies that GetBootId succeeds on Linux where
// /proc/sys/kernel/random/boot_id is expected to exist, returning a
// non-empty boot identifier string.
func TestGetBootId_Availability(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Skipping TestGetBootId_Availability: requires Linux (/proc/sys/kernel/random/boot_id)")
	}
	bootId, err := utils.GetBootId()
	if err != nil {
		t.Fatalf("GetBootId() returned unexpected error on Linux: %v", err)
	}
	if bootId == "" {
		t.Error("GetBootId() returned an empty string on Linux; want a non-empty boot ID")
	}
}

// TestGetBootId_SkipOnNonLinux documents that GetBootId is expected to fail
// on platforms without /proc/sys/kernel/random/boot_id.
func TestGetBootId_SkipOnNonLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Skipping TestGetBootId_SkipOnNonLinux: running on Linux (test targets non-Linux platforms)")
	}
	_, err := utils.GetBootId()
	if err == nil {
		t.Log("GetBootId() succeeded on non-Linux; /proc may be emulated on this system")
	} else {
		t.Logf("GetBootId() correctly returned error on non-Linux: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Notify tests
// ---------------------------------------------------------------------------

// TestNotify_Basic_NoReportsReturnsNil verifies that calling Notify with no
// report arguments returns nil without panicking.  When the variadic slice is
// empty the update loop never executes, needUpdate stays false, and neither
// the Kubernetes client nor the recorder is touched.
func TestNotify_Basic_NoReportsReturnsNil(t *testing.T) {
	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: NewCheckpoint(""),
		// client and recorder are nil; safe because needUpdate stays false
	}
	if err := notifier.Notify(); err != nil {
		t.Errorf("Notify() with no reports returned error: %v", err)
	}
}

// TestNotify_Basic_InitializedCheckpointNoUpdate verifies that once a
// checkpoint is already initialized and the incoming report contains no
// failing items, Notify returns nil without making any Kubernetes API calls.
func TestNotify_Basic_InitializedCheckpointNoUpdate(t *testing.T) {
	cp := NewCheckpoint("")
	cp.SetInitialized() // mark as initialized so IsInitialized() returns true

	notifier := &Notifier{
		logger:     logr.Discard(),
		lock:       &sync.Mutex{},
		config:     &NotifierConfig{},
		checkpoint: cp,
		// client is nil; safe because needUpdate will be false
	}

	// A report with a succeeded checker and no failed items produces no update.
	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			"test-checker": {State: specs.Succeeded},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			"test-checker": {
				{
					Id:     "item-ok",
					Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded},
				},
			},
		},
	}

	if err := notifier.Notify(report); err != nil {
		t.Errorf("Notify() with no-op report returned error: %v", err)
	}
}
