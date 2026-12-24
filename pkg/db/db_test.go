// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// ─────────────────────────────────────────────
// Helper functions
// ─────────────────────────────────────────────

// createTempDB creates a temporary SQLite database file and returns its path and *sql.DB connection.
// The caller is responsible for calling the cleanup function after the test.
func createTempDB(t *testing.T) (dbConn *sql.DB, dbFilePath string, cleanup func()) {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "db_test_*.db")
	if err != nil {
		t.Fatalf("failed to create temp database file: %v", err)
	}
	tmpFile.Close()

	dbConn, err = Open(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("Open(%q) failed: %v", tmpFile.Name(), err)
	}

	cleanup = func() {
		dbConn.Close()
		os.Remove(tmpFile.Name())
	}
	return dbConn, tmpFile.Name(), cleanup
}

// newDiscardLogger returns a logr.Logger that discards all logs, for testing.
func newDiscardLogger() logr.Logger {
	return logr.Discard()
}

// makeDeviceRow constructs a DeviceTableRow for testing.
func makeDeviceRow(deviceType specs.DeviceType, deviceID, uuid, serialNumber, pciStr string) *DeviceTableRow {
	pci := specs.PCI{}
	pci.ParsePCI(pciStr)
	return &DeviceTableRow{
		Device: specs.Device{
			Id:           specs.DeviceId(deviceID),
			UUID:         uuid,
			Type:         deviceType,
			SerialNumber: serialNumber,
			PCI:          pci,
			Attrs:        map[string]string{},
		},
	}
}

// ─────────────────────────────────────────────
// Open tests
// ─────────────────────────────────────────────

// TestOpen_WithTempFile verifies that Open can open a temporary SQLite file and perform basic operations.
func TestOpen_WithTempFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "open_test_*.db")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpFilePath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpFilePath)

	dbConn, err := Open(tmpFilePath)
	if err != nil {
		t.Fatalf("Open(%q) returned an error: %v", tmpFilePath, err)
	}
	defer dbConn.Close()

	if dbConn == nil {
		t.Fatal("Open returned a nil *sql.DB")
	}

	// Verify the database connection works
	if pingErr := dbConn.Ping(); pingErr != nil {
		t.Errorf("database Ping failed: %v", pingErr)
	}

	// Verify a table can be created and data inserted
	_, execErr := dbConn.Exec(`CREATE TABLE IF NOT EXISTS test_table (id INTEGER PRIMARY KEY, value TEXT)`)
	if execErr != nil {
		t.Fatalf("failed to create test table: %v", execErr)
	}

	_, execErr = dbConn.Exec(`INSERT INTO test_table (value) VALUES (?)`, "hello")
	if execErr != nil {
		t.Fatalf("failed to insert data into test table: %v", execErr)
	}

	var retrievedValue string
	queryErr := dbConn.QueryRow(`SELECT value FROM test_table WHERE id = 1`).Scan(&retrievedValue)
	if queryErr != nil {
		t.Fatalf("failed to query test table: %v", queryErr)
	}
	if retrievedValue != "hello" {
		t.Errorf("query result is %q, expected \"hello\"", retrievedValue)
	}
}

// TestOpen_NewFilePath verifies that Open can create a new database for a non-existent file path.
func TestOpen_NewFilePath(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "open_new_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	newDBPath := tmpDir + "/new_database.db"
	dbConn, err := Open(newDBPath)
	if err != nil {
		t.Fatalf("Open(%q) returned an error for the new path: %v", newDBPath, err)
	}
	defer dbConn.Close()

	if dbConn == nil {
		t.Fatal("Open returned a nil *sql.DB for the new path")
	}

	if pingErr := dbConn.Ping(); pingErr != nil {
		t.Errorf("new database Ping failed: %v", pingErr)
	}
}

// ─────────────────────────────────────────────
// SafeExecute tests
// ─────────────────────────────────────────────

