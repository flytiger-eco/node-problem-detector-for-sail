// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import "github.com/flytiger-eco/node-problem-detector-for-sail/specs"

const AlixpuKernelModuleMismatch = "AlixpuKernelModuleMismatch"

var AlixpuKernelModuleMismatchItem = &specs.CheckingItem{
	Name:     AlixpuKernelModuleMismatch,
	Type:     CheckingItemTypeHW,
	Checkers: []specs.CheckerName{"kernel"},
	Introduction: specs.Introduction{
		Zh: []string{
			"The alixpu kernel module (alixpu.ko) exists under an old kernel directory but has no counterpart under the running kernel's directory, meaning the PPU driver is unavailable after the kernel upgrade.",
		},
		En: []string{"alixpu kernel module (alixpu.ko) found in old kernel directory but missing from current running kernel, indicating PPU driver is unavailable after kernel upgrade."},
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
						Reason:  AlixpuKernelModuleMismatch,
						Message: "alixpu kernel module is not available for the current running kernel.",
					},
				},
			},
			Conditions: specs.ConditionNotification{
				Enabled: true,
				Rules: []specs.ConditionRule{
					{
						Type:    AlixpuKernelModuleMismatch,
						Message: "alixpu kernel module is not available for the current running kernel.",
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
