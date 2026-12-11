// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"context"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	apitypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestCheckpoint_Update(t *testing.T) {
	// build the test cases
	tests := []struct {
		name            string
		setupReport     func() *specs.Report
		setupCheckpoint func() *Checkpoint
		expectedUpdate  bool
		expectedItems   map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem
	}{
		{
			name: "empty report test - report.CheckerResults is nil",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: nil,
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: false,
			expectedItems:  map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{},
		},
		{
			name: "empty report test - no checkers triggered",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: make(map[specs.CheckerName]*specs.Result),
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: false,
			expectedItems:  map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{},
		},
		{
			name: "checker failure test",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"testChecker": {
							State: specs.Failed,
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: false,
			expectedItems:  map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{},
		},
		{
			name: "no failure items test",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"testChecker": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"testChecker": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateSucceeded,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: false,
			expectedItems:  map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{},
		},
		{
			name: "new failure item test - a new failure item appears",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"testChecker": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"testChecker": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: true,
			expectedItems: map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
				"testChecker": {
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				},
			},
		},
		{
			name: "multiple failure items test",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"testChecker": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"testChecker": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
							{
								Id: "item2",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: true,
			expectedItems: map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
				"testChecker": {
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
					"item2": {
						Id: "item2",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				},
			},
		},
		{
			name: "failure item recovery test - a previously failed item now succeeds",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"testChecker": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"testChecker": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateSucceeded,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				// Set the initial state with one failure item
				cp.items["testChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				}
				return cp
			},
			expectedUpdate: true,
			expectedItems: map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
				"testChecker": {},
			},
		},
		{
			name: "multiple checkers test",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"checker1": {
							State: specs.Succeeded,
						},
						"checker2": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"checker1": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
						},
						"checker2": {
							{
								Id: "item2",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: true,
			expectedItems: map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
				"checker1": {
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				},
				"checker2": {
					"item2": {
						Id: "item2",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				},
			},
		},
		{
			name: "mixed state test - some checkers fail, some have updates",
			setupReport: func() *specs.Report {
				return &specs.Report{
					CheckerResults: map[specs.CheckerName]*specs.Result{
						"checker1": {
							State: specs.Failed,
						},
						"checker2": {
							State: specs.Succeeded,
						},
					},
					CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
						"checker2": {
							{
								Id: "item1",
								Status: specs.CheckingItemStatus{
									State: specs.CheckingItemStateFailed,
								},
							},
						},
					},
				}
			},
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedUpdate: true,
			expectedItems: map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
				"checker2": {
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
					},
				},
			},
		},
	}

	// Run all test cases
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp := tt.setupCheckpoint()
			report := tt.setupReport()

			// Execute the Update method
			updated := cp.Update(report)

			// Verify the update result
			assert.Equal(t, tt.expectedUpdate, updated, "Update return value mismatch")

			// Verify the cache state
			cp.lock.Lock()
			defer cp.lock.Unlock()

			// Check the number of items
			assert.Equal(t, len(tt.expectedItems), len(cp.items), "cached checker count mismatch")

			// Check each checker's items
			for checkerName, expectedItems := range tt.expectedItems {
				actualItems, exists := cp.items[checkerName]
				assert.True(t, exists, "missing checker: %s", checkerName)
				assert.Equal(t, len(expectedItems), len(actualItems), "item count mismatch for checker %s", checkerName)

				for itemID, expectedItem := range expectedItems {
					actualItem, exists := actualItems[itemID]
					assert.True(t, exists, "missing item: %s", itemID)
					assert.Equal(t, expectedItem.Id, actualItem.Id, "item ID mismatch")
					assert.Equal(t, expectedItem.Status.State, actualItem.Status.State, "item state mismatch")
				}
			}
		})
	}
}

