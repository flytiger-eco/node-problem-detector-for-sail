// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckingItemStatusDeepCopy(t *testing.T) {
	type C struct {
		Key1   string
		Value1 int
		Ids    []string
		Data   map[string]string
	}
	cdata := C{
		Key1:   "value1",
		Value1: 123,
		Ids:    []string{"id1", "id2"},
		Data: map[string]string{
			"abc": "dev",
		},
	}
	testCases := []struct {
		name     string
		setup    func() CheckingItemStatus
		validate func(t *testing.T, original, copy CheckingItemStatus)
	}{
		{
			name: "Empty struct",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data:            map[string]any{},
					AffectedDevices: []AffectedDevice{},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original, copy)
				assert.NotSame(t, &original, &copy)
			},
		},
		{
			name: "Basic fields",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Checker:              "testChecker",
					DetectedAt:           123456,
					State:                CheckingItemStateFailed,
					Message:              "Test error message",
					IncludeTimestampInID: true,
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.Checker, copy.Checker)
				assert.Equal(t, original.DetectedAt, copy.DetectedAt)
				assert.Equal(t, original.State, copy.State)
				assert.Equal(t, original.Message, copy.Message)
				assert.Equal(t, original.IncludeTimestampInID, copy.IncludeTimestampInID)
				assert.NotSame(t, &original, &copy)
			},
		},
		{
			name: "AffectedDevices - empty slice",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					AffectedDevices: []AffectedDevice{},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.AffectedDevices, copy.AffectedDevices)
				assert.Empty(t, copy.AffectedDevices)
			},
		},
		{
			name: "AffectedDevices - single element",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					AffectedDevices: []AffectedDevice{
						{Type: "GPU", ID: "gpu0"},
					},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.AffectedDevices, copy.AffectedDevices)

				// modifying the copy must not affect the original
				copy.AffectedDevices[0].ID = "gpu1"
				assert.Equal(t, DeviceId("gpu0"), original.AffectedDevices[0].ID)
				assert.Equal(t, DeviceId("gpu1"), copy.AffectedDevices[0].ID)
			},
		},
		{
			name: "AffectedDevices - multiple elements",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					AffectedDevices: []AffectedDevice{
						{Type: "GPU", ID: "gpu0"},
						{Type: "NIC", ID: "nic0"},
					},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.AffectedDevices, copy.AffectedDevices)
				//assert.NotSame(t, original.AffectedDevices, copy.AffectedDevices)
				//assert.Len(t, copy.AffectedDevices, 2)

				// modifying the copy must not affect the original
				copy.AffectedDevices[0].ID = "gpu1"
				assert.Equal(t, DeviceId("gpu0"), original.AffectedDevices[0].ID)
				assert.Equal(t, DeviceId("gpu1"), copy.AffectedDevices[0].ID)
			},
		},
		{
			name: "Data map - empty",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data: map[string]any{},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.Data, copy.Data)
				//assert.NotSame(t, original.Data, copy.Data)
				assert.Empty(t, copy.Data)
			},
		},
		{
			name: "Data map - with values",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data: map[string]any{
						"driverVersion": "1.0.0",
						"gpuModel":      "PPU Accelerator B",
						"info":          cdata,
					},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Equal(t, original.Data, copy.Data)
				//assert.NotSame(t, original.Data, copy.Data)

				// modifying the copy must not affect the original
				fmt.Printf("cpy.Data: %v\n", copy.Data)
				copy.Data["driverVersion"] = "2.0.0"
				assert.Equal(t, "1.0.0", original.Data["driverVersion"])
				assert.Equal(t, "2.0.0", copy.Data["driverVersion"])
				c1Data := copy.Data["info"].(C)
				c2Data := original.Data["info"].(C)
				c1Data.Value1 = 456
				assert.NotEqual(t, c1Data.Value1, c2Data.Value1)
			},
		},
		{
			name: "Data map - different value types",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data: map[string]any{
						"intVal":    42,
						"floatVal":  3.14,
						"boolVal":   true,
						"stringVal": "test",
						"sliceVal":  []int{1, 2, 3},
						"mapVal":    map[string]int{"a": 1, "b": 2},
					},
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				// Verify all value types are copied correctly
				assert.Equal(t, original.Data["intVal"], copy.Data["intVal"])
				assert.Equal(t, original.Data["floatVal"], copy.Data["floatVal"])
				assert.Equal(t, original.Data["boolVal"], copy.Data["boolVal"])
				assert.Equal(t, original.Data["stringVal"], copy.Data["stringVal"])
				assert.Equal(t, original.Data["sliceVal"], copy.Data["sliceVal"])
				assert.Equal(t, original.Data["mapVal"], copy.Data["mapVal"])

				// modifying the copy must not affect the original
				copy.Data["intVal"] = 100
				assert.NotEqual(t, original.Data["intVal"], copy.Data["intVal"])
			},
		},
		{
			name: "All fields - comprehensive test",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data: map[string]any{
						"driverVersion": "1.0.0",
						"gpuModel":      "PPU Accelerator B",
					},
					Checker:    "gpuChecker",
					DetectedAt: 1234567890,
					State:      CheckingItemStateFailed,
					AffectedDevices: []AffectedDevice{
						{Type: "GPU", ID: "gpu1"},
						{Type: "GPU", ID: "gpu2"},
					},
					Message:              "GPU error detected",
					IncludeTimestampInID: true,
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				// Verify all fields are copied correctly
				assert.Equal(t, original.Checker, copy.Checker)
				assert.Equal(t, original.DetectedAt, copy.DetectedAt)
				assert.Equal(t, original.State, copy.State)
				assert.Equal(t, original.Message, copy.Message)
				assert.Equal(t, original.IncludeTimestampInID, copy.IncludeTimestampInID)
				assert.Equal(t, original.AffectedDevices, copy.AffectedDevices)
				assert.Equal(t, original.Data, copy.Data)

				// Verify the pointers differ (deep copy)
				assert.NotSame(t, &original, &copy)
				//assert.NotSame(t, original.AffectedDevices, copy.AffectedDevices)
				//assert.NotSame(t, original.Data, copy.Data)

				// modifying the copy must not affect the original
				copy.Data["driverVersion"] = "2.0.0"
				copy.AffectedDevices[0].ID = "gpu1_modified"
				copy.Message = "Modified message"

				// Verify the original object is unmodified
				assert.Equal(t, "1.0.0", original.Data["driverVersion"])
				assert.Equal(t, DeviceId("gpu1"), original.AffectedDevices[0].ID)
				assert.Equal(t, "GPU error detected", original.Message)
			},
		},
		{
			name: "Nil Data map",
			setup: func() CheckingItemStatus {
				return CheckingItemStatus{
					Data: nil,
				}
			},
			validate: func(t *testing.T, original, copy CheckingItemStatus) {
				assert.Nil(t, original.Data)
				//assert.Nil(t, copy.Data)
				assert.NotSame(t, &original, &copy)
			},
		},
	}

	// Loop through all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			original := tc.setup()
			copy := original.Clone()
			tc.validate(t, original, *copy)
		})
	}
}

