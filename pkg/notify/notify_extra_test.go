// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// ---------------------------------------------------------------------------
// TestNewCheckpoint
// ---------------------------------------------------------------------------

func TestNewCheckpoint_InitializesFieldsCorrectly(t *testing.T) {
	bootId := "abc-123-boot-id"
	cp := NewCheckpoint(bootId)

	if cp == nil {
		t.Fatal("NewCheckpoint() returned nil")
	}
	if cp.items == nil {
		t.Error("items map should be initialized, got nil")
	}
	if cp.lock == nil {
		t.Error("lock should be initialized, got nil")
	}
	if cp.bootId != bootId {
		t.Errorf("bootId = %q, want %q", cp.bootId, bootId)
	}
	if cp.initialized {
		t.Error("initialized should be false on a fresh Checkpoint")
	}
	if len(cp.items) != 0 {
		t.Errorf("items map should be empty initially, got %d entries", len(cp.items))
	}
}

func TestNewCheckpoint_EmptyBootId(t *testing.T) {
	cp := NewCheckpoint("")
	if cp == nil {
		t.Fatal("NewCheckpoint(\"\") returned nil")
	}
	if cp.bootId != "" {
		t.Errorf("bootId = %q, want empty string", cp.bootId)
	}
}

func TestNewCheckpoint_MultipleInstancesAreIndependent(t *testing.T) {
	cp1 := NewCheckpoint("boot-1")
	cp2 := NewCheckpoint("boot-2")

	if cp1 == cp2 {
		t.Error("NewCheckpoint() should return distinct instances")
	}
	if cp1.bootId == cp2.bootId {
		t.Errorf("different Checkpoints should have different bootIds, both have %q", cp1.bootId)
	}

	// Mutating cp1 should not affect cp2
	cp1.items["checker-a"] = map[specs.CheckingItemId]*specs.CheckingItem{}
	if len(cp2.items) != 0 {
		t.Error("mutating cp1.items should not affect cp2.items")
	}
}

// ---------------------------------------------------------------------------
// TestCheckpoint_IsInitialized / SetInitialized
// ---------------------------------------------------------------------------

func TestCheckpoint_IsInitialized_FalseBeforeSet(t *testing.T) {
	cp := NewCheckpoint("")
	if cp.IsInitialized() {
		t.Error("IsInitialized() should return false before SetInitialized()")
	}
}

func TestCheckpoint_SetInitialized_ChangesState(t *testing.T) {
	cp := NewCheckpoint("")
	cp.SetInitialized()
	if !cp.IsInitialized() {
		t.Error("IsInitialized() should return true after SetInitialized()")
	}
}

func TestCheckpoint_SetInitialized_IdempotentMultipleCalls(t *testing.T) {
	cp := NewCheckpoint("")
	cp.SetInitialized()
	cp.SetInitialized() // second call should be safe
	cp.SetInitialized() // third call too

	if !cp.IsInitialized() {
		t.Error("IsInitialized() should remain true after repeated SetInitialized() calls")
	}
}

func TestCheckpoint_IsInitialized_ThreadSafe(t *testing.T) {
	cp := NewCheckpoint("")
	done := make(chan struct{})

	go func() {
		cp.SetInitialized()
		close(done)
	}()

	<-done
	if !cp.IsInitialized() {
		t.Error("IsInitialized() should return true after concurrent SetInitialized()")
	}
}

// ---------------------------------------------------------------------------
// TestBuildSimpleReport
// ---------------------------------------------------------------------------

