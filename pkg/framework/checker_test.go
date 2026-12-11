// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"fmt"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

func Test_calculateID(t *testing.T) {
	// helper: build a CheckingItem for tests
	newCheckingItem := func(itemType, itemName string, includeTimestamp bool, detectedAt uint64, affectedDevices []specs.AffectedDevice, data map[string]any) *specs.CheckingItem {
		return &specs.CheckingItem{
			Type: itemType,
			Name: itemName,
			Status: specs.CheckingItemStatus{
				IncludeTimestampInID: includeTimestamp,
				DetectedAt:           detectedAt,
				AffectedDevices:      affectedDevices,
				Data:                 data,
			},
		}
	}

	// helper: build an AffectedDevice
	newAffectedDevice := func(deviceType, deviceID string) specs.AffectedDevice {
		return specs.AffectedDevice{
			Type: specs.DeviceType(deviceType),
			ID:   specs.DeviceId(deviceID),
		}
	}

	// define the test case table
	testCases := []struct {
		name         string
		item1        *specs.CheckingItem
		item2        *specs.CheckingItem
		shouldEqual  bool
		errorMessage string
	}{
		{
			name: "identical_items",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			}, nil),
			item2: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			}, nil),
			shouldEqual:  true,
			errorMessage: "identical items should generate the same ID",
		},
		{
			name: "different_type",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			item2: newCheckingItem("nic", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			shouldEqual:  false,
			errorMessage: "items with different Types should generate different IDs",
		},
		{
			name: "different_name",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			item2: newCheckingItem("gpu", "performance_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			shouldEqual:  false,
			errorMessage: "items with different Names should generate different IDs",
		},
		{
			name: "different_affected_devices",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			item2: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu1"),
			}, nil),
			shouldEqual:  false,
			errorMessage: "items with different AffectedDevices should generate different IDs",
		},
		{
			name: "different_timestamp_with_include",
			item1: newCheckingItem("gpu", "health_check", true, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			item2: newCheckingItem("gpu", "health_check", true, 123457, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			shouldEqual:  false,
			errorMessage: "when IncludeTimestampInID=true, items with different DetectedAt should generate different IDs",
		},
		{
			name: "different_timestamp_without_include",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			item2: newCheckingItem("gpu", "health_check", false, 123457, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			shouldEqual:  true,
			errorMessage: "when IncludeTimestampInID=false, items with different DetectedAt should generate the same ID",
		},
		{
			name: "different_affected_devices_order",
			item1: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			}, nil),
			item2: newCheckingItem("gpu", "health_check", false, 123456, []specs.AffectedDevice{
				newAffectedDevice("nic", "nic0"),
				newAffectedDevice("gpu", "gpu0"),
			}, nil),
			shouldEqual:  true,
			errorMessage: "items with same AffectedDevices in different order should generate the same ID",
		},
	}

	// iterate over the test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			id1 := calculateID(tc.item1)
			id2 := calculateID(tc.item2)

			if tc.shouldEqual && id1 != id2 {
				t.Errorf("%s, but got: %s vs %s", tc.errorMessage, id1, id2)
			}
			if !tc.shouldEqual && id1 == id2 {
				t.Error(tc.errorMessage)
			}
		})
	}
}

func TestMergeData(t *testing.T) {
	// define the test cases
	testCases := []struct {
		name     string
		existing map[string]any
		newData  map[string]any
		expected map[string]any
	}{
		{
			name:     "nil_existing_map",
			existing: nil,
			newData: map[string]any{
				"key1": "value1",
				"key2": "value2",
			},
			expected: map[string]any{
				"key1": "value1",
				"key2": "value2",
			},
		},
		{
			name: "non_nil_existing_map",
			existing: map[string]any{
				"key1": "oldValue1",
			},
			newData: map[string]any{
				"key2": "value2",
			},
			expected: map[string]any{
				"key1": "oldValue1",
				"key2": "value2",
			},
		},
		{
			name: "empty_new_data",
			existing: map[string]any{
				"key1": "value1",
			},
			newData: map[string]any{},
			expected: map[string]any{
				"key1": "value1",
			},
		},
		{
			name: "overlapping_keys",
			existing: map[string]any{
				"key1": "oldValue1",
				"key2": "oldValue2",
			},
			newData: map[string]any{
				"key2": "newValue2",
				"key3": "value3",
			},
			expected: map[string]any{
				"key1": "oldValue1",
				"key2": "newValue2",
				"key3": "value3",
			},
		},
		{
			name:     "both_maps_nil",
			existing: nil,
			newData:  nil,
			expected: map[string]any{},
		},
		{
			name: "new_data_nil",
			existing: map[string]any{
				"key1": "value1",
			},
			newData: nil,
			expected: map[string]any{
				"key1": "value1",
			},
		},
	}

	// Use a for loop to iterate all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Save a copy of the original existing for later comparison
			var originalExisting map[string]any
			if tc.existing != nil {
				originalExisting = make(map[string]any)
				for k, v := range tc.existing {
					originalExisting[k] = v
				}
			}

			// Execute the function under test
			result := mergeData(tc.existing, tc.newData)

			// verify the result length
			if len(result) != len(tc.expected) {
				t.Errorf("Expected map length %d, but got %d", len(tc.expected), len(result))
			}

			// Verify the result content
			for k, v := range tc.expected {
				if rv, exists := result[k]; !exists || rv != v {
					t.Errorf("Expected key '%s' to have value '%v', but got '%v'", k, v, rv)
				}
			}

			// Verify whether existing was modified (if not nil)
			if tc.existing != nil {
				for k, v := range tc.expected {
					if rv, exists := tc.existing[k]; !exists || rv != v {
						t.Errorf("Expected existing map to be modified with key '%s' value '%v', but got '%v'",
							k, v, rv)
					}
				}
			}
		})
	}
}

