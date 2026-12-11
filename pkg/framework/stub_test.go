// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"os"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
	"github.com/spf13/cobra"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// ---------------------------------------------------------------------------
// Mock types and helpers specific to stub_test.go
// ---------------------------------------------------------------------------

// mockCheckerRun implements CheckerRunInterface with a configurable runFn.
type mockCheckerRun struct {
	runFn func(
		items []*specs.CheckingItem,
		skipped []string,
		devices map[specs.DeviceType]*specs.DeviceList,
		acceptor *Acceptor,
	) *specs.Result
}

func (m *mockCheckerRun) Run(
	items []*specs.CheckingItem,
	skipped []string,
	devices map[specs.DeviceType]*specs.DeviceList,
	acceptor *Acceptor,
) *specs.Result {
	return m.runFn(items, skipped, devices, acceptor)
}

// mockCheckerNormalizeOnly implements only CheckerNormalizeCheckingItemInterface.
type mockCheckerNormalizeOnly struct {
	normalizeFn     func(items []*specs.CheckingItem) []*specs.CheckingItem
	normalizeCalled bool
}

func (m *mockCheckerNormalizeOnly) NormalizeCheckingItem(items []*specs.CheckingItem) []*specs.CheckingItem {
	m.normalizeCalled = true
	if m.normalizeFn != nil {
		return m.normalizeFn(items)
	}
	return items
}

// closeTrackingStub is a Stub implementation that tracks whether Close was called.
// Distinct from mockStub (defined in manager_test.go) by carrying a closeCalled field.
type closeTrackingStub struct {
	name        specs.CheckerName
	closeCalled bool
	mu          sync.Mutex
}

func (c *closeTrackingStub) Name() specs.CheckerName { return c.name }
func (c *closeTrackingStub) Enabled() bool           { return true }
func (c *closeTrackingStub) Init(_ *Handler, _ string, _ ...Option) error {
	return nil
}
func (c *closeTrackingStub) RunAfters() []specs.CheckerName { return nil }
func (c *closeTrackingStub) Run(
	_ map[specs.DeviceType]*specs.DeviceList,
	_ func([]*specs.CheckingItem, *Acceptor),
) *specs.Result {
	return &specs.Result{State: specs.Succeeded}
}
func (c *closeTrackingStub) GetCheckInterval() uint64       { return 0 }
func (c *closeTrackingStub) AddCmdOptions(_ *cobra.Command) {}
func (c *closeTrackingStub) ValidateCmdOptions() error      { return nil }
func (c *closeTrackingStub) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeCalled = true
}

// ---------------------------------------------------------------------------
// Package-level test helpers
// ---------------------------------------------------------------------------

// newStubWithCheckerImpl constructs a *stub directly (without Manager registration)
// wired to the given checker implementation and ready for unit testing.
func newStubWithCheckerImpl(checkerName specs.CheckerName, checkerImpl interface{}) *stub {
	s := &stub{
		dh:        &checkerHandler{},
		checker:   checkerImpl,
		name:      checkerName,
		runAfters: []specs.CheckerName{},
		lock:      new(sync.Mutex),
	}
	s.logger = logr.Discard()
	setupCheckerHandler(checkerImpl, s.dh)
	return s
}

// newTestHandlerWithItems builds a minimal Handler suitable for stub.Run / normalize tests.
// Passing nil for config uses a safe default.
func newTestHandlerWithItems(
	config *Config,
	checkingItems []*specs.CheckingItem,
	itemConfigs []*types.CheckItemConfig,
) *Handler {
	if config == nil {
		config = &Config{
			SQLiteDBPath: "/tmp/test.db",
		}
	}
	return &Handler{
		Config:             config,
		Cache:              NewCache(),
		totalCheckingItems: checkingItems,
		checkingItemConfig: itemConfigs,
	}
}

// newTestSQLiteDB opens a real, temporary SQLite database file.
// It registers a cleanup to remove the file when the test finishes.
func newTestSQLiteDB(t *testing.T) (*sql.DB, string) {
	t.Helper()

	tmpFile, err := os.CreateTemp("", "test-*.db")
	if err != nil {
		t.Fatalf("failed to create temp SQLite file: %v", err)
	}
	tmpFilePath := tmpFile.Name()
	tmpFile.Close()

	sqlDB, err := sql.Open("sqlite3", tmpFilePath)
	if err != nil {
		os.Remove(tmpFilePath)
		t.Fatalf("failed to open sqlite3 db at %q: %v", tmpFilePath, err)
	}
	return sqlDB, tmpFilePath
}

// ---------------------------------------------------------------------------
// Config tests
// ---------------------------------------------------------------------------

func TestNewConfig_ReturnsNonNilConfig(t *testing.T) {
	config := NewConfig()
	if config == nil {
		t.Fatal("NewConfig() returned nil")
	}
}