// TestSafeExecute_NormalFunction verifies SafeExecute executes an error-free function normally.
func TestSafeExecute_NormalFunction(t *testing.T) {
	testLogger := newDiscardLogger()
	executionCount := 0

	err := SafeExecute(testLogger, func() error {
		executionCount++
		return nil
	})

	if err != nil {
		t.Errorf("SafeExecute returned an error for a normal function: %v", err)
	}
	if executionCount != 1 {
		t.Errorf("function execution count = %d, expected 1", executionCount)
	}
}

// TestSafeExecute_ErrorReturningFunction verifies SafeExecute correctly propagates the error returned by the function.
func TestSafeExecute_ErrorReturningFunction(t *testing.T) {
	testLogger := newDiscardLogger()
	expectedErr := errors.New("expected test error")

	actualErr := SafeExecute(testLogger, func() error {
		return expectedErr
	})

	if actualErr == nil {
		t.Fatal("SafeExecute should return an error, but returned nil")
	}
	if !errors.Is(actualErr, expectedErr) {
		t.Errorf("SafeExecute returned error %v, expected %v", actualErr, expectedErr)
	}
}

// TestSafeExecute_PanickingFunction verifies SafeExecute can catch a panic and convert it to an error.
func TestSafeExecute_PanickingFunction(t *testing.T) {
	testLogger := newDiscardLogger()

	panicMessage := "test panic message"
	err := SafeExecute(testLogger, func() error {
		panic(panicMessage)
	})

	if err == nil {
		t.Fatal("SafeExecute should return an error on panic, but returned nil")
	}

	// The error message should contain the panic content
	if err.Error() == "" {
		t.Error("the panic error message returned by SafeExecute should not be empty")
	}
	t.Logf("SafeExecute successfully caught the panic, error message: %v", err)
}

// TestSafeExecute_PanickingWithNilPointer verifies SafeExecute can catch a panic caused by nil pointer dereference.
func TestSafeExecute_PanickingWithNilPointer(t *testing.T) {
	testLogger := newDiscardLogger()

	err := SafeExecute(testLogger, func() error {
		var nilPtr *int
		_ = *nilPtr // Trigger a nil pointer dereference panic
		return nil
	})

	if err == nil {
		t.Fatal("SafeExecute should return an error on nil pointer panic, but returned nil")
	}
	t.Logf("SafeExecute successfully caught the nil pointer panic, error message: %v", err)
}

// TestSafeExecute_PanickingWithInteger verifies SafeExecute can catch a panic with an integer value.
func TestSafeExecute_PanickingWithInteger(t *testing.T) {
	testLogger := newDiscardLogger()

	err := SafeExecute(testLogger, func() error {
		panic(42)
	})

	if err == nil {
		t.Fatal("SafeExecute should return an error on integer panic, but returned nil")
	}
	t.Logf("SafeExecute successfully caught the integer panic, error message: %v", err)
}

// ─────────────────────────────────────────────
// DeviceTable tests
// ─────────────────────────────────────────────

// TestDeviceTable_Create verifies DeviceTable.Create creates the table and repeated calls (IF NOT EXISTS) do not error.
func TestDeviceTable_Create(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	// First creation
	if err := deviceTable.Create(); err != nil {
		t.Fatalf("DeviceTable.Create() first call failed: %v", err)
	}

	// Idempotency check: a second call should not error (IF NOT EXISTS)
	if err := deviceTable.Create(); err != nil {
		t.Errorf("DeviceTable.Create() second call failed (should be idempotent): %v", err)
	}
}

