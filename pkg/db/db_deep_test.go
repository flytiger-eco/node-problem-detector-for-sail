// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

// db_deep_test.go tests DB.GetDevices() and DmesgTable.GetName().
//
// Helper functions createTempDB / newDiscardLogger / makeDeviceRow are defined in the same package's
// db_test.go; used directly here.

import (
	"testing"

	"github.com/go-logr/logr"
)

// ─────────────────────────────────────────────
// DB.GetDevices() tests
// ─────────────────────────────────────────────

// TestGetDevices_EmptyDB verifies: calling DB.GetDevices() on an empty database returns no error,
// And the current stub implementation returns a nil map.
func TestGetDevices_EmptyDB(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	dbWrapper := &DB{DB: dbConn}
	deviceMap, err := dbWrapper.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned an unexpected error: %v", err)
	}
	// The current implementation is a stub; expect a nil map.
	if deviceMap != nil {
		t.Errorf("GetDevices() should return a nil map, got: %v", deviceMap)
	}
}

// TestGetDevices_WithData calls DB.GetDevices() after writing device rows to the device_v2 table,
// Verify the method returns no error. The current stub implementation does not actually query the database and always returns nil, nil.
func TestGetDevices_WithData(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	deviceTableLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(deviceTableLogger, dbConn)
	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create the device table: %v", err)
	}

	// Insert a test device record.
	insertTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin tx: %v", err)
	}
	testDeviceRow := makeDeviceRow("ppu", "0", "PPU-uuid-deep-001", "SN-deep-001", "00:1e.0")
	if err := deviceTable.Insert(insertTx, testDeviceRow); err != nil {
		insertTx.Rollback()
		t.Fatalf("failed to insert the device row: %v", err)
	}
	if err := insertTx.Commit(); err != nil {
		t.Fatalf("failed to commit tx: %v", err)
	}

	dbWrapper := &DB{DB: dbConn}
	deviceMap, err := dbWrapper.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned an unexpected error: %v", err)
	}
	// The stub implementation always returns nil; if a real implementation replaces it, extend assertions here.
	_ = deviceMap
}

// ─────────────────────────────────────────────
// DmesgTable.GetName() tests
// ─────────────────────────────────────────────

// TestDmesgTableGetName verifies DmesgTable.GetName() returns the table name passed at construction.
func TestDmesgTableGetName(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	const expectedTableName = "dmesg_deep_run_test_table"
	dmesgTable := NewDmesgTable(dbConn, logr.Discard(), expectedTableName, 3600, 100)

	gotName := dmesgTable.GetName()
	if gotName != expectedTableName {
		t.Errorf("DmesgTable.GetName() = %q, expected %q", gotName, expectedTableName)
	}
}

// TestDmesgTableGetName_DifferentNames verifies GetName() returns correctly under different table name configurations.
func TestDmesgTableGetName_DifferentNames(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	tableNameCases := []string{
		"dmesg",
		"dmesg_v2",
		"my_custom_dmesg_table",
	}

	for _, tableName := range tableNameCases {
		dmesgTableInstance := NewDmesgTable(dbConn, logr.Discard(), tableName, 7200, 500)
		gotTableName := dmesgTableInstance.GetName()
		if gotTableName != tableName {
			t.Errorf("table %q: GetName() = %q, expected %q", tableName, gotTableName, tableName)
		}
	}
}