func TestNewConfig_HasZeroValueFields(t *testing.T) {
	config := NewConfig()

	if config.SQLiteDBPath != "" {
		t.Errorf("SQLiteDBPath = %q, want empty string on creation", config.SQLiteDBPath)
	}
	if config.LogLevel != 0 {
		t.Errorf("LogLevel = %d, want 0 on creation", config.LogLevel)
	}
	if config.ConfigPath != "" {
		t.Errorf("ConfigPath = %q, want empty string on creation", config.ConfigPath)
	}
}

func TestConfig_Validate_EmptySQLiteDBPath_ReturnsError(t *testing.T) {
	config := NewConfig()
	config.SQLiteDBPath = ""
	config.LogLevel = 0

	if err := config.Validate(); err == nil {
		t.Error("Validate() with empty SQLiteDBPath should return an error, got nil")
	}
}

func TestConfig_Validate_NegativeLogLevel_ReturnsError(t *testing.T) {
	config := NewConfig()
	config.SQLiteDBPath = "/tmp/test.db"
	config.LogLevel = -1

	if err := config.Validate(); err == nil {
		t.Error("Validate() with negative LogLevel should return an error, got nil")
	}
}

func TestConfig_Validate_ZeroLogLevel_Valid(t *testing.T) {
	config := NewConfig()
	config.SQLiteDBPath = "/tmp/test.db"
	config.LogLevel = 0

	if err := config.Validate(); err != nil {
		t.Errorf("Validate() with zero LogLevel returned unexpected error: %v", err)
	}
}

func TestConfig_Validate_PositiveLogLevel_Valid(t *testing.T) {
	config := NewConfig()
	config.SQLiteDBPath = "/tmp/test.db"
	config.LogLevel = 9

	if err := config.Validate(); err != nil {
		t.Errorf("Validate() with positive LogLevel returned unexpected error: %v", err)
	}
}

func TestConfig_Validate_MultipleInvalidFields_ReturnsFirstError(t *testing.T) {
	// Both fields are invalid; Validate() should short-circuit and return the first error.
	config := NewConfig()
	config.SQLiteDBPath = ""
	config.LogLevel = -5

	if err := config.Validate(); err == nil {
		t.Error("Validate() with both empty SQLiteDBPath and negative LogLevel should return an error")
	}
}

func TestConfig_AddCmdOptions_RegistersExpectedFlags(t *testing.T) {
	config := NewConfig()
	cmd := &cobra.Command{Use: "test"}

	config.AddCmdOptions(cmd)

	expectedFlagNames := []string{
		"SqliteDBPath",
		"LogLevel",
		"ConfigPath",
		"LogLevelFile",
		"Checker",
		"SkipCheckingItem",
	}
	for _, flagName := range expectedFlagNames {
		if cmd.Flags().Lookup(flagName) == nil {
			t.Errorf("AddCmdOptions() did not register expected flag %q", flagName)
		}
	}
}

func TestConfig_AddFlagSet_RegistersExpectedFlags(t *testing.T) {
	config := NewConfig()
	cmd := &cobra.Command{Use: "test"}

	config.AddFlagSet(cmd)

	expectedFlagNames := []string{
		"SqliteDBPath",
		"LogLevel",
		"ConfigPath",
		"LogLevelFile",
		"Checker",
		"SkipCheckingItem",
	}
	for _, flagName := range expectedFlagNames {
		if cmd.Flags().Lookup(flagName) == nil {
			t.Errorf("AddFlagSet() did not register expected flag %q", flagName)
		}
	}
}

func TestConfig_AddCmdOptions_SQLiteDBPath_DefaultValue(t *testing.T) {
	config := NewConfig()
	cmd := &cobra.Command{Use: "test"}
	config.AddCmdOptions(cmd)

	flag := cmd.Flags().Lookup("SqliteDBPath")
	if flag == nil {
		t.Fatal("SqliteDBPath flag not registered")
	}
	expectedDefault := "/etc/node-problem-detector-for-sail/db.sqlite3"
	if flag.DefValue != expectedDefault {
		t.Errorf("SqliteDBPath default = %q, want %q", flag.DefValue, expectedDefault)
	}
}

func TestConfig_AddCmdOptions_LogLevel_DefaultValue(t *testing.T) {
	config := NewConfig()
	cmd := &cobra.Command{Use: "test"}
	config.AddCmdOptions(cmd)

	flag := cmd.Flags().Lookup("LogLevel")
	if flag == nil {
		t.Fatal("LogLevel flag not registered")
	}
	if flag.DefValue != "0" {
		t.Errorf("LogLevel default = %q, want %q", flag.DefValue, "0")
	}
}

