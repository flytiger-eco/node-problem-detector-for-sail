// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
)

// openTmpDB opens a temporary sqlite DB, returning the db and a cleanup function
func openTmpDB(t *testing.T) *sql.DB {
	t.Helper()
	f := filepath.Join(t.TempDir(), "e.db")
	db, err := sql.Open("sqlite3", f)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// Trigger actual file creation
	if _, err := db.Exec("SELECT 1"); err != nil {
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(func() { db.Close(); os.Remove(f) })
	return db
}

// --- DeviceTable error branch ---

func TestDeviceTable_Create_Error_ClosedDB(t *testing.T) {
	db := openTmpDB(t)
	db.Close() // Exec must fail after close
	tbl := NewDeviceTable(logr.Discard(), db)
	if err := tbl.Create(); err == nil {
		t.Fatal("Create on a closed db should error")
	}
}

func TestDeviceTable_Query_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := NewDeviceTable(logr.Discard(), db)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tbl.Query(tx); err == nil {
		t.Fatal("Query should error when the table is missing")
	}
}

func TestDeviceTable_UpdateRows_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := NewDeviceTable(logr.Discard(), db)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows := []*DeviceTableRow{{Device: specs.Device{Type: specs.DeviceTypePPU, Id: "0", UUID: "u"}}}
	if err := tbl.UpdateRows(tx, rows); err == nil {
		t.Fatal("UpdateRows should error when the table is missing")
	}
}

func TestDeviceTable_UpdateDeviceId_Error(t *testing.T) {
	db := openTmpDB(t)
	tbl := NewDeviceTable(logr.Discard(), db)

	// An empty uuid errors directly
	tx, _ := db.Begin()
	if err := tbl.UpdateDeviceId(tx, specs.DeviceTypePPU, "", "1"); err == nil {
		tx.Rollback()
		t.Fatal("an empty uuid should error")
	}
	tx.Rollback()

	// exec errors when the table is missing
	tx2, _ := db.Begin()
	defer tx2.Rollback()
	if err := tbl.UpdateDeviceId(tx2, specs.DeviceTypePPU, "uuid-x", "1"); err == nil {
		t.Fatal("UpdateDeviceId should error when the table is missing")
	}
}

func TestDeviceTable_Insert_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := NewDeviceTable(logr.Discard(), db)
	tx, _ := db.Begin()
	defer tx.Rollback()
	row := &DeviceTableRow{Device: specs.Device{Type: specs.DeviceTypePPU, Id: "0", UUID: "u"}}
	if err := tbl.Insert(tx, row); err == nil {
		t.Fatal("Insert should error when the table is missing")
	}
}

// --- DmesgTable error branch ---

func newDmesgTbl(t *testing.T, db *sql.DB) *DmesgTable {
	t.Helper()
	return NewDmesgTable(db, logr.Discard(), "dmesg_test", 3600, 100)
}

func TestDmesgTable_Create_Error_ClosedDB(t *testing.T) {
	db := openTmpDB(t)
	db.Close()
	tbl := newDmesgTbl(t, db)
	if err := tbl.Create(); err == nil {
		t.Fatal("Create on a closed db should error")
	}
}

func TestDmesgTable_GetRows_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := newDmesgTbl(t, db)
	tx, _ := db.Begin()
	defer tx.Rollback()
	if _, err := tbl.GetRows(tx, 0); err == nil {
		t.Fatal("GetRows should error when the table is missing")
	}
}

func TestDmesgTable_query_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := newDmesgTbl(t, db)
	tx, _ := db.Begin()
	defer tx.Rollback()
	if _, err := tbl.query(tx, map[string]any{"dtype": "PpuXid"}); err == nil {
		t.Fatal("query should error when the table is missing")
	}
}

func TestDmesgTable_Insert_Error_MissingTable(t *testing.T) {
	db := openTmpDB(t)
	tbl := newDmesgTbl(t, db)
	tx, _ := db.Begin()
	defer tx.Rollback()
	row := &DmesgTableRow{Type: "PpuXid", ErrorCode: "1", DevPciId: "0000:00:00.0"}
	if err := tbl.Insert(tx, row); err == nil {
		t.Fatal("Insert should error when the table is missing")
	}
}
