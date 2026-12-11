// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// ---------------------------------------------------------------------------
// TestNewTicker
// ---------------------------------------------------------------------------

func TestNewTicker_InitializesAllFields(t *testing.T) {
	internalInterval := uint64(5)
	ticker := NewTicker(internalInterval)

	if ticker == nil {
		t.Fatal("NewTicker() returned nil")
	}
	if ticker.Internal != internalInterval {
		t.Errorf("Internal = %d, want %d", ticker.Internal, internalInterval)
	}
	if ticker.Current != 0 {
		t.Errorf("Current = %d on creation, want 0", ticker.Current)
	}
	if ticker.Last == nil {
		t.Error("Last map should be initialized, got nil")
	}
	if len(ticker.Last) != 0 {
		t.Errorf("Last map should be empty on creation, got %d entries", len(ticker.Last))
	}
}

func TestNewTicker_ZeroInternalInterval(t *testing.T) {
	ticker := NewTicker(0)
	if ticker == nil {
		t.Fatal("NewTicker(0) returned nil")
	}
	if ticker.Internal != 0 {
		t.Errorf("Internal = %d, want 0", ticker.Internal)
	}
}

func TestNewTicker_LargeInternalInterval(t *testing.T) {
	largeInterval := uint64(3600)
	ticker := NewTicker(largeInterval)
	if ticker.Internal != largeInterval {
		t.Errorf("Internal = %d, want %d", ticker.Internal, largeInterval)
	}
}

// ---------------------------------------------------------------------------
// TestTicker_Tick
// ---------------------------------------------------------------------------

func TestTicker_Tick_IncrementsCurrentByOne(t *testing.T) {
	ticker := NewTicker(3)
	initialCurrent := ticker.Current

	ticker.Tick()

	if ticker.Current != initialCurrent+1 {
		t.Errorf("Current = %d after one Tick(), want %d", ticker.Current, initialCurrent+1)
	}
}

func TestTicker_Tick_MultipleCallsAccumulate(t *testing.T) {
	ticker := NewTicker(3)
	numTicks := 10

	for i := 0; i < numTicks; i++ {
		ticker.Tick()
	}

	if ticker.Current != uint64(numTicks) {
		t.Errorf("Current = %d after %d ticks, want %d", ticker.Current, numTicks, numTicks)
	}
}

func TestTicker_Tick_IsThreadSafe(t *testing.T) {
	ticker := NewTicker(1)
	numGoroutines := 100
	var wg sync.WaitGroup

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker.Tick()
		}()
	}
	wg.Wait()

	if ticker.Current != uint64(numGoroutines) {
		t.Errorf("Current = %d after %d concurrent Tick() calls, want %d",
			ticker.Current, numGoroutines, numGoroutines)
	}
}

func TestTicker_Tick_DoesNotAffectLastMap(t *testing.T) {
	ticker := NewTicker(3)
	checkerName := specs.CheckerName("some-checker")

	// Register a checker in the Last map
	ticker.ShouldTick(checkerName, 10)
	lastBeforeTick := ticker.Last[checkerName]

	ticker.Tick()

	// Tick() must increment Current but must NOT touch the Last map
	if ticker.Last[checkerName] != lastBeforeTick {
		t.Errorf("Tick() modified Last[%q] from %d to %d; Tick() should not touch Last",
			checkerName, lastBeforeTick, ticker.Last[checkerName])
	}
}

// ---------------------------------------------------------------------------
// TestAcceptor
// ---------------------------------------------------------------------------

func TestAcceptor_ZeroValueFieldsAreNil(t *testing.T) {
	acceptor := &Acceptor{}

	if acceptor.Data != nil {
		t.Errorf("Acceptor.Data should be nil by default, got %v", acceptor.Data)
	}
	if acceptor.CheckingItems != nil {
		t.Error("Acceptor.CheckingItems should be nil by default")
	}
}

func TestAcceptor_StoresArbitraryDataPayload(t *testing.T) {
	testData := map[string]string{
		"gpu-id":  "0",
		"xid-err": "79",
	}

	acceptor := &Acceptor{Data: testData}

	typedData, ok := acceptor.Data.(map[string]string)
	if !ok {
		t.Fatal("Acceptor.Data type assertion to map[string]string failed")
	}
	if typedData["gpu-id"] != "0" {
		t.Errorf("Data[gpu-id] = %q, want %q", typedData["gpu-id"], "0")
	}
	if typedData["xid-err"] != "79" {
		t.Errorf("Data[xid-err] = %q, want %q", typedData["xid-err"], "79")
	}
}