func TestCheckpoint_Build(t *testing.T) {
	tests := []struct {
		name               string
		setupCheckpoint    func() *Checkpoint
		expectedEvents     []specs.EventRule
		expectedConditions map[string]specs.ConditionRule
		expectedDevices    map[specs.AffectedDevice]bool
	}{
		{
			name: "empty cache test",
			setupCheckpoint: func() *Checkpoint {
				return NewCheckpoint("")
			},
			expectedEvents:     []specs.EventRule{},
			expectedConditions: map[string]specs.ConditionRule{},
			expectedDevices:    map[specs.AffectedDevice]bool{},
		},
		{
			name: "no failed checking items test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items["successChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateSucceeded,
						},
						SuggestedActions: specs.SuggestedActions{
							Notification: specs.NotificationPolicy{
								Enabled: true,
								Events: specs.EventNotification{
									Enabled: true,
									Rules:   []specs.EventRule{{Reason: "SuccessEvent"}},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents:     []specs.EventRule{},
			expectedConditions: map[string]specs.ConditionRule{},
			expectedDevices:    map[specs.AffectedDevice]bool{},
		},
		{
			name: "failed checking item with notifications disabled test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items["failedChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
						SuggestedActions: specs.SuggestedActions{
							Notification: specs.NotificationPolicy{
								Enabled: false,
								Events: specs.EventNotification{
									Enabled: true,
									Rules:   []specs.EventRule{{Reason: "ShouldNotSee"}},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents:     []specs.EventRule{},
			expectedConditions: map[string]specs.ConditionRule{},
			expectedDevices:    map[specs.AffectedDevice]bool{},
		},
		{
			name: "event-only notification test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items["eventChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
						SuggestedActions: specs.SuggestedActions{
							Notification: specs.NotificationPolicy{
								Enabled: true,
								Events: specs.EventNotification{
									Enabled: true,
									Rules: []specs.EventRule{
										{Reason: "Event1", Message: "First event"},
										{Reason: "Event2", Message: "Second event"},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{
				{Reason: "Event1", Message: "First event"},
				{Reason: "Event2", Message: "Second event"},
			},
			expectedConditions: map[string]specs.ConditionRule{},
			expectedDevices:    map[specs.AffectedDevice]bool{},
		},
		{
			name: "condition-only notification test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items["conditionChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
						SuggestedActions: specs.SuggestedActions{
							Notification: specs.NotificationPolicy{
								Enabled: true,
								Conditions: specs.ConditionNotification{
									Enabled: true,
									Rules: []specs.ConditionRule{
										{Type: "ConditionType1", Status: "True", Reason: "Reason1"},
										{Type: "ConditionType2", Status: "False", Reason: "Reason2"},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{},
			expectedConditions: map[string]specs.ConditionRule{
				"ConditionType1": {Type: "ConditionType1", Status: "True", Reason: "Reason1"},
				"ConditionType2": {Type: "ConditionType2", Status: "False", Reason: "Reason2"},
			},
			expectedDevices: map[specs.AffectedDevice]bool{},
		},
		{
			name: "event and condition notifications both enabled test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items["mixedChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
					"item1": {
						Id: "item1",
						Status: specs.CheckingItemStatus{
							State: specs.CheckingItemStateFailed,
						},
						SuggestedActions: specs.SuggestedActions{
							Notification: specs.NotificationPolicy{
								Enabled: true,
								Events: specs.EventNotification{
									Enabled: true,
									Rules: []specs.EventRule{
										{Reason: "MixedEvent", Message: "Mixed message"},
									},
								},
								Conditions: specs.ConditionNotification{
									Enabled: true,
									Rules: []specs.ConditionRule{
										{Type: "MixedCondition", Status: "True", Reason: "MixedReason"},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{
				{Reason: "MixedEvent", Message: "Mixed message"},
			},
			expectedConditions: map[string]specs.ConditionRule{
				"MixedCondition": {Type: "MixedCondition", Status: "True", Reason: "MixedReason"},
			},
			expectedDevices: map[specs.AffectedDevice]bool{},
		},
		{
			name: "multiple checkers test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items = map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
					"checker1": {
						"item1": {
							Id: "item1",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
							},
							SuggestedActions: specs.SuggestedActions{
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Events: specs.EventNotification{
										Enabled: true,
										Rules: []specs.EventRule{
											{Reason: "EventFromChecker1"},
										},
									},
									Conditions: specs.ConditionNotification{
										Enabled: true,
										Rules: []specs.ConditionRule{
											{Type: "Condition1", Status: "True"},
										},
									},
								},
							},
						},
					},
					"checker2": {
						"item2": {
							Id: "item2",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
							},
							SuggestedActions: specs.SuggestedActions{
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Events: specs.EventNotification{
										Enabled: true,
										Rules: []specs.EventRule{
											{Reason: "EventFromChecker2"},
										},
									},
									Conditions: specs.ConditionNotification{
										Enabled: true,
										Rules: []specs.ConditionRule{
											{Type: "Condition2", Status: "False"},
										},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{
				{Reason: "EventFromChecker1"},
				{Reason: "EventFromChecker2"},
			},
			expectedConditions: map[string]specs.ConditionRule{
				"Condition1": {Type: "Condition1", Status: "True"},
				"Condition2": {Type: "Condition2", Status: "False"},
			},
			expectedDevices: map[specs.AffectedDevice]bool{},
		},
		{
			name: "duplicate condition types test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items = map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
					"checker1": {
						"item1": {
							Id: "item1",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
							},
							SuggestedActions: specs.SuggestedActions{
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Conditions: specs.ConditionNotification{
										Enabled: true,
										Rules: []specs.ConditionRule{
											{Type: "DuplicateCondition", Status: "True", Reason: "SameReason"},
										},
									},
								},
							},
						},
					},
					"checker2": {
						"item2": {
							Id: "item2",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
							},
							SuggestedActions: specs.SuggestedActions{
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Conditions: specs.ConditionNotification{
										Enabled: true,
										Rules: []specs.ConditionRule{
											{Type: "DuplicateCondition", Status: "True", Reason: "SameReason"},
										},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{},
			expectedConditions: map[string]specs.ConditionRule{
				"DuplicateCondition": {Type: "DuplicateCondition", Status: "True", Reason: "SameReason"},
			},
			expectedDevices: map[specs.AffectedDevice]bool{},
		},
		{
			name: "isolate device policy test",
			setupCheckpoint: func() *Checkpoint {
				cp := NewCheckpoint("")
				cp.items = map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem{
					"deviceChecker1": {
						"item1": {
							Id: "item1",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
								AffectedDevices: []specs.AffectedDevice{
									{
										ID:   "device1",
										Type: specs.DeviceTypePPU,
									},
									{
										ID:   "device2",
										Type: specs.DeviceTypePPU,
									},
								},
							},
							SuggestedActions: specs.SuggestedActions{
								IsolateDevicePolicy: specs.IsolateDevicePolicyList,
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Events: specs.EventNotification{
										Enabled: true,
										Rules: []specs.EventRule{
											{Reason: "DeviceIsolation1"},
										},
									},
								},
							},
						},
					},
					"deviceChecker2": {
						"item2": {
							Id: "item2",
							Status: specs.CheckingItemStatus{
								State: specs.CheckingItemStateFailed,
								AffectedDevices: []specs.AffectedDevice{
									{
										ID:   "device2",
										Type: specs.DeviceTypePPU,
									},
									{
										ID:   "device3",
										Type: specs.DeviceTypePPU,
									},
								},
							},
							SuggestedActions: specs.SuggestedActions{
								IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
								Notification: specs.NotificationPolicy{
									Enabled: true,
									Events: specs.EventNotification{
										Enabled: true,
										Rules: []specs.EventRule{
											{Reason: "DeviceIsolation2"},
										},
									},
								},
							},
						},
					},
				}
				return cp
			},
			expectedEvents: []specs.EventRule{
				{Reason: "DeviceIsolation1"},
				{Reason: "DeviceIsolation2"},
			},
			expectedConditions: map[string]specs.ConditionRule{},
			expectedDevices: map[specs.AffectedDevice]bool{
				{
					ID:   "device1",
					Type: specs.DeviceTypePPU,
				}: true,
				{
					ID:   "device2",
					Type: specs.DeviceTypePPU,
				}: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp := tt.setupCheckpoint()
			_, events, conditions, affectedDevices := cp.Build()

			// Verify the event rules
			assert.Equal(t, len(tt.expectedEvents), len(events), "event rule count mismatch")
			expected := map[specs.EventRule]bool{}
			actual := map[specs.EventRule]bool{}
			for _, e := range tt.expectedEvents {
				expected[e] = true
			}
			for _, e := range events {
				actual[e] = true
			}
			assert.Equal(t, expected, actual, "event rules mismatch")

			// Verify the condition rules
			assert.Equal(t, len(tt.expectedConditions), len(conditions), "condition rule count mismatch")
			for k, expected := range tt.expectedConditions {
				actual, exists := conditions[k]
				assert.True(t, exists, "missing condition type: %s", k)
				assert.Equal(t, expected.Type, actual.Type, "condition type mismatch")
				assert.Equal(t, expected.Status, actual.Status, "condition status mismatch")
				assert.Equal(t, expected.Reason, actual.Reason, "condition reason mismatch")
			}

			// Verify the affected devices
			assert.Equal(t, len(tt.expectedDevices), len(affectedDevices), "affected device count mismatch")
			for device := range tt.expectedDevices {
				_, exists := affectedDevices[device]
				assert.True(t, exists, "missing affected device: %s", device)
			}
		})
	}
}

func TestNotifier_updateNodeConditions(t *testing.T) {
	// Initialize logging

	// Set up the Kubernetes scheme
	_ = corev1.AddToScheme(scheme.Scheme)

	// Test node name
	nodeName := "test-node"

	// build the test cases
	testCases := []struct {
		name             string
		initialNode      *corev1.Node
		inputConditions  map[string]specs.ConditionRule
		expectedNodeFunc func() *corev1.Node
		expectError      bool
	}{
		{
			name: "success_with_empty_conditions",
			initialNode: &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{Name: nodeName},
				Status: corev1.NodeStatus{
					Conditions: []corev1.NodeCondition{},
				},
			},
			inputConditions: map[string]specs.ConditionRule{
				"TestCondition": {
					Type:    "TestCondition",
					Reason:  "TestReason",
					Message: "Test message",
				},
			},
			expectedNodeFunc: func() *corev1.Node {
				return &corev1.Node{
					ObjectMeta: metav1.ObjectMeta{Name: nodeName},
					Status: corev1.NodeStatus{
						Conditions: []corev1.NodeCondition{
							{
								Type:    "TestCondition",
								Status:  corev1.ConditionTrue,
								Reason:  "TestReason",
								Message: CONDITION_FROM_KEY + ";Test message",
							},
						},
					},
				}
			},
			expectError: false,
		},
		{
			name: "success_with_existing_conditions",
			initialNode: &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{Name: nodeName},
				Status: corev1.NodeStatus{
					Conditions: []corev1.NodeCondition{
						{
							Type:    "ExistingCondition",
							Status:  corev1.ConditionTrue,
							Reason:  "ExistingReason",
							Message: "Existing message",
						},
						{
							Type:    "MonitorCondition",
							Status:  corev1.ConditionTrue,
							Reason:  "MonitorReason",
							Message: CONDITION_FROM_KEY + ";Monitor message",
						},
					},
				},
			},
			inputConditions: map[string]specs.ConditionRule{
				"NewCondition": {
					Type:    "NewCondition",
					Reason:  "NewReason",
					Message: "New message",
				},
			},
			expectedNodeFunc: func() *corev1.Node {
				return &corev1.Node{
					ObjectMeta: metav1.ObjectMeta{Name: nodeName},
					Status: corev1.NodeStatus{
						Conditions: []corev1.NodeCondition{
							{
								Type:    "ExistingCondition",
								Status:  corev1.ConditionTrue,
								Reason:  "ExistingReason",
								Message: "Existing message",
							},
							{
								Type:    "NewCondition",
								Status:  corev1.ConditionTrue,
								Reason:  "NewReason",
								Message: CONDITION_FROM_KEY + ";New message",
							},
						},
					},
				}
			},
			expectError: false,
		},
		{
			name: "success_with_no_input_conditions",
			initialNode: &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{Name: nodeName},
				Status: corev1.NodeStatus{
					Conditions: []corev1.NodeCondition{
						{
							Type:    "MonitorCondition",
							Status:  corev1.ConditionTrue,
							Reason:  "MonitorReason",
							Message: CONDITION_FROM_KEY + ";Monitor message",
						},
						{
							Type:    "OtherCondition",
							Status:  corev1.ConditionTrue,
							Reason:  "OtherReason",
							Message: "Other message",
						},
					},
				},
			},
			inputConditions: map[string]specs.ConditionRule{},
			expectedNodeFunc: func() *corev1.Node {
				return &corev1.Node{
					ObjectMeta: metav1.ObjectMeta{Name: nodeName},
					Status: corev1.NodeStatus{
						Conditions: []corev1.NodeCondition{
							{
								Type:    "OtherCondition",
								Status:  corev1.ConditionTrue,
								Reason:  "OtherReason",
								Message: "Other message",
							},
						},
					},
				}
			},
			expectError: false,
		},
		{
			name:        "error_on_node_get",
			initialNode: nil, // simulate a non-existent node
			inputConditions: map[string]specs.ConditionRule{
				"TestCondition": {
					Type:    "TestCondition",
					Reason:  "TestReason",
					Message: "Test message",
				},
			},
			expectedNodeFunc: func() *corev1.Node {
				return nil
			},
			expectError: true,
		},
		{
			name: "handles_conflict_retry",
			initialNode: &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: nodeName,
					// Add a resource version to simulate a conflict
					ResourceVersion: "1",
				},
				Status: corev1.NodeStatus{
					Conditions: []corev1.NodeCondition{},
				},
			},
			inputConditions: map[string]specs.ConditionRule{
				"TestCondition": {
					Type:    "TestCondition",
					Reason:  "TestReason",
					Message: "Test message",
				},
			},
			expectedNodeFunc: func() *corev1.Node {
				return &corev1.Node{
					ObjectMeta: metav1.ObjectMeta{
						Name:            nodeName,
						ResourceVersion: "2", // expected resource version has been updated
					},
					Status: corev1.NodeStatus{
						Conditions: []corev1.NodeCondition{
							{
								Type:    "TestCondition",
								Status:  corev1.ConditionTrue,
								Reason:  "TestReason",
								Message: CONDITION_FROM_KEY + ";Test message",
							},
						},
					},
				}
			},
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Prepare the object list
			objs := []runtime.Object{}
			if tc.initialNode != nil {
				objs = append(objs, tc.initialNode.DeepCopy())
			}

			// Create a fake client
			fakeClient := fake.NewClientBuilder().
				WithRuntimeObjects(objs...).
				Build()

			// Create a notifier
			notifier := &Notifier{
				client:                  fakeClient,
				nodeName:                nodeName,
				logger:                  logr.Discard(),
				lock:                    new(sync.Mutex),
				updateNodeConditionLock: new(sync.Mutex),
			}

			// run the test
			err := notifier.updateNodeConditions(tc.inputConditions)

			// verify the error
			if (err != nil) != tc.expectError {
				t.Fatalf("expected error: %v, got: %v", tc.expectError, err)
			}

			if tc.expectError {
				return
			}

			// Get the updated node
			updatedNode := &corev1.Node{}
			err = fakeClient.Get(context.Background(), apitypes.NamespacedName{Name: nodeName}, updatedNode)
			if err != nil {
				t.Fatalf("failed to get updated node: %v", err)
			}

			// Verify the node conditions
			expectedNode := tc.expectedNodeFunc()
			if expectedNode == nil {
				return
			}

			// Compare node conditions
			if len(updatedNode.Status.Conditions) != len(expectedNode.Status.Conditions) {
				t.Fatalf("expected %d conditions, got %d", len(expectedNode.Status.Conditions), len(updatedNode.Status.Conditions))
			}

			for i, expectedCond := range expectedNode.Status.Conditions {
				actualCond := updatedNode.Status.Conditions[i]

				if actualCond.Type != expectedCond.Type {
					t.Errorf("condition %d type mismatch: expected %s, got %s", i, expectedCond.Type, actualCond.Type)
				}

				if actualCond.Status != expectedCond.Status {
					t.Errorf("condition %d status mismatch: expected %v, got %v", i, expectedCond.Status, actualCond.Status)
				}

				if actualCond.Reason != expectedCond.Reason {
					t.Errorf("condition %d reason mismatch: expected %s, got %s", i, expectedCond.Reason, actualCond.Reason)
				}

				if !strings.Contains(actualCond.Message, expectedCond.Message) {
					t.Errorf("condition %d message mismatch: expected to contain %s, got %s", i, expectedCond.Message, actualCond.Message)
				}
			}
		})
	}
}

func TestNotifier_EndToEnd(t *testing.T) {
	t.Skip("Skipping: requires a running Kubernetes cluster")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	logger := log.GetLogger()

	// 1. Set up the test environment
	testNodeName := ""
	testNamespace := "default"
	tempDir, err := os.MkdirTemp("", "ppu-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir) // clean up the temp directory

	// 2. Create the Kubernetes client
	kubeConfig := types.KubeConfig{
		KubeFile: "", // use the default kubeconfig
	}
	_, restConfig, clientSet, err := utils.InitKubeClient(kubeConfig)
	if err != nil {
		t.Fatalf("Failed to init kube client: %v", err)
	}

	// Create a controller-runtime client
	cli, err := client.New(restConfig, client.Options{
		Scheme: runscheme,
	})
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// 3. Prepare the test node (use an existing node or create a test node)
	nodes := &corev1.NodeList{}
	if err := cli.List(ctx, nodes); err != nil {
		t.Fatalf("Failed to list nodes: %v", err)
	}
	if len(nodes.Items) == 0 {
		t.Skip("No nodes available for testing")
	}

	// Use the first node for testing
	testNode := &nodes.Items[0]
	testNodeName = testNode.Name
	t.Logf("Using node %s for testing", testNodeName)
	os.Setenv("NODE_NAME", testNodeName)
	// 4. Initialize the Notifier
	reportChan := make(chan *specs.Report, 1)
	notifierConfig := &NotifierConfig{
		KubeFile:   "",
		ReportChan: reportChan,
	}
	clientSet, recorder, cli, err := utils.GetClientAndRecorder(*logger, "")
	notifier, err := NewNotifier(notifierConfig, clientSet, recorder, cli)
	if err != nil {
		t.Fatalf("Failed to create notifier: %v", err)
	}
	notifier.nodeName = testNodeName

	// 5. Start the Notifier and send a test report
	go notifier.Run(ctx)

	// Prepare test report data
	testReport := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			"gpu-health-checker": {
				State: specs.Succeeded,
			},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			"gpu-health-checker": {
				{
					Id: "gpu-0-failure",
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateFailed,
						AffectedDevices: []specs.AffectedDevice{
							{
								Type: specs.DeviceTypePPU,
								ID:   "0",
							},
						},
					},
					SuggestedActions: specs.SuggestedActions{
						IsolateDevicePolicy: specs.IsolateDevicePolicyList,
						Notification: specs.NotificationPolicy{
							Enabled: true,
							Events: specs.EventNotification{
								Enabled: true,
								Rules: []specs.EventRule{
									{
										Type:    corev1.EventTypeWarning,
										Reason:  "GpuFailure",
										Message: "GPU 0 has failed",
									},
								},
							},
							Conditions: specs.ConditionNotification{
								Enabled: true,
								Rules: []specs.ConditionRule{
									{
										Type:    "GPUHealth",
										Reason:  "GpuFailure",
										Message: "GPU 0 has failed",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// 6. Send a test report and wait for processing
	reportChan <- testReport

	// 7. Verify the event was sent correctly
	t.Log("Verifying events...")
	eventFound := false
	for i := 0; i < 30; i++ {
		events, err := clientSet.CoreV1().Events(testNamespace).List(ctx, metav1.ListOptions{
			FieldSelector: fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=Node", testNodeName),
		})
		if err != nil {
			t.Logf("Failed to list events: %v", err)
		} else {
			for _, event := range events.Items {
				if event.Reason == "GpuFailure" && strings.Contains(event.Message, "GPU 0 has failed") {
					eventFound = true
					t.Logf("Found expected event: %s", event.Message)
					break
				}
			}
		}

		if eventFound {
			break
		}
		time.Sleep(2 * time.Second)
	}

	if !eventFound {
		t.Error("Expected event not found after multiple attempts")
	}

	// 8. Verify the node condition was updated correctly
	t.Log("Verifying node conditions...")
	conditionFound := false
	for i := 0; i < 30; i++ {
		node := &corev1.Node{}
		if err := cli.Get(ctx, client.ObjectKey{Name: testNodeName}, node); err != nil {
			t.Logf("Failed to get node: %v", err)
		} else {
			for _, condition := range node.Status.Conditions {
				if condition.Type == "GPUHealth" &&
					condition.Reason == "GpuFailure" &&
					strings.Contains(condition.Message, "GPU 0 has failed") {
					conditionFound = true
					t.Logf("Found expected node condition: %s", condition.Message)
					break
				}
			}
		}

		if conditionFound {
			break
		}
		time.Sleep(2 * time.Second)
	}

	if !conditionFound {
		t.Error("Expected node condition not found after multiple attempts")
	}

	// 12. Clean up the test environment
	t.Log("Cleaning up test environment...")

	// Clean up node conditions
	if conditionFound {
		err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
			node := &corev1.Node{}
			if err := cli.Get(ctx, client.ObjectKey{Name: testNodeName}, node); err != nil {
				return err
			}

			newConditions := []corev1.NodeCondition{}
			for _, condition := range node.Status.Conditions {
				if !strings.Contains(condition.Message, CONDITION_FROM_KEY) {
					newConditions = append(newConditions, condition)
				}
			}

			node.Status.Conditions = newConditions
			return cli.Status().Update(ctx, node)
		})

		if err != nil {
			t.Logf("Failed to clean up node conditions: %v", err)
		}
	}
}
