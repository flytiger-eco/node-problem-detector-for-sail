// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package types

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

func TestNodeSelectorRequirementsAsSelector(t *testing.T) {
	// helper: build a NodeSelectorRequirement
	newRequirement := func(key string, operator corev1.NodeSelectorOperator, values []string) corev1.NodeSelectorRequirement {
		return corev1.NodeSelectorRequirement{
			Key:      key,
			Operator: operator,
			Values:   values,
		}
	}

	// Helper: verify whether the selector matches the labels
	matchesLabels := func(selector labels.Selector, labelsMap map[string]string) bool {
		return selector.Matches(labels.Set(labelsMap))
	}

	// define the test cases
	testCases := []struct {
		name            string
		requirements    []corev1.NodeSelectorRequirement
		path            *field.Path
		expectError     bool
		expectSelectAll bool
		expectedMatch   map[string]bool // label -> whether it matches
	}{
		{
			name:            "empty_requirements",
			requirements:    []corev1.NodeSelectorRequirement{},
			expectError:     false,
			expectSelectAll: true,
			expectedMatch: map[string]bool{
				"any-label": true, // should match any label
			},
		},
		{
			name: "in_operator_single_value",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpIn, []string{"value1"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1"}`: true,
				`{"key1":"value2"}`: false,
				`{}`:                false,
			},
		},
		{
			name: "in_operator_multiple_values",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpIn, []string{"value1", "value2"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1"}`: true,
				`{"key1":"value2"}`: true,
				`{"key1":"value3"}`: false,
			},
		},
		{
			name: "not_in_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpNotIn, []string{"value1"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1"}`: false,
				`{"key1":"value2"}`: true,
				`{}`:                true,
			},
		},
		{
			name: "exists_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpExists, []string{}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1"}`: true,
				`{}`:                false,
			},
		},
		{
			name: "does_not_exist_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpDoesNotExist, []string{}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1"}`: false,
				`{}`:                true,
			},
		},
		{
			name: "gt_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpGt, []string{"5"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"6"}`:   true,
				`{"key1":"5"}`:   false,
				`{"key1":"4"}`:   false,
				`{"key1":"abc"}`: false, // non-numeric value does not match
			},
		},
		{
			name: "lt_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpLt, []string{"5"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"4"}`:   true,
				`{"key1":"5"}`:   false,
				`{"key1":"6"}`:   false,
				`{"key1":"abc"}`: false, // non-numeric value does not match
			},
		},
		{
			name: "unsupported_operator",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", "UnsupportedOp", []string{"value1"}),
			},
			expectError:     true,
			expectSelectAll: false,
			expectedMatch:   map[string]bool{},
		},
		{
			name: "multiple_requirements_and",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpIn, []string{"value1"}),
				newRequirement("key2", corev1.NodeSelectorOpIn, []string{"value2"}),
			},
			expectError:     false,
			expectSelectAll: false,
			expectedMatch: map[string]bool{
				`{"key1":"value1","key2":"value2"}`: true,
				`{"key1":"value1","key2":"value3"}`: false,
				`{"key1":"value2","key2":"value2"}`: false,
			},
		},
		{
			name: "gt_with_non_numeric_value",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpGt, []string{"abc"}),
			},
			expectError:     true,
			expectSelectAll: false,
			expectedMatch:   map[string]bool{},
		},
		{
			name: "lt_with_non_numeric_value",
			requirements: []corev1.NodeSelectorRequirement{
				newRequirement("key1", corev1.NodeSelectorOpLt, []string{"abc"}),
			},
			expectError:     true,
			expectSelectAll: false,
			expectedMatch:   map[string]bool{},
		},
	}

	// iterate over all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			selector, errs := nodeSelectorRequirementsAsSelector(tc.requirements, tc.path)

			// verify the error
			if tc.expectError {
				if len(errs) == 0 {
					t.Error("Expected error but got nil")
				}
				if selector != nil {
					t.Error("Expected nil selector when error occurs")
				}
				return
			}

			if len(errs) > 0 {
				t.Fatalf("Unexpected errors: %v", errs)
			}

			// Verify the selectors
			if tc.expectSelectAll {
				if !selector.Empty() {
					t.Error("Expected empty selector (everything)")
				}
				return
			}

			// Verify the match results
			for labelsStr, expected := range tc.expectedMatch {
				var labelsMap map[string]string
				_ = json.Unmarshal([]byte(labelsStr), &labelsMap)

				actual := matchesLabels(selector, labelsMap)
				if actual != expected {
					t.Errorf("For labels %v, expected %v but got %v",
						labelsMap, expected, actual)
				}
			}
		})
	}
}

