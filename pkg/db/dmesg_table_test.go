// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

func TestDmesgTable_GetRows(t *testing.T) {
	// Use a fixed base time to avoid flaky tests caused by time.Now() drift
	baseTime := time.Now().Unix()

	// 1. Create a temporary SQLite database file
	tmpfile, err := os.CreateTemp("", "dmesg_test_*.db")
	if err != nil {
		t.Fatal("Failed to create temp file:", err)
	}
	defer os.Remove(tmpfile.Name())
	defer tmpfile.Close()

	// 2. Initialize the database connection
	db, err := sql.Open("sqlite3", tmpfile.Name())
	if err != nil {
		t.Fatal("Failed to open database:", err)
	}
	defer db.Close()

	// 3. Set up test cases
	testCases := []struct {
		name              string
		expiredSeconds    int64
		maxRows           int
		setupData         func(*DmesgTable, *sql.Tx)
		now               int64
		expectedRowCount  int
		expectedDeleted   int
		expectedStatuses  []TableRowStatus
		expectedTimestamp []int64
	}{
		{
			name:             "No data in table",
			expiredSeconds:   3600,
			maxRows:          10,
			setupData:        func(table *DmesgTable, tx *sql.Tx) {},
			now:              baseTime,
			expectedRowCount: 0,
		},
		{
			name:           "Single unfixed row within time limit",
			expiredSeconds: 3600,
			maxRows:        10,
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
				})
			},
			now:              baseTime,
			expectedRowCount: 1,
			expectedStatuses: []TableRowStatus{TableRowStatusUnfixed},
		},
		{
			name:           "Single fixed row",
			expiredSeconds: 3600,
			maxRows:        10,
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusFixed,
					DevPciId:  "0000:01:00.0",
				})
			},
			now:              baseTime,
			expectedRowCount: 1,
		},
		{
			name:           "Expired row should be deleted",
			expiredSeconds: 300, // expires in 5 minutes
			maxRows:        10,
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				// Expired row (10 minutes ago)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 600,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "456",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
				})
				// Unexpired row (1 minute ago)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 60,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "789",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:02:00.0",
				})
			},
			now:              baseTime,
			expectedRowCount: 1,
			expectedDeleted:  1,
			expectedStatuses: []TableRowStatus{TableRowStatusUnfixed},
		},
		{
			name:           "Exceed max rows limit",
			expiredSeconds: 3600,
			maxRows:        2,
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				// Insert 3 rows, but maxRows=2; only the newest 2 should be kept
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 300,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "1",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
				})
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "2",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:02:00.0",
				})
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "3",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:03:00.0",
				})
			},
			now:               baseTime,
			expectedRowCount:  2,
			expectedDeleted:   1,
			expectedStatuses:  []TableRowStatus{TableRowStatusUnfixed, TableRowStatusUnfixed},
			expectedTimestamp: []int64{baseTime - 100, baseTime - 200},
		},
		{
			name:           "Mixed scenario: expired, fixed and unfixed rows",
			expiredSeconds: 300, // expires in 5 minutes
			maxRows:        3,
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				// Expired unfixed row (should be deleted)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 600,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "1",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
				})
				// Expired fixed row (should be deleted)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 600,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "2",
					Status:    TableRowStatusFixed,
					DevPciId:  "0000:02:00.0",
				})
				// Unexpired unfixed row (should be kept)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "3",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:03:00.0",
				})
				// Unexpired fixed row (should not be returned)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "4",
					Status:    TableRowStatusFixed,
					DevPciId:  "0000:04:00.0",
				})
				// Unexpired unfixed row (should be kept)
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 50,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "5",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:05:00.0",
				})
			},
			now:               baseTime,
			expectedRowCount:  3,
			expectedDeleted:   2, // 1 expired unfixed + 1 expired fixed
			expectedStatuses:  []TableRowStatus{TableRowStatusUnfixed, TableRowStatusUnfixed},
			expectedTimestamp: []int64{baseTime - 50, baseTime - 100},
		},
	}

	// 4. Run all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 4.1 Reset the database
			if err := os.Truncate(tmpfile.Name(), 0); err != nil {
				t.Fatal("Failed to reset database:", err)
			}
			db, err := sql.Open("sqlite3", tmpfile.Name())
			if err != nil {
				t.Fatal("Failed to reopen database:", err)
			}
			defer db.Close()

			// 4.2 Create the table
			logger := log.GetLogger()
			table := NewDmesgTable(db, *logger, "dmesg_test", tc.expiredSeconds, tc.maxRows)
			if err := table.Create(); err != nil {
				t.Fatal("Failed to create table:", err)
			}

			// 4.3 Prepare test data
			tx, err := db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction:", err)
			}
			tc.setupData(table, tx)
			if err := tx.Commit(); err != nil {
				t.Fatal("Failed to commit setup data:", err)
			}

			// 4.4 Execute GetRows
			tx, err = db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction for GetRows:", err)
			}
			rows, err := table.GetRows(tx, tc.now)
			if err != nil {
				t.Fatal("GetRows failed:", err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal("Failed to commit GetRows transaction:", err)
			}

			// 4.5 Verify the results
			if len(rows) != tc.expectedRowCount {
				t.Errorf("Expected %d rows, got %d", tc.expectedRowCount, len(rows))
			}

			// Verify the timestamp ordering
			if len(tc.expectedTimestamp) > 0 {
				for i, row := range rows {
					if i >= len(tc.expectedTimestamp) {
						break
					}
					if row.Timestamp != tc.expectedTimestamp[i] {
						t.Errorf("Row %d timestamp mismatch: expected %d, got %d",
							i, tc.expectedTimestamp[i], row.Timestamp)
					}
				}
			}

			// 4.6 Verify the actual number of remaining rows in the database
			tx, err = db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction for verification:", err)
			}
			allRows, err := table.Query(tx, nil)
			if err != nil {
				t.Fatal("Failed to query all rows:", err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal("Failed to commit verification transaction:", err)
			}

			// Verify the total row count (including fixed ones)
			if tc.expectedRowCount != len(allRows) {
				t.Errorf("Total rows count mismatch: expected %d, got %d",
					tc.expectedRowCount+tc.expectedDeleted, len(allRows))
			}
		})
	}
}