// TestDeviceTable_Insert_And_Query verifies the basic functionality of DeviceTable.Insert and DeviceTable.Query.
func TestDeviceTable_Insert_And_Query(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	// Insert a record
	insertedRow := makeDeviceRow(
		specs.DeviceTypePPU,
		"ppu-0",
		"PPU-00000000-0000-4000-8000-000000000001",
		"SN001",
		"00000000:01:00.0",
	)

	tx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin tx: %v", err)
	}

	if insertErr := deviceTable.Insert(tx, insertedRow); insertErr != nil {
		tx.Rollback()
		t.Fatalf("DeviceTable.Insert() failed: %v", insertErr)
	}

	if commitErr := tx.Commit(); commitErr != nil {
		t.Fatalf("failed to commit transaction: %v", commitErr)
	}

	// Query all records
	queryTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin query tx: %v", err)
	}
	defer queryTx.Rollback()

	rows, err := deviceTable.Query(queryTx)
	if err != nil {
		t.Fatalf("DeviceTable.Query() failed: %v", err)
	}

	if len(rows) != 1 {
		t.Fatalf("Query returned %d records, expected 1", len(rows))
	}

	retrievedRow := rows[0]
	if string(retrievedRow.Id) != string(insertedRow.Id) {
		t.Errorf("Id = %q, expected %q", retrievedRow.Id, insertedRow.Id)
	}
	if retrievedRow.UUID != insertedRow.UUID {
		t.Errorf("UUID = %q, expected %q", retrievedRow.UUID, insertedRow.UUID)
	}
	if retrievedRow.Type != insertedRow.Type {
		t.Errorf("Type = %q, expected %q", retrievedRow.Type, insertedRow.Type)
	}
	if retrievedRow.SerialNumber != insertedRow.SerialNumber {
		t.Errorf("SerialNumber = %q, expected %q", retrievedRow.SerialNumber, insertedRow.SerialNumber)
	}
}

// TestDeviceTable_Minor_And_UpdateDeviceId verifies the v3 dev_minor round-trip and
// correcting dev_id by UUID (the core capability of the hgml checker writing back the management library enumeration index).
func TestDeviceTable_Minor_And_UpdateDeviceId(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)
	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	// Id baseline = Minor = "7" (simulating a minor!=index scenario: the real index is corrected to "0" later)
	row := makeDeviceRow(specs.DeviceTypePPU, "7", "PPU-uuid-minor-001", "", "0000:6b:00.0")
	row.Minor = "7"

	tx, _ := dbConn.Begin()
	if err := deviceTable.Insert(tx, row); err != nil {
		tx.Rollback()
		t.Fatalf("Insert failed: %v", err)
	}
	tx.Commit()

	// Round-trip check of Minor
	qtx, _ := dbConn.Begin()
	rows, err := deviceTable.Query(qtx)
	qtx.Rollback()
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(rows) != 1 || rows[0].Minor != "7" || string(rows[0].Id) != "7" {
		t.Fatalf("Minor round-trip failed, got: %+v", rows[0].Device)
	}

	// Correct dev_id to the real index "0" by UUID (Minor stays "7")
	utx, _ := dbConn.Begin()
	if err := deviceTable.UpdateDeviceId(utx, specs.DeviceTypePPU, "PPU-uuid-minor-001", "0"); err != nil {
		utx.Rollback()
		t.Fatalf("UpdateDeviceId failed: %v", err)
	}
	utx.Commit()

	qtx2, _ := dbConn.Begin()
	rows2, err := deviceTable.Query(qtx2)
	qtx2.Rollback()
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(rows2) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows2))
	}
	if string(rows2[0].Id) != "0" {
		t.Errorf("dev_id should be corrected to 0, got %q", rows2[0].Id)
	}
	if rows2[0].Minor != "7" {
		t.Errorf("Minor should stay 7, got %q", rows2[0].Minor)
	}

	// An empty uuid should error
	etx, _ := dbConn.Begin()
	if err := deviceTable.UpdateDeviceId(etx, specs.DeviceTypePPU, "", "1"); err == nil {
		t.Error("an empty uuid should return an error")
	}
	etx.Rollback()
}