func TestCheckItemConfig_Match(t *testing.T) {
	// Test case structure
	type testCase struct {
		name          string
		selectors     []corev1.NodeSelectorRequirement
		nodeLabels    map[string]string
		expectedMatch bool
	}

	// build the test cases
	testCases := []testCase{
		{
			name:          "nil selector should match all nodes",
			selectors:     nil,
			nodeLabels:    map[string]string{"key": "value"},
			expectedMatch: true,
		},
		{
			name:          "empty selector should match all nodes",
			selectors:     []corev1.NodeSelectorRequirement{},
			nodeLabels:    map[string]string{"key": "value"},
			expectedMatch: true,
		},
		{
			name: "exact match with In operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{"PPU-A"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-A"},
			expectedMatch: true,
		},
		{
			name: "non-match with In operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{"PPU-A"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-B"},
			expectedMatch: false,
		},
		{
			name: "match with multiple values in In operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{"PPU-A", "PPU-B", "PPU-C"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-B"},
			expectedMatch: true,
		},
		{
			name: "match with NotIn operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpNotIn,
					Values:   []string{"PPU-A"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-B"},
			expectedMatch: true,
		},
		{
			name: "non-match with NotIn operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpNotIn,
					Values:   []string{"PPU-A"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-A"},
			expectedMatch: false,
		},
		{
			name: "match with Exists operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpExists,
					Values:   []string{},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-A"},
			expectedMatch: true,
		},
		{
			name: "non-match with Exists operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpExists,
					Values:   []string{},
				},
			},
			nodeLabels:    map[string]string{"other-key": "value"},
			expectedMatch: false,
		},
		{
			name: "match with DoesNotExist operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpDoesNotExist,
					Values:   []string{},
				},
			},
			nodeLabels:    map[string]string{"other-key": "value"},
			expectedMatch: true,
		},
		{
			name: "non-match with DoesNotExist operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpDoesNotExist,
					Values:   []string{},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-A"},
			expectedMatch: false,
		},
		{
			name: "match with Gt operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpGt,
					Values:   []string{"32"},
				},
			},
			nodeLabels:    map[string]string{"gpu-memory": "40"},
			expectedMatch: true,
		},
		{
			name: "non-match with Gt operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpGt,
					Values:   []string{"40"},
				},
			},
			nodeLabels:    map[string]string{"gpu-memory": "32"},
			expectedMatch: false,
		},
		{
			name: "match with Lt operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpLt,
					Values:   []string{"40"},
				},
			},
			nodeLabels:    map[string]string{"gpu-memory": "32"},
			expectedMatch: true,
		},
		{
			name: "non-match with Lt operator",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpLt,
					Values:   []string{"32"},
				},
			},
			nodeLabels:    map[string]string{"gpu-memory": "40"},
			expectedMatch: false,
		},
		{
			name: "match with multiple requirements (AND logic)",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{"PPU-A", "PPU-B"},
				},
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpGt,
					Values:   []string{"32"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-B", "gpu-memory": "40"},
			expectedMatch: true,
		},
		{
			name: "non-match with multiple requirements (AND logic)",
			selectors: []corev1.NodeSelectorRequirement{
				{
					Key:      "gpu-type",
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{"PPU-A", "PPU-B"},
				},
				{
					Key:      "gpu-memory",
					Operator: corev1.NodeSelectorOpGt,
					Values:   []string{"32"},
				},
			},
			nodeLabels:    map[string]string{"gpu-type": "PPU-C", "gpu-memory": "40"},
			expectedMatch: false,
		},
		{
			name:          "empty node labels with non-empty selector",
			selectors:     []corev1.NodeSelectorRequirement{},
			nodeLabels:    map[string]string{},
			expectedMatch: true,
		},
	}

	// run the test
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Create a CheckItemConfig instance
			config := &CheckItemConfig{
				Name:      "test",
				Selectors: tc.selectors,
			}

			// Call the Validate method to set the selector field
			if err := config.Validate(0); err != nil {
				t.Fatalf("failed to validate config: %v", err)
			}

			// Call the Match method
			actualMatch := config.Match(tc.nodeLabels)

			// verify the result
			if actualMatch != tc.expectedMatch {
				t.Errorf("expected match %v, but got %v", tc.expectedMatch, actualMatch)
			}
		})
	}
}

