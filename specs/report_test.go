// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestNewReport verifies NewReport returns a fully initialized Report
func TestNewReport(t *testing.T) {
	report := NewReport()

	if report == nil {
		t.Fatal("NewReport should not return nil")
	}
	assert.NotNil(t, report.CheckingItems, "CheckingItems should be initialized")
	assert.NotNil(t, report.Data, "Data should be initialized")
	assert.Empty(t, report.CheckingItems, "CheckingItems should initially be an empty map")
	assert.Empty(t, report.Data, "Data should initially be an empty map")
	assert.Equal(t, ReportSummary{}, report.Summary, "Summary should be the zero value")
	assert.Nil(t, report.CheckerResults, "CheckerResults should initially be nil")
	assert.Nil(t, report.Devices, "Devices should initially be nil")
}

// TestNotificationPolicy_Clone verifies NotificationPolicy.Clone performs a deep copy
func TestNotificationPolicy_Clone(t *testing.T) {
	t.Run("empty struct copy", func(t *testing.T) {
		original := NotificationPolicy{}
		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Equal(t, original.Events, cloned.Events)
		assert.Equal(t, original.Conditions, cloned.Conditions)
	})

	t.Run("full deep copy with data", func(t *testing.T) {
		original := NotificationPolicy{
			Enabled: true,
			Events: EventNotification{
				Enabled:   true,
				EmitCount: 5,
				Rules: []EventRule{
					{Type: "Warning", Reason: "GPUError", Message: "GPU error occurred"},
				},
			},
			Conditions: ConditionNotification{
				Enabled: true,
				Rules: []ConditionRule{
					{Type: "PpuXidError", Status: "True", Reason: "NodeHasPpuXidError", Message: "XID error"},
				},
			},
		}

		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Equal(t, original.Events.Enabled, cloned.Events.Enabled)
		assert.Equal(t, original.Events.EmitCount, cloned.Events.EmitCount)
		assert.Equal(t, original.Events.Rules, cloned.Events.Rules)
		assert.Equal(t, original.Conditions.Enabled, cloned.Conditions.Enabled)
		assert.Equal(t, original.Conditions.Rules, cloned.Conditions.Rules)

		// modifying the clone must not affect the original
		cloned.Events.Rules[0].Message = "modified message"
		assert.Equal(t, "GPU error occurred", original.Events.Rules[0].Message,
			"modifying the cloned Events.Rules should not affect the original object")
	})
}

// TestNotificationPolicy_Complete verifies NotificationPolicy.Complete calls Conditions.Complete
func TestNotificationPolicy_Complete(t *testing.T) {
	t.Run("an empty Reason is auto-filled as NodeHas+Type", func(t *testing.T) {
		policy := NotificationPolicy{
			Enabled: true,
			Conditions: ConditionNotification{
				Enabled: true,
				Rules: []ConditionRule{
					{Type: "PpuXidError", Reason: ""},
					{Type: "PpuLinkError", Reason: "ExistingReason"},
				},
			},
		}

		policy.Complete()

		assert.Equal(t, "NodeHasPpuXidError", policy.Conditions.Rules[0].Reason,
			"an empty Reason should be set to NodeHas+Type")
		assert.Equal(t, "ExistingReason", policy.Conditions.Rules[1].Reason,
			"a non-empty Reason should not be modified")
	})

	t.Run("no panic without Conditions Rules", func(t *testing.T) {
		policy := NotificationPolicy{
			Enabled:    true,
			Conditions: ConditionNotification{},
		}
		assert.NotPanics(t, func() { policy.Complete() })
	})
}

// TestEventNotification_Clone verifies EventNotification.Clone performs a deep copy
func TestEventNotification_Clone(t *testing.T) {
	t.Run("empty struct copy", func(t *testing.T) {
		original := EventNotification{}
		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Equal(t, original.EmitCount, cloned.EmitCount)
		assert.Empty(t, cloned.Rules)
	})

	t.Run("deep copy with Rules", func(t *testing.T) {
		original := EventNotification{
			Enabled:   true,
			EmitCount: 3,
			Rules: []EventRule{
				{Type: "Warning", Reason: "HighTemp", Message: "Temperature too high"},
				{Type: "Normal", Reason: "Recovered", Message: "GPU recovered"},
			},
		}

		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Equal(t, original.EmitCount, cloned.EmitCount)
		assert.Equal(t, original.Rules, cloned.Rules)
		assert.Len(t, cloned.Rules, 2)

		// modifying the clone must not affect the original
		cloned.Rules[0].Message = "modified"
		assert.Equal(t, "Temperature too high", original.Rules[0].Message,
			"modifying the cloned Rules should not affect the original object")
	})

	t.Run("nil Rules remain nil after cloning", func(t *testing.T) {
		original := EventNotification{Rules: nil}
		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Nil(t, cloned.Rules)
	})
}

