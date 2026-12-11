// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"os"
	"runtime"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/go-logr/logr"
)

// ---------------------------------------------------------------------------
// DmesgChecker.Init()
//
// Helper function createTempSQLiteDB is defined in the same package's checker_extra_test.go; used directly here.
// The sqlite3 driver side-effect import is also provided by checker_extra_test.go; no need to repeat it here.
// ---------------------------------------------------------------------------

// TestDmesgCheckerInit_Success verifies: Init() with a valid SQLite database
// Can create the table and correctly set the handler, logger, table and other fields.
//
// Note: the end of Init() starts DmesgWatcher.Run() in a goroutine,
// That goroutine tries to open /dev/kmsg (the kmsg plugin).
// To prevent GetLogWatcherOrDie from killing the process when no device is found in the test environment,
// Here the plugin is configured as filelog pointing to a temporary empty file.
func TestDmesgCheckerInit_Success(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("this test requires a Linux environment (GetBootId depends on /proc/sys/kernel/random/boot_id)")
	}

	sqlDB, cleanupDB := createTempSQLiteDB(t)
	defer cleanupDB()

	// Create a temporary log file for the filelog plugin to watch, avoiding kmsg on non-Linux environments.
	tmpLogFile, err := os.CreateTemp("", "dmesg_watcher_init_test_*.log")
	if err != nil {
		t.Fatalf("failed to create the temp log file: %v", err)
	}
	tmpLogFile.Close()
	defer os.Remove(tmpLogFile.Name())

	checker := NewDmesgChecker()
	// Set the plugin to filelog before Init starts the watcher goroutine, to avoid the kmsg dependency.
	checker.watcher.config.Plugin = "filelog"
	checker.watcher.config.LogPath = tmpLogFile.Name()

	handler := &framework.Handler{DB: sqlDB}
	if err := checker.Init(handler, logr.Discard()); err != nil {
		t.Fatalf("Init() returned an unexpected error: %v", err)
	}
	defer checker.Close()

	// Verify the table field is assigned after table creation.
	if checker.table == nil {
		t.Error("checker.table should be non-nil after Init()")
	}

	// Verify the handler field is assigned correctly.
	if checker.handler != handler {
		t.Error("checker.handler should be the passed-in handler after Init()")
	}
}

// TestDmesgCheckerInit_InvalidDB verifies: when the database connection is closed (unusable),
// Init() returns a non-nil error instead of panicking.
func TestDmesgCheckerInit_InvalidDB(t *testing.T) {
	sqlDB, cleanupDB := createTempSQLiteDB(t)
	// Close and delete the database immediately, so subsequent Exec calls return errors.
	cleanupDB()

	checker := NewDmesgChecker()
	handler := &framework.Handler{DB: sqlDB}

	err := checker.Init(handler, logr.Discard())
	if err == nil {
		// If Init unexpectedly succeeds, shut down the background goroutine to prevent resource leaks.
		checker.Close()
		t.Error("Init() with a closed DB should return an error, but returned nil")
	}
}