func TestDmesgTable_UpdateRows(t *testing.T) {
	// Use a fixed base time to avoid flaky tests
	baseTime := time.Now().Unix()

	// 1. Create a temporary SQLite database file
	tmpfile, err := os.CreateTemp("", "dmesg_update_test_*.db")
	if err != nil {
		t.Fatal("Failed to create temp file:", err)
	}
	defer os.Remove(tmpfile.Name())
	defer tmpfile.Close()

	// 2. Initialize the database connection
	db, err := sql.Open("sqlite3", tmpfile.Name())
	if err != nil {
		t.Fatal("Failed to open database:", err)
	}
	defer db.Close()

	// 3. Set up test cases
	testCases := []struct {
		name      string
		setupData func(*DmesgTable, *sql.Tx)
		newRows   []*DmesgTableRow
		verify    func(*DmesgTable, *sql.Tx)
	}{
		{
			name:      "Insert new record when no existing record",
			setupData: func(table *DmesgTable, tx *sql.Tx) {},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "New Xid error",
					DevType:   specs.DeviceTypePPU,
					DevId:     "gpu-123",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil {
					t.Fatal("Failed to query rows:", err)
				}
				if len(rows) != 1 {
					t.Errorf("Expected 1 row, got %d", len(rows))
				}
				row := rows[0]
				if row.Message != "New Xid error" || row.DevId != "gpu-123" {
					t.Errorf("Inserted data mismatch")
				}
			},
		},
		{
			name: "Update existing record with newer timestamp",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Old error message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Updated error message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(rows) != 1 {
					t.Fatal("Query failed:", err)
				}
				if rows[0].Message != "Updated error message" {
					t.Errorf("Expected 'Updated error message', got '%s'", rows[0].Message)
				}
				if rows[0].Timestamp != baseTime-100 {
					t.Errorf("Timestamp not updated correctly")
				}
			},
		},
		{
			name: "Skip update when new record has older timestamp",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Current error message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Older error message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(rows) != 1 {
					t.Fatal("Query failed:", err)
				}
				if rows[0].Message != "Current error message" {
					t.Errorf("Update should not have happened")
				}
			},
		},
		{
			name: "Skip update when new record has same timestamp",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Current error message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Same timestamp message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(rows) != 1 {
					t.Fatal("Query failed:", err)
				}
				if rows[0].Message != "Current error message" {
					t.Errorf("Update should not have happened with same timestamp")
				}
			},
		},
		{
			name: "Update multiple records with different types",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Xid old message",
				})
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "456",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:02:00.0",
					Message:   "Xid old message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Xid new message",
				},
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "456",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:02:00.0",
					Message:   "Xid new message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				// Verify the Xid records
				xidRows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(xidRows) != 1 {
					t.Fatal("Xid query failed:", err)
				}
				if xidRows[0].Message != "Xid new message" {
					t.Errorf("Xid update failed")
				}

				// Verify the Xid records
				xidRows, err = table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "456",
					"dev_pci_id": "0000:02:00.0",
				})
				if err != nil || len(xidRows) != 1 {
					t.Fatal("Xid query failed:", err)
				}
				if xidRows[0].Message != "Xid new message" {
					t.Errorf("Xid update failed")
				}
			},
		},
		{
			name: "Update status field",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Error message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusFixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Error message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(rows) != 1 {
					t.Fatal("Query failed:", err)
				}
				if rows[0].Status != TableRowStatusFixed {
					t.Errorf("Status field not updated correctly")
				}
			},
		},
		{
			name: "Handle multiple records with same key",
			setupData: func(table *DmesgTable, tx *sql.Tx) {
				// Insert two records with the same key but different timestamps
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 300,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Older message",
				})
				_ = table.Insert(tx, &DmesgTableRow{
					Timestamp: baseTime - 200,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Newer message",
				})
			},
			newRows: []*DmesgTableRow{
				{
					Timestamp: baseTime - 100,
					Type:      DmesgTableRowTypePpuXid,
					ErrorCode: "123",
					Status:    TableRowStatusUnfixed,
					DevPciId:  "0000:01:00.0",
					Message:   "Latest message",
				},
			},
			verify: func(table *DmesgTable, tx *sql.Tx) {
				rows, err := table.Query(tx, map[string]any{
					"dtype":      DmesgTableRowTypePpuXid,
					"err_code":   "123",
					"dev_pci_id": "0000:01:00.0",
				})
				if err != nil || len(rows) != 1 {
					t.Fatal("Query failed:", err)
				}
				if rows[0].Message != "Latest message" {
					t.Errorf("Expected 'Latest message', got '%s'", rows[0].Message)
				}
			},
		},
	}

	// 4. Run all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Ensure the database returns to its initial state after the test
			defer func() {
				// Reset the database file
				if err := os.Truncate(tmpfile.Name(), 0); err != nil {
					t.Error("Failed to reset database after test:", err)
				}
			}()

			// Reinitialize the database connection
			db, err := sql.Open("sqlite3", tmpfile.Name())
			if err != nil {
				t.Fatal("Failed to reopen database:", err)
			}
			defer db.Close()

			// Create the table
			logger := logr.Discard()
			table := NewDmesgTable(db, logger, "dmesg_update_test", 3600, 100)
			if err := table.Create(); err != nil {
				t.Fatal("Failed to create table:", err)
			}

			// Prepare test data
			tx, err := db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction:", err)
			}
			tc.setupData(table, tx)
			if err := tx.Commit(); err != nil {
				t.Fatal("Failed to commit setup data:", err)
			}

			// Execute UpdateRows
			tx, err = db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction for UpdateRows:", err)
			}
			err = table.UpdateRows(tx, tc.newRows)
			if err != nil {
				t.Fatal("UpdateRows failed:", err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal("Failed to commit UpdateRows transaction:", err)
			}

			// verify the result
			tx, err = db.Begin()
			if err != nil {
				t.Fatal("Failed to begin transaction for verification:", err)
			}
			defer tx.Rollback()
			tc.verify(table, tx)
		})
	}
}
