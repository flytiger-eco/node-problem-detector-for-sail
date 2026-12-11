// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"sort"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/spf13/cobra"
)

func TestTicker_ShouldTick(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(*Ticker, specs.CheckerName)
		checker  specs.CheckerName
		interval uint64
		expected bool
		verify   func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool)
	}{
		{
			name:     "IntervalZero",
			setup:    func(ticker *Ticker, checker specs.CheckerName) {},
			checker:  specs.CheckerName("test-checker"),
			interval: 0,
			expected: false,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				_, exists := ticker.Last[checker]
				if exists {
					t.Error("Checker should not be added to Last map when interval is 0")
				}
			},
		},
		{
			name: "FirstRun",
			setup: func(ticker *Ticker, checker specs.CheckerName) {
				// No special setup needed; test the first call directly
			},
			checker:  specs.CheckerName("test-checker"),
			interval: 5,
			expected: true,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				lastTick, exists := ticker.Last[checker]
				if !exists {
					t.Error("Checker should be added to Last map on first run")
				}
				if lastTick != ticker.Current {
					t.Errorf("Expected lastTick to be %d, got %d", ticker.Current, lastTick)
				}
			},
		},
		{
			name: "NotReachedInterval",
			setup: func(ticker *Ticker, checker specs.CheckerName) {
				// trigger once first
				ticker.ShouldTick(checker, 10)
				// Simulate time passing: Current = 1
				ticker.lock.Lock()
				ticker.Current = 1
				ticker.lock.Unlock()
			},
			checker:  specs.CheckerName("test-checker"),
			interval: 10,
			expected: false,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				lastTick := ticker.Last[checker]
				if lastTick != 0 {
					t.Errorf("Expected lastTick to remain 0, got %d", lastTick)
				}
			},
		},
		{
			name: "ExactlyReachedInterval",
			setup: func(ticker *Ticker, checker specs.CheckerName) {
				// trigger once first
				ticker.ShouldTick(checker, 10)
				// Simulate time passing: Current = 5 (because (5-0)*2 = 10 == interval)
				ticker.lock.Lock()
				ticker.Internal = 2
				ticker.Current = 5
				ticker.lock.Unlock()
			},
			checker:  specs.CheckerName("test-checker"),
			interval: 10,
			expected: true,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				lastTick := ticker.Last[checker]
				if lastTick != 5 {
					t.Errorf("Expected lastTick to be 5, got %d", lastTick)
				}
			},
		},
		{
			name: "ExceededInterval",
			setup: func(ticker *Ticker, checker specs.CheckerName) {
				// trigger once first
				ticker.ShouldTick(checker, 10)
				// Simulate time passing: Current = 6 (because (6-0)*2 = 12 > interval)
				ticker.lock.Lock()
				ticker.Internal = 2
				ticker.Current = 6
				ticker.lock.Unlock()
			},
			checker:  specs.CheckerName("test-checker"),
			interval: 10,
			expected: true,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				lastTick := ticker.Last[checker]
				if lastTick != 6 {
					t.Errorf("Expected lastTick to be 6, got %d", lastTick)
				}
			},
		},
		{
			name: "MultipleCheckers",
			setup: func(ticker *Ticker, checker specs.CheckerName) {
				// First trigger once for both checkers
				checker1 := specs.CheckerName("checker1")
				checker2 := specs.CheckerName("checker2")
				ticker.ShouldTick(checker1, 10)
				ticker.ShouldTick(checker2, 15)
				// simulate time passing: Current = 4
				ticker.lock.Lock()
				ticker.Internal = 3
				ticker.Current = 4
				ticker.lock.Unlock()
			},
			checker:  specs.CheckerName("checker1"),
			interval: 10,
			expected: true,
			verify: func(t *testing.T, ticker *Ticker, checker specs.CheckerName, result bool) {
				ticker.lock.Lock()
				defer ticker.lock.Unlock()
				// Verify checker1's lastTick has been updated
				lastTick1 := ticker.Last[specs.CheckerName("checker1")]
				if lastTick1 != 4 {
					t.Errorf("Expected lastTick for checker1 to be 4, got %d", lastTick1)
				}
				// Verify checker2's lastTick has not been updated
				lastTick2 := ticker.Last[specs.CheckerName("checker2")]
				if lastTick2 != 0 {
					t.Errorf("Expected lastTick for checker2 to remain 0, got %d", lastTick2)
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ticker := NewTicker(3)
			tc.setup(ticker, tc.checker)
			result := ticker.ShouldTick(tc.checker, tc.interval)
			if result != tc.expected {
				t.Errorf("Expected %v, got %v", tc.expected, result)
			}
			tc.verify(t, ticker, tc.checker, result)
		})
	}

	// Test concurrent access separately
	t.Run("ConcurrentAccess", func(t *testing.T) {
		ticker := NewTicker(3)
		checker := specs.CheckerName("concurrent-checker")
		interval := uint64(10)
		numGoroutines := 100
		var wg sync.WaitGroup

		// First call (should return true)
		if !ticker.ShouldTick(checker, interval) {
			t.Fatal("First call should return true")
		}

		// simulate time passing: Current = 4
		ticker.lock.Lock()
		ticker.Current = 4
		ticker.lock.Unlock()

		// Multiple goroutines call ShouldTick concurrently
		results := make([]bool, numGoroutines)
		for i := 0; i < numGoroutines; i++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				results[index] = ticker.ShouldTick(checker, interval)
			}(i)
		}
		wg.Wait()

		// Verify exactly one goroutine returns true and all others return false
		trueCount := 0
		for _, result := range results {
			if result {
				trueCount++
			}
		}

		if trueCount != 1 {
			t.Errorf("Expected exactly 1 goroutine to return true, got %d", trueCount)
		}

		// Verify the value in the Last map has been updated
		ticker.lock.Lock()
		lastTick := ticker.Last[checker]
		ticker.lock.Unlock()

		if lastTick != 4 {
			t.Errorf("Expected lastTick to be 4 after concurrent access, got %d", lastTick)
		}
	})
}

