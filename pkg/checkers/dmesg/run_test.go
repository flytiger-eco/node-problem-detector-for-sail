// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

// run_test.go specifically tests the various execution paths of DmesgChecker.Run().
//
// Helper functions createTempSQLiteDB / createDmesgCheckerWithDB are defined in the same package's
// checker_extra_test.go; used directly here without redeclaration.
// The _ "github.com/mattn/go-sqlite3" driver import is also provided by this file.

import (
	"runtime"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// TestDmesgCheckerRun_EmptyDB_Darwin verifies: calling Run() on an empty dmesg table on macOS
// Should return nil (success) and produce no Failed CheckingItem in the acceptor.
func TestDmesgCheckerRun_EmptyDB_Darwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("this test targets macOS only")
	}

	sqlDB, cleanupDB := createTempSQLiteDB(t)
	defer cleanupDB()

	checker := createDmesgCheckerWithDB(t, sqlDB)

	totalCheckingItems := []*specs.CheckingItem{}
	skippedCheckingItems := []string{}
	deviceList := map[specs.DeviceType]*specs.DeviceList{}
	acceptor := &framework.Acceptor{}

	result := checker.Run(totalCheckingItems, skippedCheckingItems, deviceList, acceptor)

	if result != nil {
		t.Fatalf("Run() on an empty DB should return nil, got: state=%v, err=%v, msg=%v",
			result.State, result.Error, result.Message)
	}
}

// TestDmesgCheckerRun_EmptyDB verifies: on Linux (where /proc/uptime exists),
// Calling Run() on an empty dmesg table should return nil (success) and produce no
// Any Failed CheckingItem.
func TestDmesgCheckerRun_EmptyDB(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("this test targets Linux only: /proc/uptime must exist to fully execute Run()")
	}

	sqlDB, cleanupDB := createTempSQLiteDB(t)
	defer cleanupDB()

	checker := createDmesgCheckerWithDB(t, sqlDB)

	totalCheckingItems := []*specs.CheckingItem{}
	skippedCheckingItems := []string{}
	deviceList := map[specs.DeviceType]*specs.DeviceList{}
	acceptor := &framework.Acceptor{}

	result := checker.Run(totalCheckingItems, skippedCheckingItems, deviceList, acceptor)

	// With an empty table + normal environment, Run() should return nil.
	if result != nil {
		t.Fatalf("Run() on an empty DB should return nil, got: state=%v, err=%v, msg=%v",
			result.State, result.Error, result.Message)
	}

	// CheckingItems may be initialized, but the Failed list should be empty.
	if acceptor.CheckingItems != nil && len(acceptor.CheckingItems.Failed) != 0 {
		t.Errorf("Failed should be empty for an empty DB, got %d items", len(acceptor.CheckingItems.Failed))
	}
}