func TestAcceptor_WithCheckSummaryAllSlicesPopulated(t *testing.T) {
	succeededItem := &specs.CheckingItem{
		Id:     "item-ok",
		Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded},
	}
	failedItem := &specs.CheckingItem{
		Id:     "item-fail",
		Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed},
	}
	skippedItem := &specs.CheckingItem{
		Id:     "item-skip",
		Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSkipped},
	}

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{succeededItem},
			Failed:    []*specs.CheckingItem{failedItem},
			Skipped:   []*specs.CheckingItem{skippedItem},
		},
	}

	if len(acceptor.CheckingItems.Succeeded) != 1 || acceptor.CheckingItems.Succeeded[0].Id != "item-ok" {
		t.Errorf("Succeeded[0].Id = %q, want %q", acceptor.CheckingItems.Succeeded[0].Id, "item-ok")
	}
	if len(acceptor.CheckingItems.Failed) != 1 || acceptor.CheckingItems.Failed[0].Id != "item-fail" {
		t.Errorf("Failed[0].Id = %q, want %q", acceptor.CheckingItems.Failed[0].Id, "item-fail")
	}
	if len(acceptor.CheckingItems.Skipped) != 1 || acceptor.CheckingItems.Skipped[0].Id != "item-skip" {
		t.Errorf("Skipped[0].Id = %q, want %q", acceptor.CheckingItems.Skipped[0].Id, "item-skip")
	}
}

func TestAcceptor_BothDataAndCheckingItemsSetTogether(t *testing.T) {
	extraInfo := map[string]int{"error-code": 404}
	summary := &CheckSummary{
		Failed: []*specs.CheckingItem{{Id: "device-0"}},
	}

	acceptor := &Acceptor{
		Data:          extraInfo,
		CheckingItems: summary,
	}

	if acceptor.Data == nil {
		t.Error("Acceptor.Data should not be nil")
	}
	if acceptor.CheckingItems == nil {
		t.Error("Acceptor.CheckingItems should not be nil")
	}
	if len(acceptor.CheckingItems.Failed) != 1 {
		t.Errorf("Failed count = %d, want 1", len(acceptor.CheckingItems.Failed))
	}
}

// ---------------------------------------------------------------------------
// TestCheckSummary
// ---------------------------------------------------------------------------

func TestCheckSummary_ZeroValueHasEmptySlices(t *testing.T) {
	summary := &CheckSummary{}

	if summary.Succeeded != nil && len(summary.Succeeded) != 0 {
		t.Errorf("Succeeded should be empty, got %d items", len(summary.Succeeded))
	}
	if summary.Failed != nil && len(summary.Failed) != 0 {
		t.Errorf("Failed should be empty, got %d items", len(summary.Failed))
	}
	if summary.Skipped != nil && len(summary.Skipped) != 0 {
		t.Errorf("Skipped should be empty, got %d items", len(summary.Skipped))
	}
}

func TestCheckSummary_ThreeSlicesAreIndependent(t *testing.T) {
	item1 := &specs.CheckingItem{Id: "s-item"}
	item2 := &specs.CheckingItem{Id: "f-item"}
	item3 := &specs.CheckingItem{Id: "k-item"}

	summary := &CheckSummary{
		Succeeded: []*specs.CheckingItem{item1},
		Failed:    []*specs.CheckingItem{item2},
		Skipped:   []*specs.CheckingItem{item3},
	}

	if summary.Succeeded[0] != item1 {
		t.Error("Succeeded[0] pointer mismatch")
	}
	if summary.Failed[0] != item2 {
		t.Error("Failed[0] pointer mismatch")
	}
	if summary.Skipped[0] != item3 {
		t.Error("Skipped[0] pointer mismatch")
	}

	// Adding to one slice must not affect the others
	extraItem := &specs.CheckingItem{Id: "extra"}
	summary.Succeeded = append(summary.Succeeded, extraItem)

	if len(summary.Failed) != 1 {
		t.Errorf("Failed length changed after appending to Succeeded: got %d, want 1", len(summary.Failed))
	}
	if len(summary.Skipped) != 1 {
		t.Errorf("Skipped length changed after appending to Succeeded: got %d, want 1", len(summary.Skipped))
	}
}

func TestCheckSummary_MultipleItemsPerSlice(t *testing.T) {
	items := make([]*specs.CheckingItem, 5)
	for i := range items {
		items[i] = &specs.CheckingItem{Id: specs.CheckingItemId("item-" + string(rune('0'+i)))}
	}

	summary := &CheckSummary{
		Succeeded: items[:2],
		Failed:    items[2:4],
		Skipped:   items[4:],
	}

	if len(summary.Succeeded) != 2 {
		t.Errorf("Succeeded count = %d, want 2", len(summary.Succeeded))
	}
	if len(summary.Failed) != 2 {
		t.Errorf("Failed count = %d, want 2", len(summary.Failed))
	}
	if len(summary.Skipped) != 1 {
		t.Errorf("Skipped count = %d, want 1", len(summary.Skipped))
	}
}

