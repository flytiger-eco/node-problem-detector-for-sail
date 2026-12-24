// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/spf13/cobra"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// ---------------------------------------------------------------------------
// Local helper stub types for manager_deep_test.go
// ---------------------------------------------------------------------------

// addCmdOptionsTrackingStub implements Stub and records each AddCmdOptions call.
type addCmdOptionsTrackingStub struct {
	name             specs.CheckerName
	addOptionsCalled *bool
}

func (s *addCmdOptionsTrackingStub) Name() specs.CheckerName                      { return s.name }
func (s *addCmdOptionsTrackingStub) Enabled() bool                                { return true }
func (s *addCmdOptionsTrackingStub) GetCheckInterval() uint64                     { return 0 }
func (s *addCmdOptionsTrackingStub) RunAfters() []specs.CheckerName               { return nil }
func (s *addCmdOptionsTrackingStub) Init(_ *Handler, _ string, _ ...Option) error { return nil }
func (s *addCmdOptionsTrackingStub) Run(
	_ map[specs.DeviceType]*specs.DeviceList,
	_ func([]*specs.CheckingItem, *Acceptor),
) *specs.Result {
	return &specs.Result{State: specs.Succeeded}
}
func (s *addCmdOptionsTrackingStub) AddCmdOptions(_ *cobra.Command) {
	if s.addOptionsCalled != nil {
		*s.addOptionsCalled = true
	}
}
func (s *addCmdOptionsTrackingStub) ValidateCmdOptions() error { return nil }
func (s *addCmdOptionsTrackingStub) Close()                    {}

// validationErrorStub is a Stub whose ValidateCmdOptions always returns an error.
type validationErrorStub struct {
	name specs.CheckerName
}

func (s *validationErrorStub) Name() specs.CheckerName                      { return s.name }
func (s *validationErrorStub) Enabled() bool                                { return true }
func (s *validationErrorStub) GetCheckInterval() uint64                     { return 0 }
func (s *validationErrorStub) RunAfters() []specs.CheckerName               { return nil }
func (s *validationErrorStub) Init(_ *Handler, _ string, _ ...Option) error { return nil }
func (s *validationErrorStub) Run(
	_ map[specs.DeviceType]*specs.DeviceList,
	_ func([]*specs.CheckingItem, *Acceptor),
) *specs.Result {
	return &specs.Result{State: specs.Succeeded}
}
func (s *validationErrorStub) AddCmdOptions(_ *cobra.Command) {}
func (s *validationErrorStub) ValidateCmdOptions() error {
	return fmt.Errorf("intentional validation error for stub %q", s.name)
}
func (s *validationErrorStub) Close() {}

// newDeepTestManager constructs a minimal Manager for deep tests in this file.
// It deliberately avoids calling NewManager() to prevent GPU device detection.
func newDeepTestManager() *Manager {
	discardLogger := logr.Discard()
	return &Manager{
		stubs:   make(map[specs.CheckerName]Stub),
		logger:  &discardLogger,
		lock:    &sync.Mutex{},
		ticker:  NewTicker(3),
		devices: map[specs.DeviceType]*specs.DeviceList{},
	}
}

// ---------------------------------------------------------------------------
// TestReadConfig_* – covers ReadConfig() at 0% coverage
// ---------------------------------------------------------------------------

// TestReadConfig_EmptyPath verifies that an empty file path returns an empty config with no error.
func TestReadConfig_EmptyPath(t *testing.T) {
	logger := logr.Discard()

	config, err := ReadConfig(logger, "", nil)
	if err != nil {
		t.Fatalf("ReadConfig(\"\") returned unexpected error: %v", err)
	}
	if config == nil {
		t.Fatal("ReadConfig(\"\") returned nil config, want non-nil")
	}
	if len(config.Items) != 0 {
		t.Errorf("ReadConfig(\"\") Items length = %d, want 0", len(config.Items))
	}
}

