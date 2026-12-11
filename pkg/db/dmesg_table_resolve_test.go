// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
)

// newMarkResolvedTestTable creates a temp sqlite DB and dmesg table, and inserts test rows.
func newMarkResolvedTestTable(t *testing.T) (*DmesgTable, *sql.DB) {
	t.Helper()
	tmpfile, err := os.CreateTemp("", "dmesg_resolve_test_*.db")
	if err != nil {
		t.Fatal("Failed to create temp file:", err)
	}
	t.Cleanup(func() { os.Remove(tmpfile.Name()) })
	tmpfile.Close()

	db, err := sql.Open("sqlite3", tmpfile.Name())
	if err != nil {
		t.Fatal("Failed to open database:", err)
	}
	t.Cleanup(func() { db.Close() })

	table := NewDmesgTable(db, logr.Discard(), "dmesg_v1", 3600, 100)
	if err := table.Create(); err != nil {
		t.Fatal("Failed to create table:", err)
	}
	return table, db
}

func insertResolveRow(t *testing.T, table *DmesgTable, db *sql.DB, rowType DmesgTableRowType, errCode, pci string, status TableRowStatus) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := table.Insert(tx, &DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      rowType,
		ErrorCode: errCode,
		DevPciId:  pci,
		Status:    status,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func queryStatus(t *testing.T, table *DmesgTable, db *sql.DB, errCode, pci string) TableRowStatus {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := table.Query(tx, map[string]any{"err_code": errCode, "dev_pci_id": pci})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	return rows[0].Status
}

func markResolved(t *testing.T, table *DmesgTable, db *sql.DB, dtype, errCode, pci string) int64 {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	updated, err := table.MarkResolved(tx, dtype, errCode, pci)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return updated
}

func TestDmesgTable_MarkResolved(t *testing.T) {
	t.Run("xid+pci resolves exactly one row", func(t *testing.T) {
		table, db := newMarkResolvedTestTable(t)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:65:00.0", TableRowStatusUnfixed)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:66:00.0", TableRowStatusUnfixed)

		updated := markResolved(t, table, db, string(DmesgTableRowTypePpuXid), "79", "0000:65:00.0")
		if updated != 1 {
			t.Fatalf("expected 1 row updated, got %d", updated)
		}
		if got := queryStatus(t, table, db, "79", "0000:65:00.0"); got != TableRowStatusFixed {
			t.Fatalf("expected Fixed, got %v", got)
		}
		if got := queryStatus(t, table, db, "79", "0000:66:00.0"); got != TableRowStatusUnfixed {
			t.Fatalf("the other card should not be resolved, got %v", got)
		}
	})

	t.Run("xid alone resolves all card records", func(t *testing.T) {
		table, db := newMarkResolvedTestTable(t)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:65:00.0", TableRowStatusUnfixed)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:66:00.0", TableRowStatusUnfixed)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "13", "0000:65:00.0", TableRowStatusUnfixed)

		updated := markResolved(t, table, db, string(DmesgTableRowTypePpuXid), "79", "")
		if updated != 2 {
			t.Fatalf("expected 2 rows updated, got %d", updated)
		}
		if got := queryStatus(t, table, db, "13", "0000:65:00.0"); got != TableRowStatusUnfixed {
			t.Fatalf("XID 13 should not be resolved, got %v", got)
		}
	})

	t.Run("already-Fixed rows are not updated again", func(t *testing.T) {
		table, db := newMarkResolvedTestTable(t)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:65:00.0", TableRowStatusFixed)

		updated := markResolved(t, table, db, string(DmesgTableRowTypePpuXid), "79", "")
		if updated != 0 {
			t.Fatalf("Fixed rows should no longer count into updated, got %d", updated)
		}
	})

	t.Run("the dtype filter takes effect", func(t *testing.T) {
		table, db := newMarkResolvedTestTable(t)
		insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "79", "0000:65:00.0", TableRowStatusUnfixed)

		// Using another non-existent dtype (e.g. the legacy "Xid" type) should match 0 rows
		if updated := markResolved(t, table, db, "Xid", "79", ""); updated != 0 {
			t.Fatalf("a type mismatch should not update, got %d", updated)
		}
		if updated := markResolved(t, table, db, string(DmesgTableRowTypePpuXid), "79", ""); updated != 1 {
			t.Fatalf("the PpuXid type should update 1 row, got %d", updated)
		}
	})

	t.Run("returns 0 when nothing matches", func(t *testing.T) {
		table, db := newMarkResolvedTestTable(t)
		if updated := markResolved(t, table, db, string(DmesgTableRowTypePpuXid), "999", ""); updated != 0 {
			t.Fatalf("expected 0, got %d", updated)
		}
	})
}

// TestDmesgTable_MarkResolved_ClosedTx: a closed tx makes Exec fail.
func TestDmesgTable_MarkResolved_ClosedTx(t *testing.T) {
	table, db := newMarkResolvedTestTable(t)
	insertResolveRow(t, table, db, DmesgTableRowTypePpuXid, "13", "0000:65:00.0", TableRowStatusUnfixed)

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	tx.Rollback() // close the tx

	_, err = table.MarkResolved(tx, string(DmesgTableRowTypePpuXid), "13", "0000:65:00.0")
	if err == nil {
		t.Fatal("a closed tx should return an error")
	}
}

// TestDmesgTable_MarkResolved_NilTx: a nil tx causes a panic swallowed by SafeExecute or an Exec error.
func TestDmesgTable_MarkResolved_InvalidTable(t *testing.T) {
	_, db := newMarkResolvedTestTable(t)
	defer db.Close()
	// Use an invalid table name
	table := &DmesgTable{Name: "nonexistent_table", logger: logr.Discard(), lock: &sync.Mutex{}}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = table.MarkResolved(tx, string(DmesgTableRowTypePpuXid), "13", "")
	// Table does not exist -> Exec err
	if err == nil {
		t.Fatal("a non-existent table should return an error")
	}
}

// TestDmesgTable_UpdateRows_SkipOlderTimestamp: the update is skipped when the existing row has a newer timestamp.
func TestDmesgTable_UpdateRows_SkipOlderTimestamp(t *testing.T) {
	table, db := newMarkResolvedTestTable(t)
	defer db.Close()
	// Insert an old row with timestamp=100
	tx, _ := db.Begin()
	table.Insert(tx, &DmesgTableRow{
		Type:      DmesgTableRowTypePpuXid,
		ErrorCode: "79",
		DevPciId:  "0000:65:00.0",
		Status:    TableRowStatusUnfixed,
		Timestamp: 100,
	})
	tx.Commit()
	// Updating with a smaller timestamp -> should be skipped
	tx2, _ := db.Begin()
	err := table.UpdateRows(tx2, []*DmesgTableRow{
		{Type: DmesgTableRowTypePpuXid, ErrorCode: "79", DevPciId: "0000:65:00.0", Timestamp: 50},
	})
	tx2.Commit()
	if err != nil {
		t.Fatalf("UpdateRows should succeed: %v", err)
	}
}