func TestConfig_AddCmdOptions_Checker_DefaultValue(t *testing.T) {
	config := NewConfig()
	cmd := &cobra.Command{Use: "test"}
	config.AddCmdOptions(cmd)

	flag := cmd.Flags().Lookup("Checker")
	if flag == nil {
		t.Fatal("Checker flag not registered")
	}
	// Default should contain "all"
	if flag.DefValue == "" {
		t.Error("Checker flag default should not be empty; expected it to contain 'all'")
	}
}

// ---------------------------------------------------------------------------
// DeviceManager tests
// ---------------------------------------------------------------------------

func TestNewDeviceManager_ReturnsNonNilManager(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, nil)

	if deviceManager == nil {
		t.Fatal("NewDeviceManager() returned nil")
	}
}

func TestNewDeviceManager_InternalFieldsInitialized(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, nil)

	if deviceManager.db == nil {
		t.Error("DeviceManager.db field should not be nil")
	}
	if deviceManager.table == nil {
		t.Error("DeviceManager.table field should not be nil")
	}
	if deviceManager.lock == nil {
		t.Error("DeviceManager.lock field should not be nil")
	}
}

func TestDeviceManager_Init_WithNoDetectors_Succeeds(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, nil)

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() with no detectors returned unexpected error: %v", err)
	}
}

func TestDeviceManager_Init_WithMockDetector_CallsDetector(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	detectorCallCount := 0
	mockDetector := func() (*specs.DeviceList, error) {
		detectorCallCount++
		return &specs.DeviceList{
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{},
		}, nil
	}

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, []func() (*specs.DeviceList, error){mockDetector})

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned unexpected error: %v", err)
	}
	if detectorCallCount != 1 {
		t.Errorf("mock detector called %d times during Init(), want 1", detectorCallCount)
	}
}

func TestDeviceManager_Init_MultipleMockDetectors_AllCalled(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	callCounts := [3]int{}
	detectors := []func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) { callCounts[0]++; return &specs.DeviceList{}, nil },
		func() (*specs.DeviceList, error) { callCounts[1]++; return &specs.DeviceList{}, nil },
		func() (*specs.DeviceList, error) { callCounts[2]++; return &specs.DeviceList{}, nil },
	}

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, detectors)

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned unexpected error: %v", err)
	}
	for i, count := range callCounts {
		if count != 1 {
			t.Errorf("detector[%d] called %d times, want 1", i, count)
		}
	}
}

func TestDeviceManager_GetDevices_EmptyAfterInitWithNoDetectors(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, nil)

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	devices, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned error: %v", err)
	}
	if len(devices) != 0 {
		t.Errorf("GetDevices() returned %d device types, want 0", len(devices))
	}
}

func TestDeviceManager_GetDevices_FullCycle_DevicePersistedAfterInit(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	gpuDevice := specs.Device{
		Id:   "1",
		UUID: "GPU-test-uuid-fullcycle",
		Type: specs.DeviceTypePPU,
	}

	mockDetector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{gpuDevice},
		}, nil
	}

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, []func() (*specs.DeviceList, error){mockDetector})

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	devices, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned error: %v", err)
	}

	gpuList, exists := devices[specs.DeviceTypePPU]
	if !exists {
		t.Fatal("GetDevices() returned no GPU device list after Init with GPU detector")
	}
	if len(gpuList.Devices) != 1 {
		t.Fatalf("GPU device list length = %d, want 1", len(gpuList.Devices))
	}
	if string(gpuList.Devices[0].UUID) != gpuDevice.UUID {
		t.Errorf("device UUID = %q, want %q", gpuList.Devices[0].UUID, gpuDevice.UUID)
	}
}

func TestDeviceManager_GetDevices_MultipleDevices_AllPresent(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	gpuDevices := []specs.Device{
		{Id: "0", UUID: "GPU-uuid-0", Type: specs.DeviceTypePPU},
		{Id: "1", UUID: "GPU-uuid-1", Type: specs.DeviceTypePPU},
		{Id: "2", UUID: "GPU-uuid-2", Type: specs.DeviceTypePPU},
	}

	mockDetector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type:    specs.DeviceTypePPU,
			Devices: gpuDevices,
		}, nil
	}

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, []func() (*specs.DeviceList, error){mockDetector})

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	devices, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned error: %v", err)
	}

	gpuList, exists := devices[specs.DeviceTypePPU]
	if !exists {
		t.Fatal("GPU device list not found")
	}
	if len(gpuList.Devices) != len(gpuDevices) {
		t.Errorf("GPU device list length = %d, want %d", len(gpuList.Devices), len(gpuDevices))
	}
}