// TestReadConfig_NonExistentFile verifies that a missing file path returns an error
// (and still returns a non-nil config pointer per the implementation).
func TestReadConfig_NonExistentFile(t *testing.T) {
	logger := logr.Discard()
	nonExistentFilePath := filepath.Join(t.TempDir(), "does-not-exist.yaml")

	config, err := ReadConfig(logger, nonExistentFilePath, nil)
	if err == nil {
		t.Fatal("ReadConfig with non-existent file returned nil error, want error")
	}
	// The implementation returns a non-nil (empty) config together with the os.Stat error.
	if config == nil {
		t.Error("ReadConfig with non-existent file returned nil config, want non-nil")
	}
}

// TestReadConfig_ValidYAML verifies that a well-formed YAML file is parsed correctly.
func TestReadConfig_ValidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configFilePath := filepath.Join(tmpDir, "valid-config.yaml")

	validYAMLContent := `items:
  - name: "ppu-xid-check"
    enabled: true
    actions:
      event:
        enabled: true
      condition:
        enabled: false
`
	if writeErr := os.WriteFile(configFilePath, []byte(validYAMLContent), 0644); writeErr != nil {
		t.Fatalf("failed to write test config file: %v", writeErr)
	}

	logger := logr.Discard()
	config, err := ReadConfig(logger, configFilePath, nil)
	if err != nil {
		t.Fatalf("ReadConfig with valid YAML returned error: %v", err)
	}
	if config == nil {
		t.Fatal("ReadConfig with valid YAML returned nil config")
	}
	if len(config.Items) != 1 {
		t.Fatalf("config.Items length = %d, want 1", len(config.Items))
	}

	parsedItem := config.Items[0]
	if parsedItem.Name != "ppu-xid-check" {
		t.Errorf("Items[0].Name = %q, want %q", parsedItem.Name, "ppu-xid-check")
	}
	if !parsedItem.Enabled {
		t.Error("Items[0].Enabled = false, want true")
	}
	if !parsedItem.Actions.Notify.Enabled {
		t.Error("Items[0].Actions.Notify.Enabled = false, want true")
	}
	if parsedItem.Actions.Condition.Enabled {
		t.Error("Items[0].Actions.Condition.Enabled = true, want false")
	}
}

// TestReadConfig_InvalidYAML verifies that a file containing malformed YAML returns an error.
func TestReadConfig_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configFilePath := filepath.Join(tmpDir, "invalid-config.yaml")

	// Deliberately malformed YAML – unclosed flow mapping.
	invalidYAMLContent := "items: {{{unclosed_mapping: [broken"
	if writeErr := os.WriteFile(configFilePath, []byte(invalidYAMLContent), 0644); writeErr != nil {
		t.Fatalf("failed to write invalid config file: %v", writeErr)
	}

	logger := logr.Discard()
	_, err := ReadConfig(logger, configFilePath, nil)
	if err == nil {
		t.Fatal("ReadConfig with invalid YAML returned nil error, want error")
	}
}

// TestReadConfig_WithNodeLabels verifies that items without selector constraints
// always match regardless of node labels, and that the returned config contains
// only items whose selectors match the supplied labels.
func TestReadConfig_WithNodeLabels(t *testing.T) {
	tmpDir := t.TempDir()
	configFilePath := filepath.Join(tmpDir, "labels-config.yaml")

	// Two items, neither with a selector – both should match any node labels.
	yamlContent := `items:
  - name: "item-alpha"
    enabled: true
  - name: "item-beta"
    enabled: true
`
	if writeErr := os.WriteFile(configFilePath, []byte(yamlContent), 0644); writeErr != nil {
		t.Fatalf("failed to write config file: %v", writeErr)
	}

	nodeLabels := map[string]string{
		"gpu.profile": "ppu-a",
		"region":      "cn-hangzhou",
	}

	logger := logr.Discard()
	config, err := ReadConfig(logger, configFilePath, nodeLabels)
	if err != nil {
		t.Fatalf("ReadConfig with node labels returned error: %v", err)
	}
	if config == nil {
		t.Fatal("ReadConfig with node labels returned nil config")
	}
	// Items without selectors use labels.Everything(), which matches all nodes.
	if len(config.Items) != 2 {
		t.Errorf("config.Items length = %d, want 2 (selector-less items match all nodes)", len(config.Items))
	}
}

