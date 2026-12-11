// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/go-logr/logr"
)

func openDB2(t *testing.T) *sql.DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "b2.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

// TestDmesgUpdateRows_InsertError covers the insert-failure error-logging branch (303) in UpdateRows.
func TestDmesgUpdateRows_InsertError(t *testing.T) {
	d := openDB2(t)
	tbl := NewDmesgTable(d, logr.Discard(), "dm_ie", 3600, 100)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	// Stub insert to return an error → the empty table takes the insert branch and logs the error
	p := gomonkey.ApplyPrivateMethod(reflect.TypeOf(tbl), "insert",
		func(_ *DmesgTable, _ *sql.Tx, _ *DmesgTableRow) error { return errors.New("insert boom") })
	defer p.Reset()

	tx, _ := d.Begin()
	_ = tbl.UpdateRows(tx, []*DmesgTableRow{{Type: "xid", ErrorCode: "1", DevPciId: "a", Timestamp: 1}})
	_ = tx.Commit()
}

// TestDmesgUpdateRows_UpdateError covers the update-failure error-logging branch (335) in UpdateRows.
func TestDmesgUpdateRows_UpdateError(t *testing.T) {
	d := openDB2(t)
	tbl := NewDmesgTable(d, logr.Discard(), "dm_ue", 3600, 100)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	// Preset an old row
	tx, _ := d.Begin()
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "1", DevPciId: "a", Timestamp: 100})
	_ = tx.Commit()

	p := gomonkey.ApplyPrivateMethod(reflect.TypeOf(tbl), "update",
		func(_ *DmesgTable, _ *sql.Tx, _ map[string]any, _ map[string]any) error {
			return errors.New("update boom")
		})
	defer p.Reset()

	tx2, _ := d.Begin()
	// A larger new timestamp → enters the update branch (stubbed to error)
	_ = tbl.UpdateRows(tx2, []*DmesgTableRow{{Type: "xid", ErrorCode: "1", DevPciId: "a", Timestamp: 200}})
	_ = tx2.Commit()
}

// TestDmesgGetRows_DeleteError covers the delete-failure error-logging branches (377/397) in GetRows.
func TestDmesgGetRows_DeleteError(t *testing.T) {
	d := openDB2(t)
	tbl := NewDmesgTable(d, logr.Discard(), "dm_de", 1, 1) // expired=1, maxRows=1
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "C", DevPciId: "c", Timestamp: 100001})
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "A", DevPciId: "a", Timestamp: 100000})
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "B", DevPciId: "b", Timestamp: 99000})
	_ = tx.Commit()

	p := gomonkey.ApplyPrivateMethod(reflect.TypeOf(tbl), "delete",
		func(_ *DmesgTable, _ *sql.Tx, _ map[string]any) error { return errors.New("delete boom") })
	defer p.Reset()

	tx2, _ := d.Begin()
	// now=100002: A expired (delete-failure branch 377); B beyond maxRows (delete-failure branch 397)
	_, _ = tbl.GetRows(tx2, 100002)
	_ = tx2.Commit()
}

// TestDeviceTable_Delete_Error covers the Exec error branch (243) of device_table Delete.
func TestDeviceTable_Delete_Error(t *testing.T) {
	d := openDB2(t)
	tbl := NewDeviceTable(logr.Discard(), d)
	// Without creating the table → Delete Exec fails
	tx, _ := d.Begin()
	defer tx.Rollback()
	if err := tbl.Delete(tx, map[string]any{"dev_type": "gpu"}); err == nil {
		t.Fatal("Delete should error when the table is missing")
	}
}