func TestDeviceManager_addOrUpdate_NewDevice_IsInserted(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, nil)

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	newDevice := specs.Device{
		Id:   "99",
		UUID: "GPU-new-uuid-addorupdate",
		Type: specs.DeviceTypePPU,
	}

	tx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	emptyExistingDevices := map[specs.DeviceType]*specs.DeviceList{}
	if err := deviceManager.addOrUpdate(tx, newDevice, emptyExistingDevices); err != nil {
		tx.Rollback()
		t.Fatalf("addOrUpdate() for new device returned error: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("failed to commit transaction: %v", err)
	}

	devices, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() after addOrUpdate returned error: %v", err)
	}

	gpuList, exists := devices[specs.DeviceTypePPU]
	if !exists {
		t.Fatal("GPU device list not found after addOrUpdate()")
	}

	foundDevice := false
	for _, dev := range gpuList.Devices {
		if string(dev.UUID) == newDevice.UUID {
			foundDevice = true
			break
		}
	}
	if !foundDevice {
		t.Errorf("newly inserted device with UUID %q not found in GetDevices()", newDevice.UUID)
	}
}

func TestDeviceManager_addOrUpdate_ExistingDevice_UnchangedIsNoOp(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)
	defer sqlDB.Close()

	existingDevice := specs.Device{
		Id:   "5",
		UUID: "GPU-existing-uuid-noop",
		Type: specs.DeviceTypePPU,
	}

	mockDetector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{existingDevice},
		}, nil
	}

	logger := logr.Discard()
	deviceManager := NewDeviceManager(logger, sqlDB, []func() (*specs.DeviceList, error){mockDetector})

	if err := deviceManager.Init(); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	allDevices, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() returned error: %v", err)
	}

	tx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	// Re-add the same device – addOrUpdate should detect no change and be a no-op.
	if err := deviceManager.addOrUpdate(tx, existingDevice, allDevices); err != nil {
		tx.Rollback()
		t.Fatalf("addOrUpdate() for existing unchanged device returned error: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("failed to commit transaction: %v", err)
	}

	// After the no-op, device count should remain the same.
	devicesAfter, err := deviceManager.GetDevices()
	if err != nil {
		t.Fatalf("GetDevices() after second addOrUpdate returned error: %v", err)
	}
	if len(devicesAfter[specs.DeviceTypePPU].Devices) != 1 {
		t.Errorf("device count = %d after unchanged addOrUpdate, want 1",
			len(devicesAfter[specs.DeviceTypePPU].Devices))
	}
}

// ---------------------------------------------------------------------------
// stub.Run tests
// ---------------------------------------------------------------------------

func TestStub_Run_DisabledChecker_ReturnsSkippedWithoutCallingRun(t *testing.T) {
	runInvoked := false
	mockRun := &mockCheckerRun{
		runFn: func(_ []*specs.CheckingItem, _ []string, _ map[specs.DeviceType]*specs.DeviceList, _ *Acceptor) *specs.Result {
			runInvoked = true
			return &specs.Result{State: specs.Succeeded}
		},
	}

	// Register via NewChecker then access the stub directly.
	mgr := newTestManager()
	checkerName := specs.CheckerName("disabled-run-checker")

	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName), WithDisabled()); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub := mgr.stubs[checkerName]
	if registeredStub == nil {
		t.Fatalf("checker %q not found in manager stubs", checkerName)
	}

	testHandler := newTestHandlerWithItems(nil, nil, nil)
	if err := registeredStub.Init(testHandler, ""); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	reportCalled := false
	result := registeredStub.Run(nil, func(_ []*specs.CheckingItem, _ *Acceptor) {
		reportCalled = true
	})

	if result == nil {
		t.Fatal("Run() returned nil result for disabled checker")
	}
	if result.State != specs.Skipped {
		t.Errorf("Run() state = %q, want %q for disabled checker", result.State, specs.Skipped)
	}
	if runInvoked {
		t.Error("Run() invoked the checker's Run method even though the checker is disabled")
	}
	if reportCalled {
		t.Error("Run() called updateReport callback even though the checker is disabled")
	}
}

func TestStub_Run_EnabledChecker_InvokesMockCheckerRun(t *testing.T) {
	checkerName := specs.CheckerName("enabled-run-checker")

	checkingItem := &specs.CheckingItem{
		Id:       "run-item-1",
		Name:     "run-item-1",
		Type:     "test-type",
		Checkers: []specs.CheckerName{checkerName},
	}

	var capturedItems []*specs.CheckingItem
	mockRun := &mockCheckerRun{
		runFn: func(items []*specs.CheckingItem, _ []string, _ map[specs.DeviceType]*specs.DeviceList, _ *Acceptor) *specs.Result {
			capturedItems = items
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newTestManager()
	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName)); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub := mgr.stubs[checkerName]
	testHandler := newTestHandlerWithItems(
		&Config{SQLiteDBPath: "/tmp/test.db"},
		[]*specs.CheckingItem{checkingItem},
		nil,
	)
	if err := registeredStub.Init(testHandler, ""); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	result := registeredStub.Run(nil, func(_ []*specs.CheckingItem, _ *Acceptor) {})

	if result == nil {
		t.Fatal("Run() returned nil result")
	}
	if result.State != specs.Succeeded {
		t.Errorf("Run() state = %q, want %q", result.State, specs.Succeeded)
	}
	// The checker should receive the one matching item.
	if len(capturedItems) != 1 {
		t.Errorf("mockCheckerRun received %d items, want 1", len(capturedItems))
	}
}