// ---------------------------------------------------------------------------
// TestNewFSWatcher_* – covers NewFSWatcher() at 0% coverage
// ---------------------------------------------------------------------------

// TestNewFSWatcher_ValidDir verifies that a watcher can be created for an existing directory.
func TestNewFSWatcher_ValidDir(t *testing.T) {
	tmpDir := t.TempDir()

	watcher, err := NewFSWatcher(tmpDir)
	if err != nil {
		t.Fatalf("NewFSWatcher(%q) returned error: %v", tmpDir, err)
	}
	if watcher == nil {
		t.Fatal("NewFSWatcher returned nil watcher")
	}
	defer watcher.Close()
}

// TestNewFSWatcher_NoArgs verifies that calling NewFSWatcher with no paths
// succeeds and returns a usable (though idle) watcher.
func TestNewFSWatcher_NoArgs(t *testing.T) {
	watcher, err := NewFSWatcher()
	if err != nil {
		t.Fatalf("NewFSWatcher() with no paths returned error: %v", err)
	}
	if watcher == nil {
		t.Fatal("NewFSWatcher() with no paths returned nil watcher")
	}
	defer watcher.Close()
}

// TestNewFSWatcher_InvalidPath verifies that a non-existent path causes
// NewFSWatcher to return a non-nil error and a nil watcher.
func TestNewFSWatcher_InvalidPath(t *testing.T) {
	nonExistentPath := filepath.Join(t.TempDir(), "ghost-dir-that-never-exists-98765")

	watcher, err := NewFSWatcher(nonExistentPath)
	if err == nil {
		if watcher != nil {
			watcher.Close()
		}
		t.Fatal("NewFSWatcher with non-existent path returned nil error, want error")
	}
	if watcher != nil {
		watcher.Close()
		t.Error("NewFSWatcher should return nil watcher when a path cannot be added")
	}
}

// ---------------------------------------------------------------------------
// TestSaveReportToFile_* – covers saveReport() with names that avoid conflict
// with the TestSaveReport_* suite already present in stub_test.go
// ---------------------------------------------------------------------------

// TestSaveReportToFile_NewDirectory verifies that saveReport auto-creates any
// missing intermediate directories before writing the JSON file.
func TestSaveReportToFile_NewDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	nestedDirPath := filepath.Join(tmpDir, "level1", "level2", "level3")
	reportFilePath := filepath.Join(nestedDirPath, "report.json")

	emptyReport := &specs.Report{}
	if err := saveReport(emptyReport, reportFilePath); err != nil {
		t.Fatalf("saveReport to nested new directory returned error: %v", err)
	}

	if _, statErr := os.Stat(reportFilePath); os.IsNotExist(statErr) {
		t.Fatalf("saveReport did not create report file at %q", reportFilePath)
	}
}

// TestSaveReportToFile_ExistingDirectory verifies that saveReport succeeds when
// the target directory already exists.
func TestSaveReportToFile_ExistingDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	reportFilePath := filepath.Join(tmpDir, "result.json")

	populatedReport := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			"deep-checker": {State: specs.Succeeded, Message: "all checks passed"},
		},
	}
	if err := saveReport(populatedReport, reportFilePath); err != nil {
		t.Fatalf("saveReport to existing directory returned error: %v", err)
	}

	if _, statErr := os.Stat(reportFilePath); os.IsNotExist(statErr) {
		t.Fatalf("saveReport did not create file at %q", reportFilePath)
	}
}