func TestMergeAffectedDevices(t *testing.T) {
	// helper: build an AffectedDevice
	newAffectedDevice := func(deviceType, deviceID string) specs.AffectedDevice {
		return specs.AffectedDevice{
			Type: specs.DeviceType(deviceType),
			ID:   specs.DeviceId(deviceID),
		}
	}

	// Helper: check whether two AffectedDevice slices are equal
	areSlicesEqual := func(a, b []specs.AffectedDevice) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Type != b[i].Type || a[i].ID != b[i].ID {
				return false
			}
		}
		return true
	}

	// define the test case table
	testCases := []struct {
		name       string
		existing   []specs.AffectedDevice
		newDevices []specs.AffectedDevice
		expected   []specs.AffectedDevice
	}{
		{
			name:       "both_slices_nil",
			existing:   nil,
			newDevices: nil,
			expected:   []specs.AffectedDevice{},
		},
		{
			name:     "existing_nil_new_not_nil",
			existing: nil,
			newDevices: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
		},
		{
			name: "existing_not_nil_new_nil",
			existing: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
			newDevices: nil,
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
		},
		{
			name: "no_overlap",
			existing: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
			},
			newDevices: []specs.AffectedDevice{
				newAffectedDevice("nic", "nic0"),
			},
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
		},
		{
			name: "with_overlap",
			existing: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
			newDevices: []specs.AffectedDevice{
				newAffectedDevice("nic", "nic0"),
				newAffectedDevice("storage", "storage0"),
			},
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
				newAffectedDevice("storage", "storage0"),
			},
		},
		{
			name: "same_content_different_order",
			existing: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
			newDevices: []specs.AffectedDevice{
				newAffectedDevice("nic", "nic0"),
				newAffectedDevice("gpu", "gpu0"),
			},
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu0"),
				newAffectedDevice("nic", "nic0"),
			},
		},
		{
			name: "sorted_correctly",
			existing: []specs.AffectedDevice{
				newAffectedDevice("nic", "nic1"),
				newAffectedDevice("gpu", "gpu2"),
			},
			newDevices: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu1"),
				newAffectedDevice("nic", "nic0"),
			},
			expected: []specs.AffectedDevice{
				newAffectedDevice("gpu", "gpu1"),
				newAffectedDevice("gpu", "gpu2"),
				newAffectedDevice("nic", "nic0"),
				newAffectedDevice("nic", "nic1"),
			},
		},
	}

	// iterate over the test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := mergeAffectedDevices(tc.existing, tc.newDevices, logr.Discard())

			// verify the result length
			if len(result) != len(tc.expected) {
				t.Errorf("Expected %d devices, got %d", len(tc.expected), len(result))
			}

			// Verify the result content and order
			if !areSlicesEqual(result, tc.expected) {
				t.Errorf("Result does not match expected. Got: %v, Expected: %v",
					result, tc.expected)
			}

			// Verify the sorting is correct
			for i := 0; i < len(result)-1; i++ {
				keyI := fmt.Sprintf("%s:%s", result[i].Type, result[i].ID)
				keyJ := fmt.Sprintf("%s:%s", result[i+1].Type, result[i+1].ID)
				if keyI >= keyJ {
					t.Errorf("Result is not sorted correctly at index %d: %s >= %s",
						i, keyI, keyJ)
				}
			}
		})
	}
}