// ---------------------------------------------------------------------------
// TestManager_GetCheckerNames
// ---------------------------------------------------------------------------

func TestManager_GetCheckerNames_EmptyManagerReturnsEmptySlice(t *testing.T) {
	mgr := newTestManager()

	checkerNames := mgr.GetCheckerNames()
	if len(checkerNames) != 0 {
		t.Errorf("GetCheckerNames() on empty manager returned %d names, want 0", len(checkerNames))
	}
}

func TestManager_GetCheckerNames_ReturnsAllRegisteredNames(t *testing.T) {
	mgr := newTestManager()

	registeredNames := []specs.CheckerName{"checker-alpha", "checker-beta", "checker-gamma"}
	for _, checkerName := range registeredNames {
		if err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName(checkerName)); err != nil {
			t.Fatalf("NewChecker(%q) returned error: %v", checkerName, err)
		}
	}

	returnedNames := mgr.GetCheckerNames()

	if len(returnedNames) != len(registeredNames) {
		t.Errorf("GetCheckerNames() returned %d names, want %d", len(returnedNames), len(registeredNames))
	}

	nameSet := make(map[string]bool, len(returnedNames))
	for _, name := range returnedNames {
		nameSet[name] = true
	}
	for _, expectedName := range registeredNames {
		if !nameSet[string(expectedName)] {
			t.Errorf("GetCheckerNames() did not include expected name %q", expectedName)
		}
	}
}

func TestManager_GetCheckerNames_SingleChecker(t *testing.T) {
	mgr := newTestManager()
	if err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName("only-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	returnedNames := mgr.GetCheckerNames()
	if len(returnedNames) != 1 {
		t.Fatalf("GetCheckerNames() returned %d names, want 1", len(returnedNames))
	}
	if returnedNames[0] != "only-checker" {
		t.Errorf("GetCheckerNames()[0] = %q, want %q", returnedNames[0], "only-checker")
	}
}

// ---------------------------------------------------------------------------
// TestManager_AddCheckingItems
// ---------------------------------------------------------------------------

func TestManager_AddCheckingItems_ReturnsSameManagerInstance(t *testing.T) {
	mgr := newTestManager()

	checkingItems := []*specs.CheckingItem{{Id: "item-1"}}
	returnedMgr := mgr.AddCheckingItems(checkingItems)

	if returnedMgr != mgr {
		t.Error("AddCheckingItems() should return the same *Manager instance (fluent API)")
	}
}

func TestManager_AddCheckingItems_StoresClonedItems(t *testing.T) {
	mgr := newTestManager()

	checkingItems := []*specs.CheckingItem{
		{Id: "item-a"},
		{Id: "item-b"},
	}

	mgr.AddCheckingItems(checkingItems)

	if len(mgr.checkingItems) != len(checkingItems) {
		t.Errorf("checkingItems length = %d, want %d after AddCheckingItems()",
			len(mgr.checkingItems), len(checkingItems))
	}
}

func TestManager_AddCheckingItems_EmptyListIsNoop(t *testing.T) {
	mgr := newTestManager()
	initialCount := len(mgr.checkingItems)

	returnedMgr := mgr.AddCheckingItems([]*specs.CheckingItem{})

	if returnedMgr != mgr {
		t.Error("AddCheckingItems([]) should return the same *Manager instance")
	}
	if len(mgr.checkingItems) != initialCount {
		t.Errorf("checkingItems length changed from %d to %d after empty AddCheckingItems()",
			initialCount, len(mgr.checkingItems))
	}
}

func TestManager_AddCheckingItems_AppendsToPreviousItems(t *testing.T) {
	mgr := newTestManager()

	firstBatch := []*specs.CheckingItem{{Id: "first-item"}}
	secondBatch := []*specs.CheckingItem{{Id: "second-item"}, {Id: "third-item"}}

	mgr.AddCheckingItems(firstBatch)
	mgr.AddCheckingItems(secondBatch)

	expectedTotal := len(firstBatch) + len(secondBatch)
	if len(mgr.checkingItems) != expectedTotal {
		t.Errorf("checkingItems length = %d, want %d after two AddCheckingItems() calls",
			len(mgr.checkingItems), expectedTotal)
	}
}

// ---------------------------------------------------------------------------
// TestManager_AddDeviceDetectors
// ---------------------------------------------------------------------------

func TestManager_AddDeviceDetectors_ReturnsSameManagerInstance(t *testing.T) {
	mgr := newTestManager()
	detectors := []func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) {
			return &specs.DeviceList{Type: specs.DeviceTypePPU}, nil
		},
	}

	returnedMgr := mgr.AddDeviceDetectors(detectors)
	if returnedMgr != mgr {
		t.Error("AddDeviceDetectors() should return the same *Manager instance (fluent API)")
	}
}