// Define mockStub and related types at the top of the test file (package level)
type mockStub struct {
	name        specs.CheckerName
	runAfter    []specs.CheckerName
	enabled     bool
	runInternal func(devices map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result
	runCount    int
	internal    uint64
}

// Implement the Stub interface at package level
func (m *mockStub) Name() specs.CheckerName {
	return m.name
}

func (m *mockStub) Enabled() bool {
	return m.enabled
}

func (m *mockStub) GetCheckInterval() uint64 {
	return m.internal
}

func (m *mockStub) RunAfters() []specs.CheckerName {
	return m.runAfter
}

func (m *mockStub) Init(handler *Handler, args string, options ...Option) error {
	return nil
}

func (m *mockStub) AddCmdOptions(c *cobra.Command) {
	// No implementation needed
}

func (m *mockStub) ValidateCmdOptions() error {
	return nil
}

func (m *mockStub) Run(devices map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
	m.runCount++
	if m.runInternal != nil {
		return m.runInternal(devices, cb)
	}

	// Returns a success result by default
	return &specs.Result{State: specs.Succeeded}
}

func (m *mockStub) Close() {
	// No implementation needed
}

func TestManager_CheckOnce(t *testing.T) {
	// 1. Create test case helper functions
	// Deep-compare Result objects
	compareResult := func(t *testing.T, name specs.CheckerName, actual, expected *specs.Result) {
		t.Helper()

		if expected == nil {
			if actual != nil {
				t.Errorf("Checker %s: expected nil result, got %v", name, actual)
			}
			return
		}

		if actual == nil {
			t.Errorf("Checker %s: expected result, got nil", name)
			return
		}

		if actual.State != expected.State {
			t.Errorf("Checker %s: state mismatch - expected %v, got %v",
				name, expected.State, actual.State)
		}

		if (expected.Effect != nil) != (actual.Effect != nil) {
			t.Errorf("Checker %s: effect presence mismatch - expected %v, got %v",
				name, expected.Effect != nil, actual.Effect != nil)
			return
		}

		if expected.Effect != nil && actual.Effect != nil {
			if actual.Effect.SkipDownstream != expected.Effect.SkipDownstream {
				t.Errorf("Checker %s: SkipDownstream mismatch - expected %v, got %v",
					name, expected.Effect.SkipDownstream, actual.Effect.SkipDownstream)
			}
		}

		if expected.Message != actual.Message {
			t.Errorf("Checker %s: message mismatch - expected %q, got %q",
				name, expected.Message, actual.Message)
		}
	}

	// Deep-compare checking items
	compareCheckingItems := func(t *testing.T, name specs.CheckerName,
		actual, expected []*specs.CheckingItem) {
		t.Helper()

		if len(actual) != len(expected) {
			t.Errorf("Checker %s: checking items count mismatch - expected %d, got %d",
				name, len(expected), len(actual))
			return
		}

		sort.Slice(expected, func(i, j int) bool {
			return expected[i].Id < expected[j].Id
		})

		sort.Slice(actual, func(i, j int) bool {
			return actual[i].Id < actual[j].Id
		})

		for i, expectedItem := range expected {
			actualItem := actual[i]

			if actualItem.Id != expectedItem.Id {
				t.Errorf("Checker %s[%d]: ID mismatch - expected %q, got %q",
					name, i, expectedItem.Id, actualItem.Id)
			}

			if actualItem.Status.State != expectedItem.Status.State {
				t.Errorf("Checker %s[%d]: state mismatch - expected %v, got %v",
					name, i, expectedItem.Status.State, actualItem.Status.State)
			}

			// More field comparisons can be added
		}
	}

	// Deep-compare the data
	compareData := func(t *testing.T, name specs.CheckerName, actual, expected any) {
		t.Helper()

		expectedMap, ok1 := expected.(map[string]string)
		actualMap, ok2 := actual.(map[string]string)

		if !ok1 || !ok2 {
			t.Errorf("Checker %s: data type mismatch - expected map[string]string, got %T and %T",
				name, expected, actual)
			return
		}

		if len(expectedMap) != len(actualMap) {
			t.Errorf("Checker %s: data size mismatch - expected %d entries, got %d",
				name, len(expectedMap), len(actualMap))
			return
		}

		for k, v := range expectedMap {
			actualV, exists := actualMap[k]
			if !exists {
				t.Errorf("Checker %s: missing key %q in actual data", name, k)
				continue
			}
			if actualV != v {
				t.Errorf("Checker %s: value mismatch for key %q - expected %q, got %q",
					name, k, v, actualV)
			}
		}
	}

	// 2. Define test cases
	testCases := []struct {
		name             string
		setup            func(*Manager, *specs.Report, map[specs.CheckerName]*specs.Result)
		checkerNames     []specs.CheckerName
		expectedResults  map[specs.CheckerName]*specs.Result
		expectedItems    map[specs.CheckerName][]*specs.CheckingItem
		expectedData     map[specs.CheckerName]any
		expectedRunCount map[specs.CheckerName]int
	}{
		{
			name: "NoCheckersToRun",
			setup: func(m *Manager, _ *specs.Report, results map[specs.CheckerName]*specs.Result) {
				results["already-processed"] = &specs.Result{State: specs.Succeeded}
				m.stubs = map[specs.CheckerName]Stub{
					"already-processed": &mockStub{name: "already-processed"},
				}
			},
			checkerNames:     []specs.CheckerName{"already-processed"},
			expectedResults:  map[specs.CheckerName]*specs.Result{"already-processed": {State: specs.Succeeded}},
			expectedRunCount: map[specs.CheckerName]int{},
		},
		{
			name: "DependencyNotReady",
			setup: func(m *Manager, _ *specs.Report, results map[specs.CheckerName]*specs.Result) {
				m.stubs = map[specs.CheckerName]Stub{
					"dep-checker": &mockStub{name: "dep-checker"},
					"main-checker": &mockStub{
						name:     "main-checker",
						runAfter: []specs.CheckerName{"dep-checker"},
					},
				}
			},
			checkerNames: []specs.CheckerName{"main-checker"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"main-checker": {
					State: specs.Succeeded,
				},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"dep-checker":  0,
				"main-checker": 1,
			},
		},
		{
			name: "DependencySkipDownstream",
			setup: func(m *Manager, _ *specs.Report, results map[specs.CheckerName]*specs.Result) {
				results["dep-checker"] = &specs.Result{
					State: specs.Failed,
					Effect: &specs.Effect{
						SkipDownstream: true,
					},
				}
				m.stubs = map[specs.CheckerName]Stub{
					"dep-checker": &mockStub{name: "dep-checker"},
					"main-checker": &mockStub{
						name:     "main-checker",
						runAfter: []specs.CheckerName{"dep-checker"},
					},
				}
			},
			checkerNames: []specs.CheckerName{"main-checker"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"main-checker": {
					State: specs.Skipped,
					Effect: &specs.Effect{
						SkipDownstream: true,
					},
					Message: "Some dependency checkers have failed; skipping execution of this checker.",
				},
				"dep-checker": {
					State: specs.Failed,
					Effect: &specs.Effect{
						SkipDownstream: true,
					},
				},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"dep-checker":  0,
				"main-checker": 0,
			},
		},
		{
			name: "SuccessfulExecution",
			setup: func(m *Manager, report *specs.Report, results map[specs.CheckerName]*specs.Result) {
				item := &specs.CheckingItem{
					Id: "test-item",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateSucceeded,
					},
				}
				m.stubs = map[specs.CheckerName]Stub{
					"test-checker": &mockStub{
						name: "test-checker",
						runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
							cb([]*specs.CheckingItem{item}, &Acceptor{
								CheckingItems: &CheckSummary{
									Succeeded: []*specs.CheckingItem{
										item,
									},
								},
							})
							return &specs.Result{State: specs.Succeeded}
						},
					},
				}
			},
			checkerNames: []specs.CheckerName{"test-checker"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"test-checker": {State: specs.Succeeded},
			},
			expectedItems: map[specs.CheckerName][]*specs.CheckingItem{
				"test-checker": {
					{Id: "test-item", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded}},
				},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"test-checker": 1,
			},
		},
		{
			name: "MultipleCheckers",
			setup: func(m *Manager, report *specs.Report, results map[specs.CheckerName]*specs.Result) {
				item1 := &specs.CheckingItem{
					Id: "item1",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateSucceeded,
					},
				}
				item2 := &specs.CheckingItem{
					Id: "item2",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateFailed,
					},
				}
				m.stubs = map[specs.CheckerName]Stub{
					"checker1": &mockStub{
						name: "checker1",
						runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
							cb([]*specs.CheckingItem{item1}, &Acceptor{
								CheckingItems: &CheckSummary{
									Succeeded: []*specs.CheckingItem{
										item1,
									},
								},
							})
							return &specs.Result{State: specs.Succeeded}
						},
					},
					"checker2": &mockStub{
						name: "checker2",
						runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
							cb([]*specs.CheckingItem{item2}, &Acceptor{
								CheckingItems: &CheckSummary{
									Failed: []*specs.CheckingItem{
										item2,
									},
								},
							})
							return &specs.Result{State: specs.Failed}
						},
					},
				}
			},
			checkerNames: []specs.CheckerName{"checker1", "checker2"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"checker1": {State: specs.Succeeded},
				"checker2": {State: specs.Failed},
			},
			expectedItems: map[specs.CheckerName][]*specs.CheckingItem{
				"checker1": {
					{Id: "item1", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded}},
				},
				"checker2": {
					{Id: "item2", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
				},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"checker1": 1,
				"checker2": 1,
			},
		},
		{
			name: "CheckerWithData",
			setup: func(m *Manager, report *specs.Report, results map[specs.CheckerName]*specs.Result) {
				testData := map[string]string{"key": "value"}
				m.stubs = map[specs.CheckerName]Stub{
					"data-checker": &mockStub{
						name: "data-checker",
						runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
							acceptor := &Acceptor{
								Data: testData,
							}
							cb(nil, acceptor)
							return &specs.Result{State: specs.Succeeded}
						},
					},
				}
			},
			checkerNames: []specs.CheckerName{"data-checker"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"data-checker": {State: specs.Succeeded},
			},
			expectedData: map[specs.CheckerName]any{
				"data-checker": map[string]string{"key": "value"},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"data-checker": 1,
			},
		},
		{
			name: "MixedItemStates",
			setup: func(m *Manager, report *specs.Report, results map[specs.CheckerName]*specs.Result) {
				// Create checking items with mixed states
				item1 := &specs.CheckingItem{
					Id: "item1",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateSucceeded,
					},
				}
				item2 := &specs.CheckingItem{
					Id: "item2",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateFailed,
					},
				}
				item3 := &specs.CheckingItem{
					Id: "item3",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateSkipped,
					},
				}

				m.stubs = map[specs.CheckerName]Stub{
					"mixed-checker": &mockStub{
						name: "mixed-checker",
						runInternal: func(_ map[specs.DeviceType]*specs.DeviceList, cb func(items []*specs.CheckingItem, acceptor *Acceptor)) *specs.Result {
							cb([]*specs.CheckingItem{item1, item2, item3}, &Acceptor{
								CheckingItems: &CheckSummary{
									Succeeded: []*specs.CheckingItem{
										item1,
									},
									Failed: []*specs.CheckingItem{
										item2,
									},
									Skipped: []*specs.CheckingItem{
										item3,
									},
								},
							})
							return &specs.Result{State: specs.Failed}
						},
					},
				}
			},
			checkerNames: []specs.CheckerName{"mixed-checker"},
			expectedResults: map[specs.CheckerName]*specs.Result{
				"mixed-checker": {State: specs.Failed},
			},
			expectedItems: map[specs.CheckerName][]*specs.CheckingItem{
				"mixed-checker": {
					{Id: "item1", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded}},
					{Id: "item2", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
					{Id: "item3", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSkipped}},
				},
			},
			expectedRunCount: map[specs.CheckerName]int{
				"mixed-checker": 1,
			},
		},
	}

	// 3. Run all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Prepare the test environment
			report := &specs.Report{}
			results := make(map[specs.CheckerName]*specs.Result)
			devices := make(map[specs.DeviceType]*specs.DeviceList)

			manager := &Manager{
				stubs:  make(map[specs.CheckerName]Stub),
				logger: log.GetLogger(),
				lock:   &sync.Mutex{},
			}

			// Set up test cases
			tc.setup(manager, report, results)

			// Execute the method under test
			manager.CheckOnce(devices, tc.checkerNames, results, report)
			// 4. Verify the results
			// 4.1 Verify the results mapping
			for name, expected := range tc.expectedResults {
				compareResult(t, name, results[name], expected)
			}

			// 4.2 Verify all checkers in results are expected
			for name := range results {
				if _, exists := tc.expectedResults[name]; !exists {
					t.Errorf("Unexpected result for checker %s", name)
				}
			}

			// 4.3 Verify the checking items
			if tc.expectedItems != nil {
				if report.CheckingItems == nil {
					t.Error("Expected checking items, got nil")
				} else {
					for name, expectedItems := range tc.expectedItems {
						actualItems, exists := report.CheckingItems[name]
						if !exists {
							t.Errorf("Expected checking items for %s not found", name)
							continue
						}
						compareCheckingItems(t, name, actualItems, expectedItems)
					}

					// Verify all checkers in report.CheckingItems are expected
					for name := range report.CheckingItems {
						if _, exists := tc.expectedItems[name]; !exists {
							t.Errorf("Unexpected checking items for checker %s", name)
						}
					}
				}
			}

			// 4.4 Verify the data
			if tc.expectedData != nil {
				if report.Data == nil {
					t.Error("Expected report data, got nil")
				} else {
					for name, expectedData := range tc.expectedData {
						actualData, exists := report.Data[name]
						if !exists {
							t.Errorf("Expected data for %s not found", name)
							continue
						}
						compareData(t, name, actualData, expectedData)
					}

					// Verify all checkers in report.Data are expected
					for name := range report.Data {
						if _, exists := tc.expectedData[name]; !exists {
							t.Errorf("Unexpected data for checker %s", name)
						}
					}
				}
			}

			// 4.5 Verify stub execution counts
			for name, expectedCount := range tc.expectedRunCount {
				stub, exists := manager.stubs[name]
				if !exists {
					t.Errorf("Expected stub for %s not found", name)
					continue
				}

				mock, ok := stub.(*mockStub)
				if !ok {
					t.Errorf("Stub for %s is not a mockStub", name)
					continue
				}

				if mock.runCount != expectedCount {
					t.Errorf("Stub %s run count mismatch: expected %d, got %d",
						name, expectedCount, mock.runCount)
				}
			}

			// 4.6 Verify execution counts were checked for all stubs
			for name, stub := range manager.stubs {
				mock, ok := stub.(*mockStub)
				if !ok {
					continue
				}

				if _, exists := tc.expectedRunCount[name]; !exists && mock.runCount > 0 {
					t.Errorf("Unexpected execution of stub %s (ran %d times)",
						name, mock.runCount)
				}
			}
		})
	}
}