func TestBuildSimpleReport_WritesValidJSONToFile(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	reportFile := filepath.Join(tmpDir, "report.json")
	simpleReport := &specs.SimpleReport{
		Name:    "test-node",
		Version: specs.Version,
		BootId:  "boot-abc-123",
	}

	if err := buildSimpleReport(reportFile, simpleReport); err != nil {
		t.Fatalf("buildSimpleReport() returned error: %v", err)
	}

	data, err := os.ReadFile(reportFile)
	if err != nil {
		t.Fatalf("failed to read report file: %v", err)
	}

	var parsedReport specs.SimpleReport
	if err := json.Unmarshal(data, &parsedReport); err != nil {
		t.Fatalf("written JSON is invalid: %v", err)
	}

	if parsedReport.Name != simpleReport.Name {
		t.Errorf("parsed Name = %q, want %q", parsedReport.Name, simpleReport.Name)
	}
	if parsedReport.BootId != simpleReport.BootId {
		t.Errorf("parsed BootId = %q, want %q", parsedReport.BootId, simpleReport.BootId)
	}
	if parsedReport.Version != simpleReport.Version {
		t.Errorf("parsed Version = %q, want %q", parsedReport.Version, simpleReport.Version)
	}
}

func TestBuildSimpleReport_CreatesIntermediateDirectories(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-mkdir-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Nested path whose parent directories do not yet exist
	reportFile := filepath.Join(tmpDir, "nested", "sub", "dir", "report.json")
	simpleReport := &specs.SimpleReport{Name: "dir-create-test", Version: specs.Version}

	if err := buildSimpleReport(reportFile, simpleReport); err != nil {
		t.Fatalf("buildSimpleReport() should create intermediate directories, got: %v", err)
	}

	if _, statErr := os.Stat(reportFile); os.IsNotExist(statErr) {
		t.Error("report file should exist after buildSimpleReport() created its directory tree")
	}
}

func TestBuildSimpleReport_OverwritesExistingFile(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-overwrite-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	reportFile := filepath.Join(tmpDir, "report.json")

	// Write first report
	firstReport := &specs.SimpleReport{Name: "first-node", Version: specs.Version}
	if err := buildSimpleReport(reportFile, firstReport); err != nil {
		t.Fatalf("first buildSimpleReport() failed: %v", err)
	}

	// Overwrite with second report
	secondReport := &specs.SimpleReport{Name: "second-node", Version: specs.Version}
	if err := buildSimpleReport(reportFile, secondReport); err != nil {
		t.Fatalf("second buildSimpleReport() failed: %v", err)
	}

	data, err := os.ReadFile(reportFile)
	if err != nil {
		t.Fatalf("failed to read overwritten report file: %v", err)
	}

	var parsedReport specs.SimpleReport
	if err := json.Unmarshal(data, &parsedReport); err != nil {
		t.Fatalf("overwritten file contains invalid JSON: %v", err)
	}
	if parsedReport.Name != "second-node" {
		t.Errorf("Name = %q after overwrite, want %q", parsedReport.Name, "second-node")
	}
}

func TestBuildSimpleReport_EmptyReport(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-empty-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	reportFile := filepath.Join(tmpDir, "empty.json")
	emptyReport := &specs.SimpleReport{}

	if err := buildSimpleReport(reportFile, emptyReport); err != nil {
		t.Fatalf("buildSimpleReport() with empty report returned error: %v", err)
	}

	// File should exist and contain valid (possibly sparse) JSON
	data, err := os.ReadFile(reportFile)
	if err != nil {
		t.Fatalf("failed to read empty report file: %v", err)
	}
	if len(data) == 0 {
		t.Error("report file should not be completely empty even for an empty SimpleReport")
	}

	var parsedReport specs.SimpleReport
	if err := json.Unmarshal(data, &parsedReport); err != nil {
		t.Fatalf("empty report file contains invalid JSON: %v", err)
	}
}

func TestBuildSimpleReport_FilePermissionsAre0644(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-perms-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	reportFile := filepath.Join(tmpDir, "perms.json")
	if err := buildSimpleReport(reportFile, &specs.SimpleReport{Name: "perms-test"}); err != nil {
		t.Fatalf("buildSimpleReport() returned error: %v", err)
	}

	info, err := os.Stat(reportFile)
	if err != nil {
		t.Fatalf("failed to stat report file: %v", err)
	}

	perm := info.Mode().Perm()
	if perm != 0644 {
		t.Errorf("file permissions = %04o, want 0644", perm)
	}
}