func TestManager_AddDeviceDetectors_AppendsSingleDetector(t *testing.T) {
	mgr := newTestManager()
	initialDetectorCount := len(mgr.deviceDetectors)

	newDetector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{}}, nil
	}

	mgr.AddDeviceDetectors([]func() (*specs.DeviceList, error){newDetector})

	expectedCount := initialDetectorCount + 1
	if len(mgr.deviceDetectors) != expectedCount {
		t.Errorf("deviceDetectors count = %d, want %d after AddDeviceDetectors()",
			len(mgr.deviceDetectors), expectedCount)
	}
}

func TestManager_AddDeviceDetectors_AppendsMultipleDetectors(t *testing.T) {
	mgr := newTestManager()
	initialDetectorCount := len(mgr.deviceDetectors)

	additionalDetectors := []func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) { return &specs.DeviceList{}, nil },
		func() (*specs.DeviceList, error) { return &specs.DeviceList{}, nil },
		func() (*specs.DeviceList, error) { return &specs.DeviceList{}, nil },
	}

	mgr.AddDeviceDetectors(additionalDetectors)

	expectedCount := initialDetectorCount + len(additionalDetectors)
	if len(mgr.deviceDetectors) != expectedCount {
		t.Errorf("deviceDetectors count = %d, want %d after adding %d detectors",
			len(mgr.deviceDetectors), expectedCount, len(additionalDetectors))
	}
}

func TestManager_AddDeviceDetectors_EmptySliceIsNoop(t *testing.T) {
	mgr := newTestManager()
	initialDetectorCount := len(mgr.deviceDetectors)

	mgr.AddDeviceDetectors([]func() (*specs.DeviceList, error){})

	if len(mgr.deviceDetectors) != initialDetectorCount {
		t.Errorf("deviceDetectors count changed from %d to %d after empty AddDeviceDetectors()",
			initialDetectorCount, len(mgr.deviceDetectors))
	}
}

// ---------------------------------------------------------------------------
// TestManager_register
// ---------------------------------------------------------------------------

func TestManager_register_ReturnsSameManagerInstance(t *testing.T) {
	mgr := newTestManager()
	stubInstance := &stub{name: "register-test-checker", lock: &sync.Mutex{}}

	returnedMgr := mgr.register(stubInstance)
	if returnedMgr != mgr {
		t.Error("register() should return the same *Manager instance (fluent API)")
	}
}

func TestManager_register_AddsStubToMap(t *testing.T) {
	mgr := newTestManager()
	checkerName := specs.CheckerName("my-registered-checker")
	stubInstance := &stub{name: checkerName, lock: &sync.Mutex{}}

	mgr.register(stubInstance)

	if _, exists := mgr.stubs[checkerName]; !exists {
		t.Errorf("stubs[%q] not found after register()", checkerName)
	}
}

func TestManager_register_OverwritesDuplicateName(t *testing.T) {
	mgr := newTestManager()
	checkerName := specs.CheckerName("duplicate-checker")

	firstStub := &stub{name: checkerName, checkInterval: 10, lock: &sync.Mutex{}}
	secondStub := &stub{name: checkerName, checkInterval: 20, lock: &sync.Mutex{}}

	mgr.register(firstStub)
	mgr.register(secondStub)

	registered, exists := mgr.stubs[checkerName]
	if !exists {
		t.Fatalf("stubs[%q] not found after two register() calls", checkerName)
	}

	// The second registration should overwrite the first
	registeredStub, ok := registered.(*stub)
	if !ok {
		t.Fatal("stubs entry is not a *stub")
	}
	if registeredStub.checkInterval != 20 {
		t.Errorf("checkInterval = %d, want 20 (second stub should have overwritten first)", registeredStub.checkInterval)
	}
}

func TestManager_register_MultipleDistinctCheckers(t *testing.T) {
	mgr := newTestManager()
	checkerNames := []specs.CheckerName{"alpha", "beta", "gamma", "delta"}

	for _, checkerName := range checkerNames {
		mgr.register(&stub{name: checkerName, lock: &sync.Mutex{}})
	}

	if len(mgr.stubs) != len(checkerNames) {
		t.Errorf("stubs count = %d, want %d", len(mgr.stubs), len(checkerNames))
	}
	for _, expectedName := range checkerNames {
		if _, exists := mgr.stubs[expectedName]; !exists {
			t.Errorf("stubs[%q] not found after register()", expectedName)
		}
	}
}
