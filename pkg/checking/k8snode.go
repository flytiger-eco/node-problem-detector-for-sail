// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import "github.com/flytiger-eco/node-problem-detector-for-sail/specs"

const PpuResourceMismatch = "PpuResourceMismatch"

var PpuResourceMismatchItem = &specs.CheckingItem{
	Name:     PpuResourceMismatch,
	Type:     CheckingItemTypeHW,
	Checkers: []specs.CheckerName{"k8snode"},
	Introduction: specs.Introduction{
		Zh: []string{
			"Abnormal PPU extended resource on the node (name configured by the deployer): capacity is less than the actual PPU count, or allocatable is less than capacity.",
		},
		En: []string{"Node PPU extended resource anomaly detected: capacity less than actual PPU device count, or allocatable less than capacity."},
	},
	Severity: specs.SeverityHigh,
	SuggestedActions: specs.SuggestedActions{
		Notification: specs.NotificationPolicy{
			Enabled: true,
			Events: specs.EventNotification{
				Enabled: true,
				Rules: []specs.EventRule{
					{
						Type:    "Warning",
						Reason:  PpuResourceMismatch,
						Message: "ppu resource mismatch detected.",
					},
				},
			},
			Conditions: specs.ConditionNotification{
				Enabled: true,
				Rules: []specs.ConditionRule{
					{
						Type:    PpuResourceMismatch,
						Message: "ppu resource mismatch detected.",
					},
				},
			},
		},
		IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
	},
	Status: specs.CheckingItemStatus{
		State: specs.CheckingItemStateUnknown,
	},
}