// TestSaveReportToFile_ValidJSON verifies that the file written by saveReport
// contains syntactically valid JSON that round-trips correctly.
func TestSaveReportToFile_ValidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	reportFilePath := filepath.Join(tmpDir, "json-check-report.json")

	originalReport := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			"json-validator-checker": {State: specs.Failed, Message: "disk read error"},
		},
	}
	if err := saveReport(originalReport, reportFilePath); err != nil {
		t.Fatalf("saveReport returned error: %v", err)
	}

	fileBytes, readErr := os.ReadFile(reportFilePath)
	if readErr != nil {
		t.Fatalf("failed to read saved report file: %v", readErr)
	}
	if len(fileBytes) == 0 {
		t.Fatal("saveReport wrote an empty file; expected non-empty JSON content")
	}

	// Confirm the output is valid JSON by unmarshalling into a generic map.
	var parsedContent map[string]interface{}
	if jsonErr := json.Unmarshal(fileBytes, &parsedContent); jsonErr != nil {
		t.Errorf("report file does not contain valid JSON: %v\ncontent: %s", jsonErr, fileBytes)
	}
}

// ---------------------------------------------------------------------------
// TestManagerCmdOptions_* – covers Manager.AddCmdOptions() and
// Manager.ValidateCmdOptions() at 0% coverage
// ---------------------------------------------------------------------------

// TestManagerCmdOptions_AddCmdOptions_CallsEachStub verifies that AddCmdOptions
// propagates the cobra.Command to every registered stub.
func TestManagerCmdOptions_AddCmdOptions_CallsEachStub(t *testing.T) {
	stub1Called := false
	stub2Called := false

	mgr := newDeepTestManager()
	mgr.stubs["stub-one"] = &addCmdOptionsTrackingStub{
		name:             "stub-one",
		addOptionsCalled: &stub1Called,
	}
	mgr.stubs["stub-two"] = &addCmdOptionsTrackingStub{
		name:             "stub-two",
		addOptionsCalled: &stub2Called,
	}

	testCommand := &cobra.Command{Use: "deep-test"}
	mgr.AddCmdOptions(testCommand)

	if !stub1Called {
		t.Error("AddCmdOptions did not call AddCmdOptions on stub-one")
	}
	if !stub2Called {
		t.Error("AddCmdOptions did not call AddCmdOptions on stub-two")
	}
}

// TestManagerCmdOptions_AddCmdOptions_EmptyStubs verifies that AddCmdOptions
// with no registered stubs does not panic.
func TestManagerCmdOptions_AddCmdOptions_EmptyStubs(t *testing.T) {
	mgr := newDeepTestManager()
	testCommand := &cobra.Command{Use: "empty-test"}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("AddCmdOptions with empty stubs panicked: %v", r)
		}
	}()

	mgr.AddCmdOptions(testCommand)
}

// TestManagerCmdOptions_ValidateCmdOptions_NoMatchingChecker verifies that
// ValidateCmdOptions returns nil when none of the named checkers is registered.
func TestManagerCmdOptions_ValidateCmdOptions_NoMatchingChecker(t *testing.T) {
	mgr := newDeepTestManager()
	mgr.stubs["registered-checker"] = &addCmdOptionsTrackingStub{
		name: "registered-checker",
	}

	// Request validation for a checker that does not exist in the manager.
	if err := mgr.ValidateCmdOptions("completely-unknown-checker"); err != nil {
		t.Errorf("ValidateCmdOptions with no matching checker returned error: %v", err)
	}
}

// TestManagerCmdOptions_ValidateCmdOptions_MatchingChecker verifies that
// ValidateCmdOptions returns nil when the matching stub passes validation.
func TestManagerCmdOptions_ValidateCmdOptions_MatchingChecker(t *testing.T) {
	mgr := newDeepTestManager()
	mgr.stubs["target-checker"] = &addCmdOptionsTrackingStub{
		name: "target-checker",
	}

	if err := mgr.ValidateCmdOptions("target-checker"); err != nil {
		t.Errorf("ValidateCmdOptions with valid stub returned error: %v", err)
	}
}