func TestMergeCheckingItems(t *testing.T) {
	// helper: build a CheckingItem for tests
	newCheckingItem := func(name, itemType string, detectedAt uint64, affectedDevices []specs.AffectedDevice,
		data map[string]any, includeTimestamp bool) *specs.CheckingItem {
		return &specs.CheckingItem{
			Name: name,
			Type: itemType,
			Status: specs.CheckingItemStatus{
				DetectedAt:           detectedAt,
				AffectedDevices:      affectedDevices,
				Data:                 data,
				IncludeTimestampInID: includeTimestamp,
			},
		}
	}

	// helper: build an AffectedDevice
	newAffectedDevice := func(deviceType, deviceID string) specs.AffectedDevice {
		return specs.AffectedDevice{
			Type: specs.DeviceType(deviceType),
			ID:   specs.DeviceId(deviceID),
		}
	}

	// Helper: compare whether two CheckingItems are equal
	areItemsEqual := func(a, b *specs.CheckingItem) bool {
		if a == nil && b == nil {
			return true
		}
		if a == nil || b == nil {
			return false
		}
		if a.Name != b.Name || a.Type != b.Type {
			return false
		}
		if len(a.Status.AffectedDevices) != len(b.Status.AffectedDevices) {
			return false
		}
		for i := range a.Status.AffectedDevices {
			if a.Status.AffectedDevices[i].Type != b.Status.AffectedDevices[i].Type ||
				a.Status.AffectedDevices[i].ID != b.Status.AffectedDevices[i].ID {
				return false
			}
		}
		if len(a.Status.Data) != len(b.Status.Data) {
			return false
		}
		for k, v := range a.Status.Data {
			if bv, exists := b.Status.Data[k]; !exists || bv != v {
				return false
			}
		}
		return true
	}

	// define the test case table
	testCases := []struct {
		name     string
		input    []*specs.CheckingItem
		expected []*specs.CheckingItem
	}{
		{
			name:     "empty_input",
			input:    []*specs.CheckingItem{},
			expected: []*specs.CheckingItem{},
		},
		{
			name: "single_item",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
			},
		},
		{
			name: "multiple_items_same_name",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
				newCheckingItem("health_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{"key2": "value2"}, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{
					"key1": "value1",
					"key2": "value2",
				}, false),
			},
		},
		{
			name: "multiple_items_different_names",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
				newCheckingItem("performance_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{"key2": "value2"}, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
				newCheckingItem("performance_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{"key2": "value2"}, false),
			},
		},
		{
			name: "items_with_different_detected_at",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{"key2": "value2"}, false),
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, map[string]any{"key1": "value1"}, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
					newAffectedDevice("nic", "nic0"),
				}, map[string]any{
					"key1": "value1",
					"key2": "value2",
				}, false),
			},
		},
		{
			name: "items_with_overlapping_affected_devices",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
					newAffectedDevice("nic", "nic0"),
				}, nil, false),
				newCheckingItem("health_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
					newAffectedDevice("storage", "storage0"),
				}, nil, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
					newAffectedDevice("nic", "nic0"),
					newAffectedDevice("storage", "storage0"),
				}, nil, false),
			},
		},
		{
			name: "items_with_overlapping_data",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, nil, map[string]any{
					"key1": "value1",
					"key2": "value2",
				}, false),
				newCheckingItem("health_check", "gpu", 123457, nil, map[string]any{
					"key2": "newValue2",
					"key3": "value3",
				}, false),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, nil, map[string]any{
					"key1": "value1",
					"key2": "newValue2",
					"key3": "value3",
				}, false),
			},
		},
		{
			name: "items_with_include_timestamp",
			input: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, nil, true),
				newCheckingItem("health_check", "gpu", 123457, []specs.AffectedDevice{
					newAffectedDevice("nic", "nic0"),
				}, nil, true),
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
					newAffectedDevice("nic", "nic0"),
				}, nil, true),
			},
		},
		{
			name: "items_with_nil_and_non_nil",
			input: []*specs.CheckingItem{
				nil,
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, nil, false),
				nil,
			},
			expected: []*specs.CheckingItem{
				newCheckingItem("health_check", "gpu", 123456, []specs.AffectedDevice{
					newAffectedDevice("gpu", "gpu0"),
				}, nil, false),
			},
		},
	}

	// iterate over the test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := MergeCheckingItems(tc.input, logr.Discard())

			// verify the result length
			if len(result) != len(tc.expected) {
				t.Errorf("Expected %d items, got %d", len(tc.expected), len(result))
				return
			}

			// Verify the result content (order-independent)
			for _, exp := range tc.expected {
				found := false
				for _, res := range result {
					if areItemsEqual(res, exp) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("Expected item %s not found in result", exp.Name)
					return
				}
			}

			// Extra verification: ensure the ID is computed correctly and uniquely
			idMap := make(map[specs.CheckingItemId]bool)
			for _, item := range result {
				idMap[item.Id] = true
			}
			if len(idMap) != len(result) {
				t.Error("Merged items should have unique IDs")
			}
		})
	}
}
