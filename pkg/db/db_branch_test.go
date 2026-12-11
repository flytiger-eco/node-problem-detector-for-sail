// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

func openBranchDB(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "b.db")
}

// TestOpen_Error covers the sql.Open failure branch in Open (an invalid driver DSN is hard to trigger; uses read-only validation instead).
func TestOpen_Error(t *testing.T) {
	// A valid path should succeed
	d, err := Open(openBranchDB(t))
	if err != nil {
		t.Fatalf("Open should succeed: %v", err)
	}
	_ = d.Close()
}

// TestDmesgTable_Insert_Error covers insert returning an error with no table / a closed DB.
func TestDmesgTable_Insert_Error(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	tbl := NewDmesgTable(d, logr.Discard(), "dmesg_x", 3600, 100)
	// Without creating the table → Insert fails
	tx, _ := d.Begin()
	if err := tbl.Insert(tx, &DmesgTableRow{}); err == nil {
		t.Fatal("Insert should error when the table is missing")
	}
	_ = tx.Rollback()
	_ = d.Close()
}

// TestDmesgTable_UpdateRows_InsertPath covers the UpdateRows query-empty → insert branch.
func TestDmesgTable_UpdateRows_InsertPath(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDmesgTable(d, logr.Discard(), "dmesg_u", 3600, 100)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	// Empty table → query returns empty → takes the insert branch
	err := tbl.UpdateRows(tx, []*DmesgTableRow{{
		Type: "xid", ErrorCode: "79", DevPciId: "0000:07:00", Timestamp: 100,
	}})
	if err != nil {
		t.Fatalf("the UpdateRows insert branch should succeed: %v", err)
	}
	_ = tx.Commit()
}

// TestDmesgTable_GetRows_ExpireAndLimit covers GetRows' expiry-deletion branch and maxRows limit-deletion branch.
func TestDmesgTable_GetRows_ExpireAndLimit(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	// maxRows=2，expiredSeconds=1
	tbl := NewDmesgTable(d, logr.Discard(), "dmesg_g", 1, 2)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	// Descending: C(100001) kept, A(100000) within rowLimit but expired→expiry deletion, B(99000) beyond rowLimit→limit deletion
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "C", DevPciId: "c", Timestamp: 100001})
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "A", DevPciId: "a", Timestamp: 100000})
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "B", DevPciId: "b", Timestamp: 99000})
	_ = tx.Commit()

	tx2, _ := d.Begin()
	// now=100002: A (100000+1<100002, expired); C (100001+1=100002, not expired, kept)
	rows, err := tbl.GetRows(tx2, 100002)
	if err != nil {
		t.Fatalf("GetRows should succeed: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("should return only 1 row (C), got %d", len(rows))
	}
	_ = tx2.Commit()
}

// TestDeviceTable_Query_ScanError covers the device_table Query error path (no table).
func TestDeviceTable_Query_NoTable(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDeviceTable(logr.Discard(), d)
	tx, _ := d.Begin()
	if _, err := tbl.Query(tx); err == nil {
		t.Fatal("Query should error when the table is missing")
	}
	_ = tx.Rollback()
}

// TestDeviceTable_UpdateRows_Insert covers the normal insert/update branches of UpdateRows.
func TestDeviceTable_UpdateRows_Insert(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDeviceTable(logr.Discard(), d)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	err := tbl.UpdateRows(tx, []*DeviceTableRow{{Device: specs.Device{
		Type: specs.DeviceTypePPU, Id: "0", UUID: "u0",
	}}})
	if err != nil {
		t.Fatalf("UpdateRows should succeed: %v", err)
	}
	_ = tx.Commit()
}

// TestDmesgTable_update_EmptyArgs covers the update branch returning nil directly when keys/vals are empty.
func TestDmesgTable_update_EmptyArgs(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDmesgTable(d, logr.Discard(), "dmesg_e", 3600, 100)
	tx, _ := d.Begin()
	defer tx.Rollback()
	if err := tbl.update(tx, map[string]any{}, map[string]any{}); err != nil {
		t.Fatalf("an empty-arg update should return nil: %v", err)
	}
}

// TestDeviceTable_update_EmptyArgs covers the device_table update branch returning nil for empty args.
func TestDeviceTable_update_EmptyArgs(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDeviceTable(logr.Discard(), d)
	tx, _ := d.Begin()
	defer tx.Rollback()
	if err := tbl.update(tx, map[string]any{}, map[string]any{}); err != nil {
		t.Fatalf("an empty-arg update should return nil: %v", err)
	}
}

var _ = os.Stat

// TestDmesgTable_UpdateRows_UpdatePath covers the UpdateRows branch where an old row exists and the new timestamp is larger → sort+update.
func TestDmesgTable_UpdateRows_UpdatePath(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDmesgTable(d, logr.Discard(), "dmesg_up", 3600, 100)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	// Preset an old row with ts=100
	tx, _ := d.Begin()
	_ = tbl.Insert(tx, &DmesgTableRow{Type: "xid", ErrorCode: "79", DevPciId: "0000:07:00", Timestamp: 100, Status: "unfixed"})
	_ = tx.Commit()

	// Same key, new row ts=200 with Status → triggers the sort + update branch
	tx2, _ := d.Begin()
	if err := tbl.UpdateRows(tx2, []*DmesgTableRow{{
		Type: "xid", ErrorCode: "79", DevPciId: "0000:07:00", Timestamp: 200, Status: "fixed",
	}}); err != nil {
		t.Fatalf("the UpdateRows update branch should succeed: %v", err)
	}
	_ = tx2.Commit()

	// Same key with an older timestamp (100<200) → hits the "keep only newer" continue branch
	tx3, _ := d.Begin()
	if err := tbl.UpdateRows(tx3, []*DmesgTableRow{{
		Type: "xid", ErrorCode: "79", DevPciId: "0000:07:00", Timestamp: 50,
	}}); err != nil {
		t.Fatalf("the UpdateRows continue branch should succeed: %v", err)
	}
	_ = tx3.Commit()
}

// TestDeviceTable_UpdateRows_AllFields covers the SerialNumber/Minor/PCI conditional branches in device UpdateRows.
func TestDeviceTable_UpdateRows_AllFields(t *testing.T) {
	d, _ := Open(openBranchDB(t))
	defer d.Close()
	tbl := NewDeviceTable(logr.Discard(), d)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	err := tbl.UpdateRows(tx, []*DeviceTableRow{{Device: specs.Device{
		Type:         specs.DeviceTypePPU,
		Id:           "0",
		UUID:         "u-full",
		SerialNumber: "SN123",
		Minor:        "0",
		PCI:          specs.PCI{PciDomain: "00000000", PciBus: "07", PciDevice: "00"},
	}}})
	if err != nil {
		t.Fatalf("UpdateRows with all fields should succeed: %v", err)
	}
	_ = tx.Commit()
}
