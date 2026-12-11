// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/go-logr/logr"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// buildManagerForInitTest constructs a minimal Manager suitable for
// Manager.Init() tests.  It bypasses NewManager() (which triggers real device
// detection via /proc) and sets only the fields that Init() actually reads.
func buildManagerForInitTest(deviceDetectors []func() (*specs.DeviceList, error)) *Manager {
	l := logr.Discard()
	return &Manager{
		stubs:           make(map[specs.CheckerName]Stub),
		logger:          &l,
		lock:            &sync.Mutex{},
		checkingItems:   []*specs.CheckingItem{},
		ticker:          NewTicker(3),
		deviceDetectors: deviceDetectors,
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_WithTempDB
// ---------------------------------------------------------------------------

// TestManagerInit_WithTempDB verifies that Manager.Init succeeds when supplied
// with a valid Config pointing to a SQLite database inside a temporary
// directory.  The device detector returns an empty device list, ReadConfig
// receives an empty path (returns an empty config without error), and no stubs
// are registered so the stub-init loop is a no-op.
func TestManagerInit_WithTempDB(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	config := &Config{
		SQLiteDBPath: dbPath,
		ConfigPath:   "", // empty → ReadConfig returns empty config immediately
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest([]func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) {
			return &specs.DeviceList{
				Type:    specs.DeviceTypePPU,
				Devices: []specs.Device{},
			}, nil
		},
	})

	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Manager.Init() with valid temp DB path returned error: %v", err)
	}

	// After a successful Init the handler must have been populated.
	if mgr.handler == nil {
		t.Error("Manager.handler is nil after successful Init()")
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_EmptySQLiteDBPath
// ---------------------------------------------------------------------------

// TestManagerInit_EmptySQLiteDBPath verifies that Init returns an error when
// the Config contains an empty SQLiteDBPath, because Config.Validate() rejects
// this value before any I/O is attempted.
func TestManagerInit_EmptySQLiteDBPath(t *testing.T) {
	config := &Config{
		SQLiteDBPath: "", // must fail Validate()
		ConfigPath:   "",
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest(nil)

	if err := mgr.Init(config, map[string]string{}); err == nil {
		t.Error("Manager.Init() with empty SQLiteDBPath should return an error, got nil")
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_InvalidDBPath
// ---------------------------------------------------------------------------

// TestManagerInit_InvalidDBPath verifies that Init returns an error when the
// SQLite database path points to a location that cannot be created, e.g. a
// deeply nested path under a non-existent root directory that the process has
// no permission to create.
func TestManagerInit_InvalidDBPath(t *testing.T) {
	config := &Config{
		SQLiteDBPath: "/dev/null/x/deep/path/test.db",
		ConfigPath:   "",
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest(nil)

	if err := mgr.Init(config, map[string]string{}); err == nil {
		t.Error("Manager.Init() with unwritable DB path should return an error, got nil")
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_DeviceDetection
// ---------------------------------------------------------------------------

// TestManagerInit_DeviceDetection verifies that Init invokes the registered
// device detector and that the device manager is initialised afterwards.
func TestManagerInit_DeviceDetection(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "detect.db")

	detectorCallCount := 0
	mockDetector := func() (*specs.DeviceList, error) {
		detectorCallCount++
		return &specs.DeviceList{
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{{Id: "gpu-0"}},
		}, nil
	}

	config := &Config{
		SQLiteDBPath: dbPath,
		ConfigPath:   "",
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest([]func() (*specs.DeviceList, error){mockDetector})

	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Manager.Init() returned unexpected error: %v", err)
	}

	if detectorCallCount == 0 {
		t.Error("Manager.Init() did not call the registered device detector")
	}

	// The device manager must be set after Init.
	if mgr.deviceManager == nil {
		t.Error("Manager.deviceManager is nil after successful Init()")
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_NoDetectors
// ---------------------------------------------------------------------------

// TestManagerInit_NoDetectors verifies that Init succeeds even when no device
// detectors are registered (the device manager simply has nothing to discover).
func TestManagerInit_NoDetectors(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "no-detectors.db")

	config := &Config{
		SQLiteDBPath: dbPath,
		ConfigPath:   "",
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest([]func() (*specs.DeviceList, error){})

	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Manager.Init() with no detectors returned unexpected error: %v", err)
	}
}

// ---------------------------------------------------------------------------
// TestManagerInit_HandlerPopulated
// ---------------------------------------------------------------------------

// TestManagerInit_HandlerPopulated verifies that after a successful Init the
// Manager's internal Handler is populated with the provided Config and a
// freshly created Cache.
func TestManagerInit_HandlerPopulated(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "handler.db")

	config := &Config{
		SQLiteDBPath: dbPath,
		ConfigPath:   "",
		CheckerNames: []string{},
		LogLevel:     0,
	}

	mgr := buildManagerForInitTest(nil)

	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Manager.Init() returned error: %v", err)
	}

	if mgr.handler == nil {
		t.Fatal("Manager.handler is nil after Init()")
	}
	if mgr.handler.Config == nil {
		t.Error("Manager.handler.Config is nil after Init()")
	}
	if mgr.handler.Cache == nil {
		t.Error("Manager.handler.Cache is nil after Init()")
	}
	if mgr.handler.DB == nil {
		t.Error("Manager.handler.DB is nil after Init()")
	}
}