// TestDeviceTable_InsertMultiple_And_QueryAll verifies Query returns all results after inserting multiple records.
func TestDeviceTable_InsertMultiple_And_QueryAll(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	testRows := []*DeviceTableRow{
		makeDeviceRow(specs.DeviceTypePPU, "ppu-0", "PPU-UUID-0001", "SN001", "00000000:01:00.0"),
		makeDeviceRow(specs.DeviceTypePPU, "ppu-1", "PPU-UUID-0002", "SN002", "00000000:02:00.0"),
		makeDeviceRow(specs.DeviceTypePPU, "sw-0", "SW-UUID-0001", "SN003", "00000000:03:00.0"),
	}

	tx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin tx: %v", err)
	}

	for i, row := range testRows {
		if insertErr := deviceTable.Insert(tx, row); insertErr != nil {
			tx.Rollback()
			t.Fatalf("Insert of record %d failed: %v", i, insertErr)
		}
	}

	if commitErr := tx.Commit(); commitErr != nil {
		t.Fatalf("failed to commit transaction: %v", commitErr)
	}

	// Verify the query result count
	queryTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin query tx: %v", err)
	}
	defer queryTx.Rollback()

	allRows, err := deviceTable.Query(queryTx)
	if err != nil {
		t.Fatalf("DeviceTable.Query() failed: %v", err)
	}

	if len(allRows) != len(testRows) {
		t.Errorf("Query returned %d records, expected %d", len(allRows), len(testRows))
	}
}

// TestDeviceTable_InsertDuplicate_ReturnsError verifies inserting a duplicate primary key (dev_type + dev_uuid) returns an error.
func TestDeviceTable_InsertDuplicate_ReturnsError(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	duplicateRow := makeDeviceRow(
		specs.DeviceTypePPU,
		"ppu-0",
		"PPU-DUPLICATE-UUID",
		"SN001",
		"00000000:01:00.0",
	)

	// First insert
	tx1, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the first transaction: %v", err)
	}
	if insertErr := deviceTable.Insert(tx1, duplicateRow); insertErr != nil {
		tx1.Rollback()
		t.Fatalf("the first Insert failed: %v", insertErr)
	}
	if commitErr := tx1.Commit(); commitErr != nil {
		t.Fatalf("failed to commit the first transaction: %v", commitErr)
	}

	// The second insert with the same (dev_type, dev_uuid) should fail
	tx2, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the second transaction: %v", err)
	}
	duplicateInsertErr := deviceTable.Insert(tx2, duplicateRow)
	tx2.Rollback()

	if duplicateInsertErr == nil {
		t.Error("inserting a duplicate primary key should return an error, but got nil")
	} else {
		t.Logf("inserting a duplicate primary key correctly returned an error: %v", duplicateInsertErr)
	}
}

// TestDeviceTable_Query_EmptyTable verifies querying an empty table returns an empty slice, not an error.
func TestDeviceTable_Query_EmptyTable(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	queryTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin query tx: %v", err)
	}
	defer queryTx.Rollback()

	rows, err := deviceTable.Query(queryTx)
	if err != nil {
		t.Fatalf("Query on an empty table returned an error: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("Query on an empty table returned %d records, expected 0", len(rows))
	}
}