// TestConditionNotification_Clone verifies ConditionNotification.Clone performs a deep copy
func TestConditionNotification_Clone(t *testing.T) {
	t.Run("empty struct copy", func(t *testing.T) {
		original := ConditionNotification{}
		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Empty(t, cloned.Rules)
	})

	t.Run("deep copy with Rules", func(t *testing.T) {
		original := ConditionNotification{
			Enabled: true,
			Rules: []ConditionRule{
				{Type: "PpuXidError", Status: "True", Reason: "NodeHasPpuXidError", Message: "XID error"},
				{Type: "PpuLinkError", Status: "False", Reason: "NodeHasPpuLinkError", Message: "link error"},
			},
		}

		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.Enabled, cloned.Enabled)
		assert.Equal(t, original.Rules, cloned.Rules)
		assert.Len(t, cloned.Rules, 2)

		// modifying the clone must not affect the original
		cloned.Rules[0].Status = "False"
		assert.Equal(t, "True", original.Rules[0].Status,
			"modifying the cloned Rules should not affect the original object")
	})
}

// TestConditionNotification_Complete verifies ConditionNotification.Complete fills all rules
func TestConditionNotification_Complete(t *testing.T) {
	t.Run("empty Reasons of all rules are filled", func(t *testing.T) {
		notification := ConditionNotification{
			Enabled: true,
			Rules: []ConditionRule{
				{Type: "PpuXidError", Reason: ""},
				{Type: "PpuLinkError", Reason: ""},
				{Type: "GPUFault", Reason: "PreExistingReason"},
			},
		}

		notification.Complete()

		assert.Equal(t, "NodeHasPpuXidError", notification.Rules[0].Reason)
		assert.Equal(t, "NodeHasPpuLinkError", notification.Rules[1].Reason)
		assert.Equal(t, "PreExistingReason", notification.Rules[2].Reason,
			"a non-empty Reason should not be overwritten")
	})

	t.Run("no panic when Rules is empty", func(t *testing.T) {
		notification := ConditionNotification{}
		assert.NotPanics(t, func() { notification.Complete() })
	})
}

// TestConditionRule_Complete verifies ConditionRule.Complete fills missing fields correctly
func TestConditionRule_Complete(t *testing.T) {
	t.Run("Reason is set to NodeHas+Type when empty", func(t *testing.T) {
		rule := ConditionRule{
			Type:   "PpuXidError",
			Reason: "",
		}
		rule.Complete()
		assert.Equal(t, "NodeHasPpuXidError", rule.Reason)
	})

	t.Run("a non-empty Reason is not modified", func(t *testing.T) {
		rule := ConditionRule{
			Type:   "PpuXidError",
			Reason: "CustomReason",
		}
		rule.Complete()
		assert.Equal(t, "CustomReason", rule.Reason)
	})

	t.Run("Reason is set to NodeHas when Type is empty", func(t *testing.T) {
		rule := ConditionRule{
			Type:   "",
			Reason: "",
		}
		rule.Complete()
		assert.Equal(t, "NodeHas", rule.Reason)
	})

	t.Run("nothing is modified when all fields are complete", func(t *testing.T) {
		rule := ConditionRule{
			Type:    "GPUError",
			Status:  "True",
			Reason:  "GPUFailure",
			Message: "GPU has failed",
		}
		rule.Complete()
		assert.Equal(t, "GPUError", rule.Type)
		assert.Equal(t, "True", rule.Status)
		assert.Equal(t, "GPUFailure", rule.Reason)
		assert.Equal(t, "GPU has failed", rule.Message)
	})
}

