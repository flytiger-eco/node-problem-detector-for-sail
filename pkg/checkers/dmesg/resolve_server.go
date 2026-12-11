// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// resolve_server.go implements the dmesg manual-resolution entry: registering to the process-level unified admin server
// (pkg/adminserver, unix socket HTTP) register routes, allowing operators to use curl inside the container
// Mark an occurred XID in the dmesg table as resolved (status=Fixed),
// Making the corresponding condition/event subside in the next check cycle.
//
// Usage (inside the container):
//
//	curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock http://localhost/dmesg/rows
//	curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock \
//	  -X POST 'http://localhost/dmesg/resolve?xid=79&pci=0000:65:00.0'
//
// Design docs: docs/designs/dmesg-resolve-socket-api.md,
// docs/designs/unified-admin-socket-server.md

package dmesg

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/adminserver"
	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/go-logr/logr"
)

// ResolveServer provides the HTTP handler for manual dmesg resolution, mounted on the unified admin server.
type ResolveServer struct {
	logger  logr.Logger
	db      *sql.DB
	table   *dbpkg.DmesgTable
	refresh func() // callback after successful resolution, force-refreshes the checker row cache
}

// NewResolveServer creates the resolve server. refresh may be nil (no cache refresh; test-only).
func NewResolveServer(logger logr.Logger, db *sql.DB, table *dbpkg.DmesgTable, refresh func()) *ResolveServer {
	return &ResolveServer{
		logger:  logger,
		db:      db,
		table:   table,
		refresh: refresh,
	}
}

// Register registers the dmesg operational routes to the unified admin server (overwrite-style, idempotent).
func (s *ResolveServer) Register() {
	adminserver.Handle("/dmesg/rows", s.handleRows)
	adminserver.Handle("/dmesg/resolve", s.handleResolve)
}

// handleRows handles GET /rows: returns all current rows of the dmesg table (JSON) to help locate unresolved XIDs.
func (s *ResolveServer) handleRows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		http.Error(w, fmt.Sprintf("begin tx: %v", err), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	rows, err := s.table.Query(tx, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("query rows: %v", err), http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, fmt.Sprintf("commit tx: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows)
}

// resolveResult is the response body of POST /resolve.
type resolveResult struct {
	Updated int64  `json:"updated"`
	Type    string `json:"type"`
	Xid     string `json:"xid"`
	Pci     string `json:"pci,omitempty"`
}

// handleResolve handles POST /resolve?xid=<err_code>[&pci=<dev_pci_id>][&type=<dtype>].
// type defaults to PpuXid; 0 matched rows returns 404. On success, force-refresh the checker row cache.
func (s *ResolveServer) handleResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed, use POST", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	xid := q.Get("xid")
	if xid == "" {
		http.Error(w, "missing required query parameter: xid", http.StatusBadRequest)
		return
	}
	pci := q.Get("pci")
	dtype := q.Get("type")
	if dtype == "" {
		dtype = string(dbpkg.DmesgTableRowTypePpuXid)
	}

	tx, err := s.db.Begin()
	if err != nil {
		http.Error(w, fmt.Sprintf("begin tx: %v", err), http.StatusInternalServerError)
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	updated, err := s.table.MarkResolved(tx, dtype, xid, pci)
	if err != nil {
		http.Error(w, fmt.Sprintf("mark resolved: %v", err), http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, fmt.Sprintf("commit tx: %v", err), http.StatusInternalServerError)
		return
	}
	committed = true

	result := resolveResult{Updated: updated, Type: dtype, Xid: xid, Pci: pci}
	if updated == 0 {
		s.logger.Info("dmesg resolve: no matched unfixed row", "type", dtype, "xid", xid, "pci", pci)
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(result)
		return
	}

	// Force-refresh the checker row cache so the condition/event subsides immediately in the next check cycle.
	if s.refresh != nil {
		s.refresh()
	}
	s.logger.Info("dmesg resolve: marked as resolved", "type", dtype, "xid", xid, "pci", pci, "updated", updated)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
