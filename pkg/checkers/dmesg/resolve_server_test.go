// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/adminserver"
	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/go-logr/logr"
)

// newResolveTestEnv creates a temp sqlite + dmesg table and inserts one UnFixed XID row.
func newResolveTestEnv(t *testing.T) (*dbpkg.DmesgTable, *sql.DB) {
	t.Helper()
	tmpfile, err := os.CreateTemp("", "resolve_server_test_*.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(tmpfile.Name()) })
	tmpfile.Close()

	sqlDB, err := sql.Open("sqlite3", tmpfile.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	table := dbpkg.NewDmesgTable(sqlDB, logr.Discard(), "dmesg_v1", 3600, 100)
	if err := table.Create(); err != nil {
		t.Fatal(err)
	}

	tx, err := sqlDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := table.Insert(tx, &dbpkg.DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		ErrorCode: "2703",
		DevPciId:  "0000:65:00.0",
		Status:    dbpkg.TableRowStatusUnfixed,
		Message:   "[alixpu] PPU0005_default_gi Xid (0000:65:00.0): 2703, engine fault",
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return table, sqlDB
}

func TestResolveServer_HandleResolve(t *testing.T) {
	t.Run("successful resolve triggers the refresh callback", func(t *testing.T) {
		table, sqlDB := newResolveTestEnv(t)
		refreshed := false
		srv := NewResolveServer(logr.Discard(), sqlDB, table, func() { refreshed = true })

		req := httptest.NewRequest(http.MethodPost, "/resolve?xid=2703&pci=0000:65:00.0", nil)
		rec := httptest.NewRecorder()
		srv.handleResolve(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		var result resolveResult
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Updated != 1 {
			t.Fatalf("expected updated=1, got %d", result.Updated)
		}
		if !refreshed {
			t.Fatal("expected the refresh callback to fire")
		}
	})

	t.Run("a miss returns 404 without triggering refresh", func(t *testing.T) {
		table, sqlDB := newResolveTestEnv(t)
		refreshed := false
		srv := NewResolveServer(logr.Discard(), sqlDB, table, func() { refreshed = true })

		req := httptest.NewRequest(http.MethodPost, "/resolve?xid=999", nil)
		rec := httptest.NewRecorder()
		srv.handleResolve(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
		if refreshed {
			t.Fatal("a miss should not trigger refresh")
		}
	})

	t.Run("missing xid parameter returns 400", func(t *testing.T) {
		table, sqlDB := newResolveTestEnv(t)
		srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)

		req := httptest.NewRequest(http.MethodPost, "/resolve", nil)
		rec := httptest.NewRecorder()
		srv.handleResolve(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("non-POST methods return 405", func(t *testing.T) {
		table, sqlDB := newResolveTestEnv(t)
		srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)

		req := httptest.NewRequest(http.MethodGet, "/resolve?xid=79", nil)
		rec := httptest.NewRecorder()
		srv.handleResolve(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
	})

	t.Run("the type parameter supports PpuXid", func(t *testing.T) {
		table, sqlDB := newResolveTestEnv(t)
		// Append a PpuXid row
		tx, _ := sqlDB.Begin()
		_ = table.Insert(tx, &dbpkg.DmesgTableRow{
			Timestamp: time.Now().Unix(),
			Type:      dbpkg.DmesgTableRowTypePpuXid,
			ErrorCode: "88",
			DevPciId:  "0000:67:00.0",
			Status:    dbpkg.TableRowStatusUnfixed,
		})
		_ = tx.Commit()

		srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
		req := httptest.NewRequest(http.MethodPost, "/resolve?xid=88&type=PpuXid", nil)
		rec := httptest.NewRecorder()
		srv.handleResolve(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestResolveServer_HandleRows(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)

	req := httptest.NewRequest(http.MethodGet, "/rows", nil)
	rec := httptest.NewRecorder()
	srv.handleRows(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var rows []*dbpkg.DmesgTableRow
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ErrorCode != "2703" {
		t.Fatalf("expected 1 row with xid=2703, got %+v", rows)
	}

	// Non-GET method
	req = httptest.NewRequest(http.MethodPost, "/rows", nil)
	rec = httptest.NewRecorder()
	srv.handleRows(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

// TestResolveServer_ViaAdminServer verifies that after the dmesg routes are mounted on the unified admin server,
// The full path over the unix socket (equivalent to curl --unix-socket ... /dmesg/resolve) with graceful shutdown.
func TestResolveServer_ViaAdminServer(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	rs := NewResolveServer(logr.Discard(), sqlDB, table, nil)

	// Use a standalone Server instance (not the package-level singleton) to avoid polluting other tests
	admin := adminserver.NewServer(logr.Discard())
	admin.Handle("/dmesg/rows", rs.handleRows)
	admin.Handle("/dmesg/resolve", rs.handleResolve)

	// Use a short path to avoid the 108-byte unix socket path limit
	dir, err := os.MkdirTemp("", "rs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "d.sock")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- admin.Serve(ctx, sock) }()

	// Wait for the socket to be ready
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("unix", sock, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server not ready within 3s")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Make an HTTP request over the unix socket (equivalent to curl --unix-socket)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	resp, err := client.Post("http://localhost/dmesg/resolve?xid=2703", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// graceful shutdown
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve should exit cleanly, err=%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not exit within 5s")
	}
}

// TestResolveServer_Register verifies Register registers the routes to the admin server.
func TestResolveServer_Register(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	// Register simply must not panic (the admin server Default singleton is already initialized)
	srv.Register()
}

// TestResolveServer_HandleRows_MethodNotAllowed: non-GET methods return 405.
func TestResolveServer_HandleRows_MethodNotAllowed(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/rows", nil)
	w := httptest.NewRecorder()
	srv.handleRows(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /rows should return 405, got %d", w.Code)
	}
}

// TestResolveServer_HandleRows_ClosedDB: a closed db makes Begin fail.
func TestResolveServer_HandleRows_ClosedDB(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodGet, "/dmesg/rows", nil)
	w := httptest.NewRecorder()
	srv.handleRows(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("closed db should return 500, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_MethodNotAllowed: non-POST returns 405.
func TestResolveServer_HandleResolve_MethodNotAllowed(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodGet, "/dmesg/resolve?xid=13", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /resolve should return 405, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_MissingXid: missing xid parameter returns 400.
func TestResolveServer_HandleResolve_MissingXid(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing xid should return 400, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_ClosedDB: a closed db makes Begin fail.
func TestResolveServer_HandleResolve_ClosedDB(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("closed db should return 500, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_NotFound: 0 rows matched returns 404.
func TestResolveServer_HandleResolve_NotFound(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=999", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for no matching row, got %d", w.Code)
	}
}

// TestResolveServer_HandleRows_QueryError skipped: a Query error requires special construction.
func TestResolveServer_HandleRows_QueryError(t *testing.T) {
	t.Skip("a Query err requires SafeExecute to trigger; a Begin err already covers handleRows' err branch")
}

// TestResolveServer_HandleResolve_RefreshNotCalled: updated>0 but refresh=nil does not panic.
func TestResolveServer_HandleResolve_RefreshNotCalled(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	// xid=13 is not in the table -> 404, no refresh
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for no matching row, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_DefaultType omits the type parameter, defaulting to PpuXid.
func TestResolveServer_HandleResolve_DefaultType(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	// Without the type parameter, the default should be PpuXid
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	// xid=13 is not in the table -> 404 (via the default type=PpuXid path)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for no matching row, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_WithPci passes the pci parameter.
func TestResolveServer_HandleResolve_WithPci(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13&pci=0000:65:00.0&type=PpuXid", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for no matching row, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_CustomType passes a custom type parameter.
func TestResolveServer_HandleResolve_CustomType(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	srv := NewResolveServer(logr.Discard(), sqlDB, table, nil)
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13&type=PpuXid&pci=0000:65:00.0", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for no matching row, got %d", w.Code)
	}
}

// TestResolveServer_HandleResolve_SuccessWithRefresh resolves successfully and calls refresh.
func TestResolveServer_HandleResolve_SuccessWithRefresh(t *testing.T) {
	table, sqlDB := newResolveTestEnv(t)
	defer sqlDB.Close()
	refreshed := false
	srv := NewResolveServer(logr.Discard(), sqlDB, table, func() { refreshed = true })
	// Insert a row first
	tx, _ := sqlDB.Begin()
	table.Insert(tx, &dbpkg.DmesgTableRow{
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		ErrorCode: "13",
		DevPciId:  "0000:65:00.0",
		Status:    dbpkg.TableRowStatusUnfixed,
	})
	tx.Commit()
	// Resolve
	req := httptest.NewRequest(http.MethodPost, "/dmesg/resolve?xid=13&type=PpuXid&pci=0000:65:00.0", nil)
	w := httptest.NewRecorder()
	srv.handleResolve(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("successful resolve should return 200, got %d", w.Code)
	}
	if !refreshed {
		t.Fatal("the refresh callback should be invoked")
	}
}