func TestStub_Run_CheckerNameFilter_OnlyMatchingItemsPassedToRun(t *testing.T) {
	checkerName := specs.CheckerName("filter-run-checker")

	matchingItem := &specs.CheckingItem{
		Id:       "matching",
		Name:     "matching",
		Type:     "test",
		Checkers: []specs.CheckerName{checkerName},
	}
	nonMatchingItem := &specs.CheckingItem{
		Id:       "non-matching",
		Name:     "non-matching",
		Type:     "test",
		Checkers: []specs.CheckerName{"other-checker"},
	}

	var capturedItemCount int
	mockRun := &mockCheckerRun{
		runFn: func(items []*specs.CheckingItem, _ []string, _ map[specs.DeviceType]*specs.DeviceList, _ *Acceptor) *specs.Result {
			capturedItemCount = len(items)
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newTestManager()
	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName)); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub := mgr.stubs[checkerName]
	testHandler := newTestHandlerWithItems(
		&Config{SQLiteDBPath: "/tmp/test.db"},
		[]*specs.CheckingItem{matchingItem, nonMatchingItem},
		nil,
	)
	if err := registeredStub.Init(testHandler, ""); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	registeredStub.Run(nil, func(_ []*specs.CheckingItem, _ *Acceptor) {})

	if capturedItemCount != 1 {
		t.Errorf("Run() passed %d items to the checker, want 1 (only the matching item)", capturedItemCount)
	}
}

func TestStub_Run_SkippedCheckingItems_ItemMarkedDisabledBeforeRunCall(t *testing.T) {
	checkerName := specs.CheckerName("skip-run-checker")
	skippedItemName := "item-that-should-be-skipped"

	checkingItem := &specs.CheckingItem{
		Id:       "skip-test-item",
		Name:     skippedItemName,
		Type:     "test",
		Checkers: []specs.CheckerName{checkerName},
	}

	var capturedItems []*specs.CheckingItem
	mockRun := &mockCheckerRun{
		runFn: func(items []*specs.CheckingItem, _ []string, _ map[specs.DeviceType]*specs.DeviceList, _ *Acceptor) *specs.Result {
			capturedItems = items
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newTestManager()
	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName)); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub := mgr.stubs[checkerName]
	testHandler := newTestHandlerWithItems(
		&Config{
			SQLiteDBPath:         "/tmp/test.db",
			SkippedCheckingItems: []string{skippedItemName},
		},
		[]*specs.CheckingItem{checkingItem},
		nil,
	)
	if err := registeredStub.Init(testHandler, ""); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	registeredStub.Run(nil, func(_ []*specs.CheckingItem, _ *Acceptor) {})

	for _, item := range capturedItems {
		if item.Name == skippedItemName && !item.Disabled {
			t.Errorf("item %q should have Disabled=true because it is listed in SkippedCheckingItems", skippedItemName)
		}
	}
}

func TestStub_Run_UpdateReportCallback_IsInvoked(t *testing.T) {
	checkerName := specs.CheckerName("report-callback-checker")

	mockRun := &mockCheckerRun{
		runFn: func(_ []*specs.CheckingItem, _ []string, _ map[specs.DeviceType]*specs.DeviceList, _ *Acceptor) *specs.Result {
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newTestManager()
	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName)); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub := mgr.stubs[checkerName]
	testHandler := newTestHandlerWithItems(
		&Config{SQLiteDBPath: "/tmp/test.db"},
		nil, // no checking items
		nil,
	)
	if err := registeredStub.Init(testHandler, ""); err != nil {
		t.Fatalf("Init() returned error: %v", err)
	}

	reportCallbackInvoked := false
	registeredStub.Run(nil, func(_ []*specs.CheckingItem, _ *Acceptor) {
		reportCallbackInvoked = true
	})

	if !reportCallbackInvoked {
		t.Error("Run() did not invoke the updateReport callback")
	}
}

// ---------------------------------------------------------------------------
// stub.normalize tests
// ---------------------------------------------------------------------------

