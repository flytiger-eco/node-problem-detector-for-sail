// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// mgrWithStubs builds a test Manager with the given stubs, initializing ticker/devices.
func mgrWithStubs(stubs map[specs.CheckerName]Stub) *Manager {
	l := logr.Discard()
	return &Manager{
		stubs:   stubs,
		logger:  &l,
		lock:    &sync.Mutex{},
		ticker:  NewTicker(1),
		devices: map[specs.DeviceType]*specs.DeviceList{},
	}
}

// TestCheckOnce_CallbackAggregation covers report aggregation in the cb callback, valid/invalid item filtering,
// acceptor.Data aggregation, and the default success branch when returning nil / an empty State.
func TestCheckOnce_CallbackAggregation_Branch(t *testing.T) {
	// checker-a: the cb callback aggregates items (invalid ones filtered) + Data; returning nil → default Succeeded
	stubA := &mockStub{
		name:    "checker-a",
		enabled: true,
		runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
			cb([]*specs.CheckingItem{
				{Id: "ok", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
				{Id: "", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}}, // no Id, filtered out
				{Id: "nostate"}, // no State, filtered out
			}, &Acceptor{Data: map[string]string{"k": "v"}})
			return nil
		},
	}
	// checker-b: returns a Result with an empty State → default Succeeded is filled in
	stubB := &mockStub{
		name:    "checker-b",
		enabled: true,
		runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, _ func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
			return &specs.Result{}
		},
	}

	m := mgrWithStubs(map[specs.CheckerName]Stub{"checker-a": stubA, "checker-b": stubB})
	results := map[specs.CheckerName]*specs.Result{}
	report := &specs.Report{}
	m.CheckOnce(m.devices, []specs.CheckerName{"checker-a", "checker-b"}, results, report)

	if results["checker-a"].State != specs.Succeeded {
		t.Fatalf("checker-a should default to Succeeded, got %v", results["checker-a"])
	}
	if results["checker-b"].State != specs.Succeeded {
		t.Fatalf("checker-b with an empty State should be filled with Succeeded, got %v", results["checker-b"])
	}
	if len(report.CheckingItems["checker-a"]) != 1 {
		t.Fatalf("only 1 valid item should be aggregated, got %d", len(report.CheckingItems["checker-a"]))
	}
	if report.Data["checker-a"] == nil {
		t.Fatal("acceptor.Data should be aggregated into report.Data")
	}
}

// TestCheckOnce_SkipDownstream_Branch covers the branch where downstream checkers are skipped when a dependency checker's Effect.SkipDownstream applies.
func TestCheckOnce_SkipDownstream_Branch(t *testing.T) {
	downstream := &mockStub{
		name:     "downstream",
		enabled:  true,
		runAfter: []specs.CheckerName{"dep"},
	}
	m := mgrWithStubs(map[specs.CheckerName]Stub{"downstream": downstream})
	// Preset dependency result: SkipDownstream=true
	results := map[specs.CheckerName]*specs.Result{
		"dep": {State: specs.Failed, Effect: &specs.Effect{SkipDownstream: true}},
	}
	report := &specs.Report{}
	m.CheckOnce(m.devices, []specs.CheckerName{"downstream"}, results, report)

	if results["downstream"] == nil || results["downstream"].State != specs.Skipped {
		t.Fatalf("the downstream should be skipped, got %v", results["downstream"])
	}
	if downstream.runCount != 0 {
		t.Fatal("a skipped downstream should not execute Run")
	}
}

// TestCheckOnce_NoNeedToRun_Branch covers the early-return branch when needToRunCheckers is empty.
func TestCheckOnce_NoNeedToRun_Branch(t *testing.T) {
	m := mgrWithStubs(map[specs.CheckerName]Stub{})
	results := map[specs.CheckerName]*specs.Result{}
	// checkerNames points to a non-existent stub → stubs is empty → needToRun is empty
	m.CheckOnce(m.devices, []specs.CheckerName{"nonexistent"}, results, &specs.Report{})
	if len(results) != 0 {
		t.Fatal("results should be empty when no checkers can run")
	}
}

// TestCheck_FailedAggregation_Branch covers the error message aggregation branch for failed results in Check.
func TestCheck_FailedAggregation_Branch(t *testing.T) {
	failStub := &mockStub{
		name:     "fail-checker",
		enabled:  true,
		internal: 1,
		runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, _ func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
			return &specs.Result{State: specs.Failed, Message: "boom", Error: os.ErrPermission}
		},
	}
	m := mgrWithStubs(map[specs.CheckerName]Stub{"fail-checker": failStub})
	report := &specs.Report{}
	err := m.Check(report)
	if err == nil {
		t.Fatal("a failing checker should make Check return an aggregated error")
	}
	if report.CheckerResults["fail-checker"].State != specs.Failed {
		t.Fatal("the report should record the failure result")
	}
}

// TestCheck_NoEnabledCheckers_Branch covers Check returning nil when no checkers are enabled.
func TestCheck_NoEnabledCheckers_Branch(t *testing.T) {
	disabled := &mockStub{name: "disabled", enabled: false, internal: 1}
	m := mgrWithStubs(map[specs.CheckerName]Stub{"disabled": disabled})
	if err := m.Check(&specs.Report{}); err != nil {
		t.Fatalf("no enabled checkers should return nil, got %v", err)
	}
}

// TestNewFSWatcher_AddError_Branch covers the watcher.Add failure (path does not exist) branch.
func TestNewFSWatcher_AddError_Branch(t *testing.T) {
	if _, err := NewFSWatcher("/nonexistent/dir/xyz"); err == nil {
		t.Fatal("Add on a non-existent path should error")
	}
}

// TestSaveReport_Branch covers saveReport's directory-creation success and write-failure branches.
func TestSaveReport_Branch(t *testing.T) {
	dir := t.TempDir()
	// Normal: create a subdirectory and write a file inside the directory
	p := filepath.Join(dir, "sub", "report.json")
	if err := saveReport(&specs.Report{}, p); err != nil {
		t.Fatalf("a normal save should succeed: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the report file should exist: %v", err)
	}
	// Write failure: the target path's parent directory is a file
	badFile := filepath.Join(dir, "afile")
	if err := os.WriteFile(badFile, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := saveReport(&specs.Report{}, filepath.Join(badFile, "nested", "r.json")); err == nil {
		t.Fatal("a parent path being a file should error")
	}
}