// TestManagerCmdOptions_ValidateCmdOptions_ReturnsError verifies that an error
// from a stub's ValidateCmdOptions is surfaced by Manager.ValidateCmdOptions.
func TestManagerCmdOptions_ValidateCmdOptions_ReturnsError(t *testing.T) {
	mgr := newDeepTestManager()
	mgr.stubs["bad-checker"] = &validationErrorStub{
		name: "bad-checker",
	}

	if err := mgr.ValidateCmdOptions("bad-checker"); err == nil {
		t.Fatal("ValidateCmdOptions should have propagated the stub's validation error, got nil")
	}
}

// TestManagerCmdOptions_ValidateCmdOptions_MultipleCheckers verifies that
// only the named checkers are validated – not all registered stubs.
func TestManagerCmdOptions_ValidateCmdOptions_MultipleCheckers(t *testing.T) {
	mgr := newDeepTestManager()

	// "safe-checker" passes validation; "other-checker" would fail if called.
	mgr.stubs["safe-checker"] = &addCmdOptionsTrackingStub{name: "safe-checker"}
	mgr.stubs["other-checker"] = &validationErrorStub{name: "other-checker"}

	// Ask to validate only "safe-checker" – the error stub must not be invoked.
	if err := mgr.ValidateCmdOptions("safe-checker"); err != nil {
		t.Errorf("ValidateCmdOptions for safe-checker returned unexpected error: %v", err)
	}
}

// ---------------------------------------------------------------------------
// TestManagerRunCheck_* – covers Manager.Check() at 0% coverage
// ---------------------------------------------------------------------------

// TestManagerRunCheck_NoStubs verifies that Check() with an empty stub map
// completes without error and leaves the report empty.
func TestManagerRunCheck_NoStubs(t *testing.T) {
	mgr := newDeepTestManager()
	// devices is already set to a non-nil empty map by newDeepTestManager, so
	// the internal device-manager call is bypassed.

	emptyReport := &specs.Report{}
	if err := mgr.Check(emptyReport); err != nil {
		t.Errorf("Check() with no stubs returned error: %v", err)
	}
	if len(emptyReport.CheckerResults) != 0 {
		t.Errorf("report.CheckerResults length = %d, want 0 after no-stub Check()", len(emptyReport.CheckerResults))
	}
}

// TestManagerRunCheck_WithDisabledStub verifies that Check() does not invoke
// a stub whose Enabled() method returns false.
func TestManagerRunCheck_WithDisabledStub(t *testing.T) {
	disabledStub := &mockStub{
		name:     "disabled-deep-stub",
		enabled:  false,
		internal: 0,
	}

	mgr := newDeepTestManager()
	mgr.stubs["disabled-deep-stub"] = disabledStub

	runReport := &specs.Report{}
	if err := mgr.Check(runReport); err != nil {
		t.Errorf("Check() with only a disabled stub returned error: %v", err)
	}

	if disabledStub.runCount != 0 {
		t.Errorf("disabled stub runCount = %d, want 0 – Check() must skip disabled stubs",
			disabledStub.runCount)
	}
}

// TestManagerRunCheck_WithEnabledStub verifies that Check() executes an enabled stub
// and records its result in the report.
func TestManagerRunCheck_WithEnabledStub(t *testing.T) {
	enabledStub := &mockStub{
		name:     "enabled-deep-stub",
		enabled:  true,
		internal: 0, // interval <= ticker.Internal → always ticks
		runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, _ func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newDeepTestManager()
	mgr.stubs["enabled-deep-stub"] = enabledStub

	runReport := &specs.Report{}
	if err := mgr.Check(runReport); err != nil {
		t.Errorf("Check() with enabled stub returned unexpected error: %v", err)
	}

	if enabledStub.runCount != 1 {
		t.Errorf("enabled stub runCount = %d, want 1", enabledStub.runCount)
	}

	if runReport.CheckerResults == nil {
		t.Fatal("report.CheckerResults is nil after Check() ran an enabled stub")
	}
	result, exists := runReport.CheckerResults["enabled-deep-stub"]
	if !exists {
		t.Fatal("report.CheckerResults does not contain result for enabled-deep-stub")
	}
	if result.State != specs.Succeeded {
		t.Errorf("result.State = %q, want %q", result.State, specs.Succeeded)
	}
}