func TestStub_Normalize_InvokesCheckerNormalizeCheckingItem(t *testing.T) {
	checkerName := specs.CheckerName("normalize-invoke-checker")

	mockNorm := &mockCheckerNormalizeOnly{
		normalizeFn: func(items []*specs.CheckingItem) []*specs.CheckingItem {
			return items
		},
	}

	s := newStubWithCheckerImpl(checkerName, mockNorm)
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{},
			Failed:    []*specs.CheckingItem{},
			Skipped:   []*specs.CheckingItem{},
		},
	}

	_ = s.normalize([]*specs.CheckingItem{}, []string{}, acceptor)

	if !mockNorm.normalizeCalled {
		t.Error("normalize() did not call checkerHandler.NormalizeCheckingItem")
	}
}

func TestStub_Normalize_MergesSucceededAndFailedItemsFromAcceptor(t *testing.T) {
	checkerName := specs.CheckerName("normalize-merge-checker")

	s := newStubWithCheckerImpl(checkerName, &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	succeededItem := &specs.CheckingItem{
		Id:   "succ-1",
		Name: "succ-1",
		Type: "test",
		Status: specs.CheckingItemStatus{
			State:      specs.CheckingItemStateSucceeded,
			DetectedAt: 1000,
		},
	}
	failedItem := &specs.CheckingItem{
		Id:   "fail-1",
		Name: "fail-1",
		Type: "test",
		Status: specs.CheckingItemStatus{
			State:      specs.CheckingItemStateFailed,
			DetectedAt: 1001,
		},
	}

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{succeededItem},
			Failed:    []*specs.CheckingItem{failedItem},
			Skipped:   []*specs.CheckingItem{},
		},
	}

	normalizedItems := s.normalize([]*specs.CheckingItem{}, []string{}, acceptor)

	if len(normalizedItems) != 2 {
		t.Errorf("normalize() returned %d items, want 2 (one succeeded + one failed)", len(normalizedItems))
	}
}

func TestStub_Normalize_UnreportedItemsSetToSucceeded(t *testing.T) {
	checkerName := specs.CheckerName("normalize-others-checker")

	s := newStubWithCheckerImpl(checkerName, &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	// An item that is in `total` but not reported via acceptor.
	unreportedItem := &specs.CheckingItem{
		Id:   "unreported-1",
		Name: "unreported-1",
		Type: "test",
		Status: specs.CheckingItemStatus{
			DetectedAt: 2000,
		},
	}

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{},
			Failed:    []*specs.CheckingItem{},
			Skipped:   []*specs.CheckingItem{},
		},
	}

	normalizedItems := s.normalize([]*specs.CheckingItem{unreportedItem}, []string{}, acceptor)

	if len(normalizedItems) != 1 {
		t.Fatalf("normalize() returned %d items, want 1", len(normalizedItems))
	}
	if normalizedItems[0].Status.State != specs.CheckingItemStateSucceeded {
		t.Errorf("unreported item state = %q, want %q",
			normalizedItems[0].Status.State, specs.CheckingItemStateSucceeded)
	}
}

func TestStub_Normalize_SkippedItemsExcludedFromResult(t *testing.T) {
	checkerName := specs.CheckerName("normalize-skipped-checker")
	skippedItemName := "skipped-item"

	s := newStubWithCheckerImpl(checkerName, &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	skippedItem := &specs.CheckingItem{
		Id:   "skipped-1",
		Name: skippedItemName,
		Type: "test",
		Status: specs.CheckingItemStatus{
			DetectedAt: 3000,
		},
	}

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{},
			Failed:    []*specs.CheckingItem{},
			Skipped:   []*specs.CheckingItem{},
		},
	}

	// The item name is listed as a skipped item.
	normalizedItems := s.normalize(
		[]*specs.CheckingItem{skippedItem},
		[]string{skippedItemName},
		acceptor,
	)

	for _, item := range normalizedItems {
		if item.Name == skippedItemName {
			t.Errorf("skipped item %q should not appear in normalize() output", skippedItemName)
		}
	}
}

// ---------------------------------------------------------------------------
// updateCheckingItemConfig tests
// ---------------------------------------------------------------------------

func TestStub_UpdateCheckingItemConfig_OverridesArgsFromConfig(t *testing.T) {
	s := newStubWithCheckerImpl("args-override-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{
		Name: "args-test-item",
		Args: map[string]string{
			"existingEntry": "originalValue",
		},
	}

	itemConfig := &types.CheckItemConfig{
		Name:    "args-test-item",
		Enabled: true,
		Args: map[string]string{
			"existingEntry": "overriddenValue",
			"newEntry":      "addedValue",
		},
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{itemConfig}, skippedMap)

	if targetItem.Args["existingEntry"] != "overriddenValue" {
		t.Errorf("Args[existingEntry] = %q, want %q", targetItem.Args["existingEntry"], "overriddenValue")
	}
	if targetItem.Args["newEntry"] != "addedValue" {
		t.Errorf("Args[newEntry] = %q, want %q", targetItem.Args["newEntry"], "addedValue")
	}
}