// TestSuggestedActions_Clone verifies SuggestedActions.Clone performs a deep copy
func TestSuggestedActions_Clone(t *testing.T) {
	t.Run("empty struct copy", func(t *testing.T) {
		original := SuggestedActions{}
		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.IsolateDevicePolicy, cloned.IsolateDevicePolicy)
		assert.Equal(t, original.Notification, cloned.Notification)
		assert.Empty(t, cloned.RepairActionNames)
	})

	t.Run("deep copy with complete data", func(t *testing.T) {
		original := SuggestedActions{
			IsolateDevicePolicy: IsolateDevicePolicyAll,
			Notification: NotificationPolicy{
				Enabled: true,
				Events: EventNotification{
					Enabled:   true,
					EmitCount: 2,
					Rules: []EventRule{
						{Type: "Warning", Reason: "GPUError", Message: "error msg"},
					},
				},
				Conditions: ConditionNotification{
					Enabled: true,
					Rules: []ConditionRule{
						{Type: "PpuXidError", Status: "True"},
					},
				},
			},
			RepairActionNames: []RepairActionName{RebootNode, RepairDevice},
		}

		cloned := original.Clone()

		if cloned == nil {
			t.Fatal("Clone must not return nil")
		}
		assert.Equal(t, original.IsolateDevicePolicy, cloned.IsolateDevicePolicy)
		assert.Equal(t, original.Notification, cloned.Notification)
		assert.Equal(t, original.RepairActionNames, cloned.RepairActionNames)
		assert.Len(t, cloned.RepairActionNames, 2)

		// Modifying the cloned RepairActionNames must not affect the original object
		cloned.RepairActionNames[0] = "ModifiedAction"
		assert.Equal(t, RebootNode, original.RepairActionNames[0],
			"modifying the cloned RepairActionNames should not affect the original object")

		// Modifying the cloned Events.Rules must not affect the original object
		cloned.Notification.Events.Rules[0].Message = "modified"
		assert.Equal(t, "error msg", original.Notification.Events.Rules[0].Message,
			"modifying the cloned Notification.Events.Rules should not affect the original object")
	})

	t.Run("all IsolateDevicePolicy enum values are copied correctly", func(t *testing.T) {
		for _, isolationPolicy := range []IsolateDevicePolicy{
			IsolateDevicePolicyList,
			IsolateDevicePolicyAll,
			IsolateDevicePolicyNone,
		} {
			original := SuggestedActions{IsolateDevicePolicy: isolationPolicy}
			cloned := original.Clone()
			assert.Equal(t, isolationPolicy, cloned.IsolateDevicePolicy)
		}
	})
}

// TestCheckingItemStatus_UnmarshalData verifies CheckingItemStatus.UnmarshalData deserializes data correctly
func TestCheckingItemStatus_UnmarshalData(t *testing.T) {
	type gpuInfo struct {
		DriverVersion string `json:"driverVersion"`
		GpuModel      string `json:"gpuModel"`
		ErrorCount    int    `json:"errorCount"`
	}

	t.Run("successfully parses valid data into the struct", func(t *testing.T) {
		status := CheckingItemStatus{
			Data: map[string]any{
				"driverVersion": "1.2.3",
				"gpuModel":      "PPU Accelerator B",
				"errorCount":    float64(3), // JSON numbers deserialize to float64 by default
			},
		}

		var info gpuInfo
		err := status.UnmarshalData(&info)

		if err != nil {
			t.Fatalf("UnmarshalData should not return an error, got: %v", err)
		}
		assert.Equal(t, "1.2.3", info.DriverVersion)
		assert.Equal(t, "PPU Accelerator B", info.GpuModel)
		assert.Equal(t, 3, info.ErrorCount)
	})

	t.Run("nil Data does not error and does not modify the target", func(t *testing.T) {
		status := CheckingItemStatus{Data: nil}

		var info gpuInfo
		info.DriverVersion = "original"
		err := status.UnmarshalData(&info)

		if err != nil {
			t.Fatalf("nil Data should not return an error, got: %v", err)
		}
		assert.Equal(t, "original", info.DriverVersion,
			"the target value should not be modified when Data is nil")
	})

	t.Run("an empty Data map parses to the zero-value struct", func(t *testing.T) {
		status := CheckingItemStatus{Data: map[string]any{}}

		var info gpuInfo
		err := status.UnmarshalData(&info)

		if err != nil {
			t.Fatalf("parsing an empty Data map should not return an error, got: %v", err)
		}
		assert.Equal(t, gpuInfo{}, info, "an empty Data map should parse to the zero-value struct")
	})

	t.Run("successfully parses to a map type", func(t *testing.T) {
		status := CheckingItemStatus{
			Data: map[string]any{
				"key1": "value1",
				"key2": "value2",
			},
		}

		var result map[string]any
		err := status.UnmarshalData(&result)

		if err != nil {
			t.Fatalf("UnmarshalData should not return an error, got: %v", err)
		}
		assert.Equal(t, "value1", result["key1"])
		assert.Equal(t, "value2", result["key2"])
	})

	t.Run("incompatible target types return an error", func(t *testing.T) {
		status := CheckingItemStatus{
			Data: map[string]any{
				"nested": map[string]any{"a": "b"},
			},
		}

		// Attempt to deserialize an object type into int; expected to fail
		var intResult int
		err := status.UnmarshalData(&intResult)

		assert.Error(t, err, "a type mismatch should return an error")
	})
}
