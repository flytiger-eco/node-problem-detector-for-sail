// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package kernel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// ---------------------------------------------------------------------------
// Test isAlixpuKo
// ---------------------------------------------------------------------------

func TestIsAlixpuKo(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"alixpu.ko", true},
		{"alixpu.ko.xz", true},
		{"alixpu.ko.zst", true},
		{"alixpu.ko.gz", true},
		{"alixpu.ko.bz2", false},       // unsupported compression format
		{"alixpu_peermem.ko", false},   // companion module, not the main module
		{"alixpu-vgpu-vfio.ko", false}, // companion module, not the main module
		{"alixpu.ko.xz.bak", false},    // backup file
		{"libalixpu.ko", false},        // wrong prefix
		{"alixpu.ko.xz.tmp", false},    // wrong suffix
		{"ALIXPU.ko", false},           // case-sensitive
		{"alixpu_rcufix.ko", false},    // companion module, not the main module
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isAlixpuKo(tt.name)
			if got != tt.want {
				t.Errorf("isAlixpuKo(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Test isSkipped
// ---------------------------------------------------------------------------

func TestIsSkipped(t *testing.T) {
	tests := []struct {
		name     string
		itemName string
		skipped  []string
		want     bool
	}{
		{"not skipped - empty list", "AlixpuKernelModuleMismatch", nil, false},
		{"not skipped - other items", "AlixpuKernelModuleMismatch", []string{"Other"}, false},
		{"skipped - exact match", "AlixpuKernelModuleMismatch", []string{"AlixpuKernelModuleMismatch"}, true},
		{"skipped - among multiple", "AlixpuKernelModuleMismatch", []string{"A", "AlixpuKernelModuleMismatch"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := framework.IsSkipped(tt.itemName, tt.skipped)
			if got != tt.want {
				t.Errorf("framework.IsSkipped(%q, %v) = %v, want %v", tt.itemName, tt.skipped, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Test findModuleInDir
// ---------------------------------------------------------------------------

func TestFindModuleInDir_Found(t *testing.T) {
	// Create the temp directory structure: base/6.6.102/updates/alixpu.ko
	base := t.TempDir()
	dir := filepath.Join(base, "updates")
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "alixpu.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	found := checker.findModuleInDir(base, "alixpu.ko*", isAlixpuKo)
	if !found {
		t.Error("findModuleInDir() should find alixpu.ko in subdirectory")
	}
}

func TestFindModuleInDir_FoundCompressed(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "updates")
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "alixpu.ko.xz"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	found := checker.findModuleInDir(base, "alixpu.ko*", isAlixpuKo)
	if !found {
		t.Error("findModuleInDir() should find alixpu.ko.xz (compressed format)")
	}
}

func TestFindModuleInDir_NotFound(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "updates")
	os.MkdirAll(dir, 0755)
	// Only companion modules present; must not be misjudged as the main module
	os.WriteFile(filepath.Join(dir, "alixpu_peermem.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	found := checker.findModuleInDir(base, "alixpu.ko*", isAlixpuKo)
	if found {
		t.Error("findModuleInDir() should not match alixpu_peermem.ko")
	}
}

func TestFindModuleInDir_EmptyDir(t *testing.T) {
	base := t.TempDir()

	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	found := checker.findModuleInDir(base, "alixpu.ko*", isAlixpuKo)
	if found {
		t.Error("findModuleInDir() should return false for empty directory")
	}
}

func TestFindModuleInDir_NonexistentDir(t *testing.T) {
	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	found := checker.findModuleInDir("/nonexistent/dir/123456", "alixpu.ko*", isAlixpuKo)
	if found {
		t.Error("findModuleInDir() should return false for non-existent directory")
	}
}

// ---------------------------------------------------------------------------
// Test reportFailed
// ---------------------------------------------------------------------------

func TestReportFailed_FormatsMessage(t *testing.T) {
	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	totalCheckingItems := []*specs.CheckingItem{
		checking.AlixpuKernelModuleMismatchItem.Clone(),
	}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	data := map[string]any{
		"currentKernel": "6.6.102-5.600.al8.x86_64",
		"driverKernel":  "6.6.102-5.300.al8.x86_64",
		"module":        "alixpu.ko",
		"message":       "alixpu.ko found but not matching current running kernel",
	}

	checker.reportFailed(totalCheckingItems, acceptor, checking.AlixpuKernelModuleMismatch, data)

	if len(acceptor.CheckingItems.Failed) != 1 {
		t.Fatalf("expected 1 failed item, got %d", len(acceptor.CheckingItems.Failed))
	}

	item := acceptor.CheckingItems.Failed[0]
	if item.Status.State != specs.CheckingItemStateFailed {
		t.Errorf("state = %v, want Failed", item.Status.State)
	}

	// verify the Event message format
	if len(item.SuggestedActions.Notification.Events.Rules) > 0 {
		msg := item.SuggestedActions.Notification.Events.Rules[0].Message
		expected := "CurrentKernel=6.6.102-5.600.al8.x86_64;DriverKernel=6.6.102-5.300.al8.x86_64;Module=alixpu.ko;MSG="
		if len(msg) < len(expected) || msg[:len(expected)] != expected {
			t.Errorf("event message = %q, want prefix %q", msg, expected)
		}
	}

	// Verify the Condition message format
	if len(item.SuggestedActions.Notification.Conditions.Rules) > 0 {
		msg := item.SuggestedActions.Notification.Conditions.Rules[0].Message
		expected := "CurrentKernel=6.6.102-5.600.al8.x86_64;DriverKernel=6.6.102-5.300.al8.x86_64;Module=alixpu.ko;MSG="
		if len(msg) < len(expected) || msg[:len(expected)] != expected {
			t.Errorf("condition message = %q, want prefix %q", msg, expected)
		}
	}
}

func TestReportFailed_ItemNotFound(t *testing.T) {
	checker := NewKernelChecker()
	checker.logger = logr.Discard()

	totalCheckingItems := []*specs.CheckingItem{}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	data := map[string]any{
		"currentKernel": "6.6.102-5.600.al8.x86_64",
		"driverKernel":  "6.6.102-5.300.al8.x86_64",
		"module":        "alixpu.ko",
	}

	// must not panic
	checker.reportFailed(totalCheckingItems, acceptor, checking.AlixpuKernelModuleMismatch, data)

	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Errorf("expected 0 failed items, got %d", len(acceptor.CheckingItems.Failed))
	}
}

// ---------------------------------------------------------------------------
// Test full Run logic with a mock filesystem (without calling uname -r)
// ---------------------------------------------------------------------------

// TestKernelMismatchDetection_Alixpu tests the filesystem logic of alixpu module mismatch detection
// Note: this test calls internal methods directly to avoid depending on uname -r
func TestKernelMismatchDetection_Alixpu(t *testing.T) {
	// Simulated directory structure:
	// base/6.6.102-5.600.al8.x86_64/          (running kernel - no alixpu.ko)
	// base/6.6.102-5.300.al8.x86_64/updates/alixpu.ko  (old kernel - has alixpu.ko)
	base := t.TempDir()

	runningKernelDir := filepath.Join(base, "6.6.102-5.600.al8.x86_64")
	os.MkdirAll(runningKernelDir, 0755)

	oldKernelDir := filepath.Join(base, "6.6.102-5.300.al8.x86_64", "updates")
	os.MkdirAll(oldKernelDir, 0755)
	os.WriteFile(filepath.Join(oldKernelDir, "alixpu.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()
	checker.modulesBasePath = base

	// Verify alixpu.ko is not found under the running kernel directory
	alixpuInRunning := checker.findModuleInDir(runningKernelDir, "alixpu.ko*", isAlixpuKo)
	if alixpuInRunning {
		t.Fatal("should not find alixpu.ko in running kernel dir")
	}

	// Verify it can be found under another directory
	alixpuInOld := checker.findModuleInDir(filepath.Join(base, "6.6.102-5.300.al8.x86_64"), "alixpu.ko*", isAlixpuKo)
	if !alixpuInOld {
		t.Fatal("should find alixpu.ko in old kernel dir")
	}
}

func TestKernelMismatchDetection_CompressedModule(t *testing.T) {
	// alixpu.ko.xz is in the old kernel directory; the running kernel directory is empty
	base := t.TempDir()

	runningKernelDir := filepath.Join(base, "6.6.102-5.600.al8.x86_64")
	os.MkdirAll(runningKernelDir, 0755)

	oldKernelDir := filepath.Join(base, "5.10.134-18.al8.x86_64", "updates")
	os.MkdirAll(oldKernelDir, 0755)
	os.WriteFile(filepath.Join(oldKernelDir, "alixpu.ko.xz"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()
	checker.modulesBasePath = base

	alixpuInRunning := checker.findModuleInDir(runningKernelDir, "alixpu.ko*", isAlixpuKo)
	if alixpuInRunning {
		t.Fatal("should not find alixpu.ko* in running kernel dir")
	}

	alixpuInOld := checker.findModuleInDir(filepath.Join(base, "5.10.134-18.al8.x86_64"), "alixpu.ko*", isAlixpuKo)
	if !alixpuInOld {
		t.Fatal("should find alixpu.ko.xz in old kernel dir")
	}
}

func TestKernelNoMismatch_ModuleInRunningKernel(t *testing.T) {
	// alixpu.ko is in the running kernel directory → no mismatch
	base := t.TempDir()

	runningKernelDir := filepath.Join(base, "6.6.102-5.600.al8.x86_64", "updates")
	os.MkdirAll(runningKernelDir, 0755)
	os.WriteFile(filepath.Join(runningKernelDir, "alixpu.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()
	checker.modulesBasePath = base

	found := checker.findModuleInDir(filepath.Join(base, "6.6.102-5.600.al8.x86_64"), "alixpu.ko*", isAlixpuKo)
	if !found {
		t.Error("should find alixpu.ko in running kernel dir - no mismatch")
	}
}

// ---------------------------------------------------------------------------
// Test full Run with skippedCheckingItems (integration-style)
// ---------------------------------------------------------------------------

func TestRunSkipsItems(t *testing.T) {
	// Construct a filesystem that triggers a mismatch
	base := t.TempDir()

	runningKernelDir := filepath.Join(base, "6.6.102-5.600.al8.x86_64")
	os.MkdirAll(runningKernelDir, 0755)

	oldKernelDir := filepath.Join(base, "6.6.102-5.300.al8.x86_64", "updates")
	os.MkdirAll(oldKernelDir, 0755)
	os.WriteFile(filepath.Join(oldKernelDir, "alixpu.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()
	checker.modulesBasePath = base

	// Test the skip logic directly: if an item is skipped, there should be no report
	skipped := []string{checking.AlixpuKernelModuleMismatch}

	totalCheckingItems := []*specs.CheckingItem{
		checking.AlixpuKernelModuleMismatchItem.Clone(),
	}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	// Simulate the reporting logic in Run
	alixpuInRunning := checker.findModuleInDir(runningKernelDir, "alixpu.ko*", isAlixpuKo)

	if alixpuInRunning {
		t.Fatal("should not find modules in running kernel dir")
	}

	// Manually search old directories
	alixpuElsewhere := ""
	entries, _ := os.ReadDir(base)
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "6.6.102-5.600.al8.x86_64" {
			continue
		}
		kernelDir := filepath.Join(base, entry.Name())
		if alixpuElsewhere == "" && checker.findModuleInDir(kernelDir, "alixpu.ko*", isAlixpuKo) {
			alixpuElsewhere = entry.Name()
		}
	}

	if alixpuElsewhere == "" {
		t.Fatal("should find modules in old kernel dirs")
	}

	// Because it is skipped, it should not be reported
	if alixpuElsewhere != "" && !framework.IsSkipped(checking.AlixpuKernelModuleMismatch, skipped) {
		checker.reportFailed(totalCheckingItems, acceptor, checking.AlixpuKernelModuleMismatch, map[string]any{
			"currentKernel": "6.6.102-5.600.al8.x86_64",
			"driverKernel":  alixpuElsewhere,
			"module":        "alixpu.ko",
		})
	}

	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Errorf("expected 0 failed items when all skipped, got %d", len(acceptor.CheckingItems.Failed))
	}
}

func TestRunReportsWhenNotSkipped(t *testing.T) {
	base := t.TempDir()

	runningKernelDir := filepath.Join(base, "6.6.102-5.600.al8.x86_64")
	os.MkdirAll(runningKernelDir, 0755)

	oldKernelDir := filepath.Join(base, "6.6.102-5.300.al8.x86_64", "updates")
	os.MkdirAll(oldKernelDir, 0755)
	os.WriteFile(filepath.Join(oldKernelDir, "alixpu.ko"), []byte("fake"), 0644)

	checker := NewKernelChecker()
	checker.logger = logr.Discard()
	checker.modulesBasePath = base

	skipped := []string{} // do not skip

	totalCheckingItems := []*specs.CheckingItem{
		checking.AlixpuKernelModuleMismatchItem.Clone(),
	}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	alixpuInRunning := checker.findModuleInDir(runningKernelDir, "alixpu.ko*", isAlixpuKo)
	alixpuElsewhere := ""
	entries, _ := os.ReadDir(base)
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "6.6.102-5.600.al8.x86_64" {
			continue
		}
		kernelDir := filepath.Join(base, entry.Name())
		if checker.findModuleInDir(kernelDir, "alixpu.ko*", isAlixpuKo) {
			alixpuElsewhere = entry.Name()
			break
		}
	}

	if !alixpuInRunning && alixpuElsewhere != "" && !framework.IsSkipped(checking.AlixpuKernelModuleMismatch, skipped) {
		checker.reportFailed(totalCheckingItems, acceptor, checking.AlixpuKernelModuleMismatch, map[string]any{
			"currentKernel": "6.6.102-5.600.al8.x86_64",
			"driverKernel":  alixpuElsewhere,
			"module":        "alixpu.ko",
			"message":       "alixpu.ko found but not matching current running kernel",
		})
	}

	if len(acceptor.CheckingItems.Failed) != 1 {
		t.Fatalf("expected 1 failed item when not skipped, got %d", len(acceptor.CheckingItems.Failed))
	}

	item := acceptor.CheckingItems.Failed[0]
	if item.Name != checking.AlixpuKernelModuleMismatch {
		t.Errorf("failed item name = %q, want %q", item.Name, checking.AlixpuKernelModuleMismatch)
	}
}