func TestStub_UpdateCheckingItemConfig_DisabledConfig_MarksItemDisabledAndAddsToSkipped(t *testing.T) {
	s := newStubWithCheckerImpl("disable-config-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{
		Name:     "disable-test-item",
		Disabled: false,
	}

	itemConfig := &types.CheckItemConfig{
		Name:    "disable-test-item",
		Enabled: false,
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{itemConfig}, skippedMap)

	if !targetItem.Disabled {
		t.Error("item.Disabled should be true when config.Enabled is false")
	}
	if !skippedMap["disable-test-item"] {
		t.Error("item name should be added to skippedMap when config.Enabled is false")
	}
}

func TestStub_UpdateCheckingItemConfig_EnabledConfig_ItemNotDisabled(t *testing.T) {
	s := newStubWithCheckerImpl("enable-config-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{
		Name:     "enable-test-item",
		Disabled: false,
	}

	itemConfig := &types.CheckItemConfig{
		Name:    "enable-test-item",
		Enabled: true,
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{itemConfig}, skippedMap)

	if targetItem.Disabled {
		t.Error("item.Disabled should remain false when config.Enabled is true")
	}
	if skippedMap["enable-test-item"] {
		t.Error("item should NOT be in skippedMap when config.Enabled is true")
	}
}

func TestStub_UpdateCheckingItemConfig_NoMatchingConfig_ItemUnchanged(t *testing.T) {
	s := newStubWithCheckerImpl("no-match-config-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{
		Name:     "target-item",
		Disabled: false,
		Args:     map[string]string{"key": "original"},
	}

	nonMatchingConfig := &types.CheckItemConfig{
		Name:    "completely-different-item",
		Enabled: false,
		Args:    map[string]string{"key": "should-not-apply"},
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{nonMatchingConfig}, skippedMap)

	if targetItem.Disabled {
		t.Error("item.Disabled should remain false when no matching config is found")
	}
	if targetItem.Args["key"] != "original" {
		t.Errorf("Args[key] = %q, want %q (non-matching config must not modify args)",
			targetItem.Args["key"], "original")
	}
}

func TestStub_UpdateCheckingItemConfig_NilArgs_InitializedBeforeArgsMerge(t *testing.T) {
	s := newStubWithCheckerImpl("nil-args-config-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{
		Name: "nil-args-item",
		Args: nil,
	}

	itemConfig := &types.CheckItemConfig{
		Name:    "nil-args-item",
		Enabled: true,
		Args:    map[string]string{"injectedKey": "injectedValue"},
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{itemConfig}, skippedMap)

	if targetItem.Args == nil {
		t.Fatal("item.Args should not be nil after updateCheckingItemConfig (must be initialized)")
	}
	if targetItem.Args["injectedKey"] != "injectedValue" {
		t.Errorf("Args[injectedKey] = %q, want %q", targetItem.Args["injectedKey"], "injectedValue")
	}
}

func TestStub_UpdateCheckingItemConfig_NotifyActionsApplied(t *testing.T) {
	s := newStubWithCheckerImpl("notify-actions-checker", &minimalCheckerImpl{})
	s.handler = newTestHandlerWithItems(nil, nil, nil)

	targetItem := &specs.CheckingItem{Name: "notify-item"}

	itemConfig := &types.CheckItemConfig{
		Name:    "notify-item",
		Enabled: true,
		Actions: types.CheckItemActions{
			Notify:    types.EventPolicy{Enabled: true},
			Condition: types.ConditionPolicy{Enabled: true},
		},
	}

	skippedMap := map[string]bool{}
	s.updateCheckingItemConfig(targetItem, []*types.CheckItemConfig{itemConfig}, skippedMap)

	if !targetItem.SuggestedActions.Notification.Events.Enabled {
		t.Error("SuggestedActions.Notification.Events.Enabled should be true after applying config")
	}
	if !targetItem.SuggestedActions.Notification.Conditions.Enabled {
		t.Error("SuggestedActions.Notification.Conditions.Enabled should be true after applying config")
	}
}

// ---------------------------------------------------------------------------
// Manager.Close tests
// ---------------------------------------------------------------------------

func TestManager_Close_InvokesCloseOnAllStubs(t *testing.T) {
	mgr := newTestManager()

	tracker1 := &closeTrackingStub{name: "close-tracker-1"}
	tracker2 := &closeTrackingStub{name: "close-tracker-2"}
	mgr.stubs["close-tracker-1"] = tracker1
	mgr.stubs["close-tracker-2"] = tracker2

	// handler must not be nil (Close dereferences it).
	mgr.handler = &Handler{Config: &Config{}}

	mgr.Close()

	if !tracker1.closeCalled {
		t.Error("Close() did not call Close() on stub close-tracker-1")
	}
	if !tracker2.closeCalled {
		t.Error("Close() did not call Close() on stub close-tracker-2")
	}
}

