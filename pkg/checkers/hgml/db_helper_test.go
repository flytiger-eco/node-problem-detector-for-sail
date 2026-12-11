// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"database/sql"
	"path/filepath"
	"testing"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	_ "github.com/mattn/go-sqlite3"
)

// newTestDB creates a temporary SQLite DB and initializes the device table.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	f := filepath.Join(t.TempDir(), "t.db")
	db, err := sql.Open("sqlite3", f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tbl := dbpkg.NewDeviceTable(discardLogger(), db)
	if err := tbl.Create(); err != nil {
		t.Fatal(err)
	}
	return db
}