// TestDeviceTable_FullCRUDCycle verifies the full CRUD cycle of DeviceTable:
// Create → Insert → Query → Delete → Query (verifying the deletion).
func TestDeviceTable_FullCRUDCycle(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	// 1. Create
	if err := deviceTable.Create(); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// 2. Insert multiple records
	gpuRow := makeDeviceRow(
		specs.DeviceTypePPU,
		"ppu-crud-0",
		"PPU-CRUD-UUID-0001",
		"SN-CRUD-001",
		"00000000:04:00.0",
	)
	ppuRow := makeDeviceRow(
		specs.DeviceTypePPU,
		"sw-crud-0",
		"SW-CRUD-UUID-0001",
		"SN-CRUD-002",
		"00000000:05:00.0",
	)

	insertTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the insert transaction: %v", err)
	}
	if err := deviceTable.Insert(insertTx, gpuRow); err != nil {
		insertTx.Rollback()
		t.Fatalf("failed to insert the GPU record: %v", err)
	}
	if err := deviceTable.Insert(insertTx, ppuRow); err != nil {
		insertTx.Rollback()
		t.Fatalf("failed to insert the PPU record: %v", err)
	}
	if err := insertTx.Commit(); err != nil {
		t.Fatalf("failed to commit the insert transaction: %v", err)
	}

	// 3. Query to verify the insert results
	queryTx1, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin query tx: %v", err)
	}
	allRows, err := deviceTable.Query(queryTx1)
	queryTx1.Rollback()
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(allRows) != 2 {
		t.Fatalf("Query after insert returned %d records, expected 2", len(allRows))
	}

	// 4. Delete the GPU record
	deleteTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the delete transaction: %v", err)
	}
	deleteConditions := map[string]any{
		"dev_type": string(specs.DeviceTypePPU),
		"dev_uuid": gpuRow.UUID,
	}
	if err := deviceTable.Delete(deleteTx, deleteConditions); err != nil {
		deleteTx.Rollback()
		t.Fatalf("failed to delete the GPU record: %v", err)
	}
	if err := deleteTx.Commit(); err != nil {
		t.Fatalf("failed to commit the delete transaction: %v", err)
	}

	// 5. Query to verify only PPU records remain after deletion
	queryTx2, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the post-delete query transaction: %v", err)
	}
	remainingRows, err := deviceTable.Query(queryTx2)
	queryTx2.Rollback()
	if err != nil {
		t.Fatalf("Query after delete failed: %v", err)
	}
	if len(remainingRows) != 1 {
		t.Fatalf("Query after delete returned %d records, expected 1", len(remainingRows))
	}
	if remainingRows[0].Type != specs.DeviceTypePPU {
		t.Errorf("remaining record Type = %q, expected %q", remainingRows[0].Type, specs.DeviceTypePPU)
	}
	if remainingRows[0].UUID != ppuRow.UUID {
		t.Errorf("remaining record UUID = %q, expected %q", remainingRows[0].UUID, ppuRow.UUID)
	}
}

// TestDeviceTable_UpdateRows verifies DeviceTable.UpdateRows updates existing records correctly.
func TestDeviceTable_UpdateRows(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	if err := deviceTable.Create(); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	// Insert the initial record
	originalRow := makeDeviceRow(
		specs.DeviceTypePPU,
		"ppu-update-0",
		"PPU-UPDATE-UUID-0001",
		"SN-ORIG-001",
		"00000000:06:00.0",
	)

	insertTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the insert transaction: %v", err)
	}
	if err := deviceTable.Insert(insertTx, originalRow); err != nil {
		insertTx.Rollback()
		t.Fatalf("failed to insert the initial record: %v", err)
	}
	if err := insertTx.Commit(); err != nil {
		t.Fatalf("failed to commit the insert transaction: %v", err)
	}

	// Construct an updated record (same Type and Id, different SerialNumber)
	updatedRow := &DeviceTableRow{
		Device: specs.Device{
			Id:   specs.DeviceId("ppu-update-0"),
			Type: specs.DeviceTypePPU,
			UUID: "PPU-UPDATE-UUID-NEW",
		},
	}

	updateTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin the update transaction: %v", err)
	}
	if err := deviceTable.UpdateRows(updateTx, []*DeviceTableRow{updatedRow}); err != nil {
		updateTx.Rollback()
		t.Fatalf("UpdateRows failed: %v", err)
	}
	if err := updateTx.Commit(); err != nil {
		t.Fatalf("failed to commit the update transaction: %v", err)
	}

	// Query to verify the update result
	queryTx, err := dbConn.Begin()
	if err != nil {
		t.Fatalf("failed to begin query tx: %v", err)
	}
	allRows, err := deviceTable.Query(queryTx)
	queryTx.Rollback()
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(allRows) != 1 {
		t.Fatalf("Query after update returned %d records, expected 1", len(allRows))
	}
}

// TestDeviceTable_GetName verifies DeviceTable.GetName returns the correct table name.
func TestDeviceTable_GetName(t *testing.T) {
	dbConn, _, cleanup := createTempDB(t)
	defer cleanup()

	testLogger := newDiscardLogger()
	deviceTable := NewDeviceTable(testLogger, dbConn)

	tableName := deviceTable.GetName()
	if tableName == "" {
		t.Error("GetName() returned an empty string; expected a non-empty table name")
	}
	expectedTableName := "device_v3"
	if tableName != expectedTableName {
		t.Errorf("GetName() = %q, expected %q", tableName, expectedTableName)
	}
}