func TestManager_Close_SetsStubsMapToNil(t *testing.T) {
	mgr := newTestManager()
	mgr.stubs["a-checker"] = &closeTrackingStub{name: "a-checker"}
	mgr.handler = &Handler{Config: &Config{}}

	mgr.Close()

	if mgr.stubs != nil {
		t.Error("Close() should set manager.stubs to nil")
	}
}

func TestManager_Close_WithEmptyStubs_DoesNotPanic(t *testing.T) {
	mgr := newTestManager()
	mgr.handler = &Handler{Config: &Config{}}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Close() panicked with empty stubs map: %v", r)
		}
	}()

	mgr.Close()
}

func TestManager_Close_WithDBHandle_ClosesAndNilsDB(t *testing.T) {
	sqlDB, tmpPath := newTestSQLiteDB(t)
	defer os.Remove(tmpPath)

	mgr := newTestManager()
	mgr.handler = &Handler{
		Config: &Config{},
		DB:     sqlDB,
	}

	mgr.Close()

	if mgr.handler.DB != nil {
		t.Error("Close() should set handler.DB to nil after closing the database")
	}
}

func TestManager_Close_WithNilDB_DoesNotPanic(t *testing.T) {
	mgr := newTestManager()
	mgr.handler = &Handler{
		Config: &Config{},
		DB:     nil,
	}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Close() panicked with nil DB: %v", r)
		}
	}()

	mgr.Close()
}

// ---------------------------------------------------------------------------
// saveReport (package-level function) tests
// ---------------------------------------------------------------------------

func TestSaveReport_CreatesFileAtGivenPath(t *testing.T) {
	tmpDir := t.TempDir()
	reportFilePath := tmpDir + "/report.json"

	if err := saveReport(&specs.Report{}, reportFilePath); err != nil {
		t.Fatalf("saveReport() returned unexpected error: %v", err)
	}

	if _, err := os.Stat(reportFilePath); os.IsNotExist(err) {
		t.Fatalf("saveReport() did not create file at %q", reportFilePath)
	}
}

func TestSaveReport_CreatesIntermediateDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	deepPath := tmpDir + "/level1/level2/level3/report.json"

	if err := saveReport(&specs.Report{}, deepPath); err != nil {
		t.Fatalf("saveReport() returned error when target directory doesn't exist: %v", err)
	}

	if _, err := os.Stat(deepPath); os.IsNotExist(err) {
		t.Fatalf("saveReport() did not create file at %q after mkdir", deepPath)
	}
}

func TestSaveReport_WritesNonEmptyJSON(t *testing.T) {
	tmpDir := t.TempDir()
	reportFilePath := tmpDir + "/nonempty-report.json"

	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			"test-checker": {State: specs.Succeeded},
		},
	}

	if err := saveReport(report, reportFilePath); err != nil {
		t.Fatalf("saveReport() returned error: %v", err)
	}

	content, err := os.ReadFile(reportFilePath)
	if err != nil {
		t.Fatalf("failed to read saved report file: %v", err)
	}
	if len(content) == 0 {
		t.Error("saveReport() wrote an empty file; expected non-empty JSON content")
	}
}

func TestSaveReport_EmptyReport_StillWritesFile(t *testing.T) {
	tmpDir := t.TempDir()
	reportFilePath := tmpDir + "/empty-report.json"

	if err := saveReport(&specs.Report{}, reportFilePath); err != nil {
		t.Fatalf("saveReport() returned error for empty report: %v", err)
	}

	info, err := os.Stat(reportFilePath)
	if err != nil {
		t.Fatalf("stat on report file failed: %v", err)
	}
	if info.Size() == 0 {
		t.Error("saveReport() wrote zero bytes for an empty Report{}")
	}
}

// ---------------------------------------------------------------------------
// Manager.GetCheckerNames supplementary tests
// ---------------------------------------------------------------------------

func TestManager_GetCheckerNames_AfterClose_ReturnsEmpty(t *testing.T) {
	mgr := newTestManager()

	if err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName("checker-before-close")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	mgr.handler = &Handler{Config: &Config{}}
	mgr.Close()

	// After Close(), stubs is nil; GetCheckerNames should return empty slice (not panic).
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("GetCheckerNames() panicked after Close(): %v", r)
		}
	}()

	names := mgr.GetCheckerNames()
	if len(names) != 0 {
		t.Errorf("GetCheckerNames() after Close() returned %d names, want 0", len(names))
	}
}