func TestCheckingItemClone(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func() CheckingItem
		validate func(t *testing.T, original, clone *CheckingItem)
	}{
		{
			name: "Empty struct",
			setup: func() CheckingItem {
				return CheckingItem{
					Checkers: []CheckerName{},
					Introduction: Introduction{
						References: []string{},
						Zh:         []string{},
						En:         []string{},
					},
					Args: map[string]string{},
					Status: CheckingItemStatus{
						Data:            map[string]any{},
						AffectedDevices: []AffectedDevice{},
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Id, clone.Id)
				assert.Equal(t, original.Disabled, clone.Disabled)
				assert.Equal(t, original.Name, clone.Name)
				assert.Equal(t, original.Type, clone.Type)
				assert.Equal(t, original.Checkers, clone.Checkers)
				assert.Equal(t, original.Introduction, clone.Introduction)
				assert.Equal(t, original.Severity, clone.Severity)
				assert.Equal(t, original.SuggestedActions, clone.SuggestedActions)
				assert.Equal(t, original.Status, clone.Status)
				assert.Equal(t, original.Args, clone.Args)
			},
		},
		{
			name: "Basic fields",
			setup: func() CheckingItem {
				return CheckingItem{
					Id:       "id1",
					Disabled: true,
					Name:     "testItem",
					Type:     "gpu",
					Severity: SeverityCritical,
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Id, clone.Id)
				assert.Equal(t, original.Disabled, clone.Disabled)
				assert.Equal(t, original.Name, clone.Name)
				assert.Equal(t, original.Type, clone.Type)
				assert.Equal(t, original.Severity, clone.Severity)
			},
		},
		{
			name: "Checkers slice - empty",
			setup: func() CheckingItem {
				return CheckingItem{
					Checkers: []CheckerName{},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Checkers, clone.Checkers)
				//assert.NotSame(t, original.Checkers, clone.Checkers)
				assert.Empty(t, clone.Checkers)
			},
		},
		{
			name: "Checkers slice - with values",
			setup: func() CheckingItem {
				return CheckingItem{
					Checkers: []CheckerName{"checker1", "checker2"},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Checkers, clone.Checkers)
				assert.NotSame(t, &original.Checkers, &clone.Checkers)
				assert.Len(t, clone.Checkers, 2)

				// modifying the copy must not affect the original
				clone.Checkers[0] = "modified"
				assert.Equal(t, CheckerName("checker1"), original.Checkers[0])
				assert.Equal(t, CheckerName("modified"), clone.Checkers[0])
			},
		},
		{
			name: "Introduction - empty",
			setup: func() CheckingItem {
				return CheckingItem{
					Introduction: Introduction{
						References: []string{},
						Zh:         []string{},
						En:         []string{},
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Introduction, clone.Introduction)
				assert.NotSame(t, &original.Introduction, &clone.Introduction)
			},
		},
		{
			name: "Introduction - with values",
			setup: func() CheckingItem {
				return CheckingItem{
					Introduction: Introduction{
						References: []string{"ref1", "ref2"},
						Zh:         []string{"Chinese1", "Chinese2"},
						En:         []string{"en1", "en2"},
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Introduction, clone.Introduction)
				assert.NotSame(t, &original.Introduction, &clone.Introduction)

				// modifying the copy must not affect the original
				clone.Introduction.References[0] = "modified"
				assert.Equal(t, "ref1", original.Introduction.References[0])
				assert.Equal(t, "modified", clone.Introduction.References[0])
			},
		},
		{
			name: "SuggestedActions - empty",
			setup: func() CheckingItem {
				return CheckingItem{
					SuggestedActions: SuggestedActions{},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.SuggestedActions, clone.SuggestedActions)
				assert.NotSame(t, &original.SuggestedActions, &clone.SuggestedActions)
			},
		},
		{
			name: "SuggestedActions - with values",
			setup: func() CheckingItem {
				return CheckingItem{
					SuggestedActions: SuggestedActions{
						IsolateDevicePolicy: IsolateDevicePolicyAll,
						Notification: NotificationPolicy{
							Enabled: true,
							Events: EventNotification{
								Enabled:   true,
								EmitCount: 3,
								Rules: []EventRule{
									{Type: "Warning", Reason: "HighTemp", Message: "Temperature too high"},
								},
							},
							Conditions: ConditionNotification{
								Enabled: true,
								Rules: []ConditionRule{
									{Type: "GPUError", Status: "True", Reason: "GPUFailure", Message: "GPU failure detected"},
								},
							},
						},
						RepairActionNames: []RepairActionName{RebootNode, RepairDevice},
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.SuggestedActions, clone.SuggestedActions)
				assert.NotSame(t, &original.SuggestedActions, &clone.SuggestedActions)

				// modifying the copy must not affect the original
				clone.SuggestedActions.Notification.Events.Rules[0].Message = "Modified message"
				assert.Equal(t, "Temperature too high", original.SuggestedActions.Notification.Events.Rules[0].Message)
				assert.Equal(t, "Modified message", clone.SuggestedActions.Notification.Events.Rules[0].Message)

				clone.SuggestedActions.RepairActionNames[0] = "ModifiedAction"
				assert.Equal(t, RebootNode, original.SuggestedActions.RepairActionNames[0])
				assert.Equal(t, RepairActionName("ModifiedAction"), clone.SuggestedActions.RepairActionNames[0])
			},
		},
		{
			name: "Status - empty",
			setup: func() CheckingItem {
				return CheckingItem{
					Status: CheckingItemStatus{
						Data:            map[string]any{},
						AffectedDevices: []AffectedDevice{},
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Status, clone.Status)
				assert.NotSame(t, &original.Status, &clone.Status)
			},
		},
		{
			name: "Status - with values",
			setup: func() CheckingItem {
				return CheckingItem{
					Status: CheckingItemStatus{
						Data: map[string]any{
							"driverVersion": "1.0.0",
							"gpuModel":      "PPU Accelerator B",
						},
						Checker:         "gpuChecker",
						DetectedAt:      1234567890,
						State:           CheckingItemStateFailed,
						AffectedDevices: []AffectedDevice{{Type: "GPU", ID: "gpu1"}},
						Message:         "GPU error detected",
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Status, clone.Status)
				assert.NotSame(t, &original.Status, &clone.Status)

				// modifying the copy must not affect the original
				clone.Status.Data["driverVersion"] = "2.0.0"
				assert.Equal(t, "1.0.0", original.Status.Data["driverVersion"])
				assert.Equal(t, "2.0.0", clone.Status.Data["driverVersion"])

				clone.Status.AffectedDevices[0].ID = "gpu2"
				assert.Equal(t, DeviceId("gpu1"), original.Status.AffectedDevices[0].ID)
				assert.Equal(t, DeviceId("gpu2"), clone.Status.AffectedDevices[0].ID)
			},
		},
		{
			name: "Args map - empty",
			setup: func() CheckingItem {
				return CheckingItem{
					Args: map[string]string{},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Args, clone.Args)
				assert.NotSame(t, &original.Args, &clone.Args)
				assert.Empty(t, clone.Args)
			},
		},
		{
			name: "Args map - with values",
			setup: func() CheckingItem {
				return CheckingItem{
					Args: map[string]string{
						"arg1": "value1",
						"arg2": "value2",
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				assert.Equal(t, original.Args, clone.Args)
				assert.NotSame(t, &original.Args, &clone.Args)

				// modifying the copy must not affect the original
				clone.Args["arg1"] = "modified"
				assert.Equal(t, "value1", original.Args["arg1"])
				assert.Equal(t, "modified", clone.Args["arg1"])
			},
		},
		{
			name: "All fields - comprehensive test",
			setup: func() CheckingItem {
				return CheckingItem{
					Id:       "id1",
					Disabled: true,
					Name:     "gpuCheck",
					Type:     "gpu",
					Checkers: []CheckerName{"checker1", "checker2"},
					Introduction: Introduction{
						References: []string{"ref1", "ref2"},
						Zh:         []string{"Chinese1", "Chinese2"},
						En:         []string{"en1", "en2"},
					},
					Severity: SeverityCritical,
					SuggestedActions: SuggestedActions{
						IsolateDevicePolicy: IsolateDevicePolicyAll,
						Notification: NotificationPolicy{
							Enabled: true,
							Events: EventNotification{
								Enabled:   true,
								EmitCount: 3,
								Rules: []EventRule{
									{Type: "Warning", Reason: "HighTemp", Message: "Temperature too high"},
								},
							},
							Conditions: ConditionNotification{
								Enabled: true,
								Rules: []ConditionRule{
									{Type: "GPUError", Status: "True", Reason: "GPUFailure", Message: "GPU failure detected"},
								},
							},
						},
						RepairActionNames: []RepairActionName{RebootNode, RepairDevice},
					},
					Status: CheckingItemStatus{
						Data: map[string]any{
							"driverVersion": "1.0.0",
							"gpuModel":      "PPU Accelerator B",
						},
						Checker:         "gpuChecker",
						DetectedAt:      1234567890,
						State:           CheckingItemStateFailed,
						AffectedDevices: []AffectedDevice{{Type: "GPU", ID: "gpu1"}},
						Message:         "GPU error detected",
					},
					Args: map[string]string{
						"arg1": "value1",
						"arg2": "value2",
					},
				}
			},
			validate: func(t *testing.T, original, clone *CheckingItem) {
				// Verify all fields are copied correctly
				assert.Equal(t, original.Id, clone.Id)
				assert.Equal(t, original.Disabled, clone.Disabled)
				assert.Equal(t, original.Name, clone.Name)
				assert.Equal(t, original.Type, clone.Type)
				assert.Equal(t, original.Checkers, clone.Checkers)
				assert.Equal(t, original.Introduction, clone.Introduction)
				assert.Equal(t, original.Severity, clone.Severity)
				assert.Equal(t, original.SuggestedActions, clone.SuggestedActions)
				assert.Equal(t, original.Status, clone.Status)
				assert.Equal(t, original.Args, clone.Args)

				// Verify the pointers differ (deep copy)
				assert.NotSame(t, &original, clone)
				assert.NotSame(t, &original.Introduction, &clone.Introduction)
				assert.NotSame(t, &original.SuggestedActions, &clone.SuggestedActions)
				assert.NotSame(t, &original.SuggestedActions.Notification, &clone.SuggestedActions.Notification)
				assert.NotSame(t, &original.SuggestedActions.Notification.Events, &clone.SuggestedActions.Notification.Events)
				assert.NotSame(t, &original.SuggestedActions.Notification.Conditions, &clone.SuggestedActions.Notification.Conditions)
				assert.NotSame(t, &original.Status, &clone.Status)
				assert.NotSame(t, &original.Args, &clone.Args)

				// modifying the copy must not affect the original
				clone.Id = "id2"
				clone.Checkers[0] = "modifiedChecker"
				clone.Introduction.References[0] = "modifiedRef"
				clone.SuggestedActions.Notification.Events.Rules[0].Message = "Modified message"
				clone.Status.Data["driverVersion"] = "2.0.0"
				clone.Args["arg1"] = "modifiedValue"

				// Verify the original object is unmodified
				assert.Equal(t, CheckingItemId("id1"), original.Id)
				assert.Equal(t, CheckerName("checker1"), original.Checkers[0])
				assert.Equal(t, "ref1", original.Introduction.References[0])
				assert.Equal(t, "Temperature too high", original.SuggestedActions.Notification.Events.Rules[0].Message)
				assert.Equal(t, "1.0.0", original.Status.Data["driverVersion"])
				assert.Equal(t, "value1", original.Args["arg1"])
			},
		},
	}

	// Loop through all test cases
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			original := tc.setup()
			clone := original.Clone()
			tc.validate(t, &original, clone)
		})
	}
}