func TestHealthMonitorConfig_Validate(t *testing.T) {
	// helper: build a NodeSelectorRequirement
	/*
		newRequirement := func(key string, operator corev1.NodeSelectorOperator, values []string) corev1.NodeSelectorRequirement {
			return corev1.NodeSelectorRequirement{
				Key:      key,
				Operator: operator,
				Values:   values,
			}
		}
	*/

	// Helper: create CheckItemConfig
	newCheckItemConfig := func(name string, enabled bool, selectors []corev1.NodeSelectorRequirement,
		actions CheckItemActions) *CheckItemConfig {
		return &CheckItemConfig{
			Name:      name,
			Enabled:   enabled,
			Selectors: selectors,
			Actions:   actions,
		}
	}

	// Helper: create CheckItemActions
	newCheckItemActions := func(eventEnabled, conditionEnabled, isolationEnabled bool) CheckItemActions {
		return CheckItemActions{
			Notify: EventPolicy{
				Enabled: eventEnabled,
			},
			Condition: ConditionPolicy{
				Enabled: conditionEnabled,
			},
			//IsolateDevices: DeviceIsolationPolicy{
			//	Enabled: isolationEnabled,
			//},
		}
	}

	// define the test cases
	testCases := []struct {
		name          string
		config        *HealthMonitorConfig
		expectError   bool
		expectedError string
	}{
		{
			name: "empty_config",
			config: &HealthMonitorConfig{
				Items: nil,
			},
			expectError:   false,
			expectedError: "",
		},
		{
			name: "empty_items",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{},
			},
			expectError:   false,
			expectedError: "",
		},
		{
			name: "valid_config_single_item",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
				},
			},
			expectError:   false,
			expectedError: "",
		},
		{
			name: "valid_config_multiple_items",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuMemoryError", true, nil,
						newCheckItemActions(true, true, false)),
					newCheckItemConfig("PpuThermalThrottling", true, nil,
						newCheckItemActions(true, false, false)),
				},
			},
			expectError:   false,
			expectedError: "",
		},
		{
			name: "duplicate_name",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "duplicated checking item name: PpuXid48Error",
		},
		{
			name: "empty_name",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("", true, nil,
						newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "checking item is invalid: name of checking item(index is 0) is empty",
		},
		{
			name: "invalid_selector",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, []corev1.NodeSelectorRequirement{
						{
							Key:      "key1",
							Operator: "InvalidOperator",
							Values:   []string{"value1"},
						},
					}, newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "checking item is invalid: selector of checkingItem(PpuXid48Error) is invalid: [unsupported operator: \"InvalidOperator\"]",
		},
		{
			name: "duplicate_name_and_empty_name",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("", true, nil,
						newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "duplicated checking item name: PpuXid48Error",
		},
		{
			name: "empty_name_and_duplicate_name",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuXid48Error", true, nil,
						newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "name of checking item(index is 0) is empty",
		},
		{
			name: "multiple_invalid_selectors",
			config: &HealthMonitorConfig{
				Items: []*CheckItemConfig{
					newCheckItemConfig("PpuXid48Error", true, []corev1.NodeSelectorRequirement{
						{
							Key:      "key1",
							Operator: "InvalidOperator1",
							Values:   []string{"value1"},
						},
					}, newCheckItemActions(true, true, true)),
					newCheckItemConfig("PpuMemoryError", true, []corev1.NodeSelectorRequirement{
						{
							Key:      "key2",
							Operator: "InvalidOperator2",
							Values:   []string{"value2"},
						},
					}, newCheckItemActions(true, true, true)),
				},
			},
			expectError:   true,
			expectedError: "checking item is invalid: selector of checkingItem(PpuXid48Error) is invalid: [unsupported operator: \"InvalidOperator1\"]",
		},
	}

	// iterate over all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()

			// Verify the error cases
			if tc.expectError {
				if err == nil {
					t.Fatal("Expected error but got nil")
				}

				if tc.expectedError != "" && !strings.Contains(err.Error(), tc.expectedError) {
					t.Errorf("Expected error '%s', but got '%s'", tc.expectedError, err.Error())
				}
				return
			}

			// Verify the no-error case
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
		})
	}
}
