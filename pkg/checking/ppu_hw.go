// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// Package checking defines all checking items.
// This file contains PPU hardware checking items (collected by the hgml checker).

package checking

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

const (
	PpuEccModeNotEnabled         = "PpuEccModeNotEnabled"
	PpuPendingRetiredPages       = "PpuPendingRetiredPages"
	PpuRemappingRowsFailed       = "PpuRemappingRowsFailed"
	PpuRemappingRowsRequireReset = "PpuRemappingRowsRequireReset"
	PpuDeviceLost                = "PpuDeviceLost"
	PpuPowerCableErr             = "PpuPowerCableErr"
	PpuEccUncorrectedErr         = "PpuEccUncorrectedErr"
	PpuIcnLinkTotalErr           = "PpuICN LinkTotalErr"
	PpuIcnLinkStateErr           = "PpuICN LinkStateErr"
	PpuTempIsHigh                = "PpuTemperatureHigh"
	PpuDeviceAccessErr           = "PpuDeviceAccessErr"
	PpuPcieLinkWidthDegraded     = "PpuPcieLinkWidthDegraded"
	PpuFabricUnhealthy           = "PpuFabricUnhealthy"
	PpuHWSlowdown                = "PpuHWSlowdown"
	PpuHWThermalSlowdown         = "PpuHWThermalSlowdown"
	PpuHWPowerBrakeSlowdown      = "PpuHWPowerBrakeSlowdown"
	PpuResetRequired             = "PpuResetRequired"
)

var PpuEccErrorList = []*specs.CheckingItem{
	{
		Name:     PpuEccModeNotEnabled,
		Type:     CheckingItemTypeECC,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			En: []string{"1.Detect ECC Mode is not enabled."},
			// No Chinese description provided in YAML; keep an empty slice
			Zh: []string{},
		},
		Severity: specs.SeverityLow,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: false,
					Rules: []specs.EventRule{
						{
							Type:    "Warning",
							Reason:  PpuEccModeNotEnabled,
							Message: "The ECC mode of the PPU is not enabled.",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: false,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuEccModeNotEnabled,
							Reason:  "EccModeNotEnabled",
							Message: "The ECC mode of the PPU is not enabled.",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames: []specs.RepairActionName{
				specs.EnabledEccMode,
				specs.RebootNode,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuPendingRetiredPages,
		Type:     CheckingItemTypeECC,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			En: []string{"1.Detect PPU Ecc Errors on this node and need to reset PPUs"},
			// No Chinese description provided in YAML; keep an empty slice
			Zh: []string{},
		},
		Severity: specs.SeverityLow,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules: []specs.EventRule{
						{
							Type:    "Warning",
							Reason:  PpuPendingRetiredPages,
							Message: "There are retired pages in a pending state on the PPU.",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuPendingRetiredPages,
							Reason:  "NodeHasPpuPendingRetiredPages",
							Message: "There are retired pages in a pending state on the PPU.",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyList,
			RepairActionNames: []specs.RepairActionName{
				specs.RebootNode,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuRemappingRowsFailed,
		Type:     CheckingItemTypeECC,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"1.PPU Remapping rows error detected on this node",
			},
			En: []string{"1.Detected PPU Remapping rows Error on this node"},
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
							Reason:  PpuRemappingRowsFailed,
							Message: "The PPU has encountered an error with row mapping.",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuRemappingRowsFailed,
							Reason:  "PPUMemoryRemappingRowsFailed",
							Message: "The PPU has encountered an error with row mapping.",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyList,
			RepairActionNames: []specs.RepairActionName{
				specs.RepairDevice,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuRemappingRowsRequireReset,
		Type:     CheckingItemTypeECC,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"The PPU encountered an uncorrectable, uncontained error and must be reset to recover. To restore operation, reset the PPU as soon as possible.",
			},
			En: []string{"PPU Remapping rows requires reseting gpu on this node"},
		},
		Severity: specs.SeverityMedium,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules: []specs.EventRule{
						{
							Type:    "Warning",
							Reason:  PpuRemappingRowsRequireReset,
							Message: "Remapping rows requires PPU reset.",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuRemappingRowsRequireReset,
							Reason:  "UncontainedEccError",
							Message: "Remapping rows requires PPU reset.",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames: []specs.RepairActionName{
				specs.RebootNode,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
}

var PpuFabricErrorList = []*specs.CheckingItem{
	{
		Name:     PpuFabricUnhealthy,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PPU Fabric status abnormal: the PPU failed to join the ICN Link Fabric or the Fabric health is degraded",
			},
			En: []string{"PPU Fabric state is unhealthy, PPU failed to join ICN Link Fabric or Fabric health is degraded"},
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
							Reason:  PpuFabricUnhealthy,
							Message: "PPU Fabric state is unhealthy",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuFabricUnhealthy,
							Reason:  "NodeHasGpuFabricUnhealthy",
							Message: "PPU Fabric state is unhealthy",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames: []specs.RepairActionName{
				specs.RepairDevice,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
}

var PpuPcieErrorList = []*specs.CheckingItem{
	{
		Name:     PpuPcieLinkWidthDegraded,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PCIe Link Width degraded: current width is below the device's maximum supported width",
			},
			En: []string{"PCIe Link Width is degraded, current width is less than max supported width"},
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
							Reason:  PpuPcieLinkWidthDegraded,
							Message: "PCIe link width is degraded",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuPcieLinkWidthDegraded,
							Reason:  "NodeHasPcieLinkWidthDegraded",
							Message: "PCIe link width is degraded",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames: []specs.RepairActionName{
				specs.RepairDevice,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
}

var PpuHWErrorList = []*specs.CheckingItem{
	{
		Name:     PpuDeviceLost,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"The PPU has fallen off the bus or become inaccessible.",
			},
			En: []string{"The PPU has fallen off the bus or has otherwise become inaccessible"},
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
							Reason:  PpuDeviceLost,
							Message: "The PPU has fallen off the bus or has otherwise become inaccessible",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuDeviceLost,
							Reason:  "NodeHasPpuDeviceLost",
							Message: "The PPU has fallen off the bus or has otherwise become inaccessible",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyList,
			RepairActionNames: []specs.RepairActionName{
				specs.RepairDevice,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuPowerCableErr,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"The device's external power cable is not properly connected",
			},
			En: []string{"A device's external power cables are not properly attached"},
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
							Reason:  PpuPowerCableErr,
							Message: "A device's external power cables are not properly attached",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuPowerCableErr,
							Reason:  "NodeHasPowerCableErr",
							Message: "A device's external power cables are not properly attached",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyList,
			RepairActionNames: []specs.RepairActionName{
				specs.RepairDevice,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuIcnLinkStateErr,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"icn link status abnormal",
			},
			En: []string{"ppu icn link state is abnormal"},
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
							Reason:  PpuIcnLinkStateErr,
							Message: "Ppu icn link state is down",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuIcnLinkStateErr,
							Reason:  "NodeHasIcnLinkStateErr",
							Message: "Ppu icn link state is down",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames: []specs.RepairActionName{
				specs.RebootNode,
			},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuTempIsHigh,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PPU temperature abnormal",
			},
			En: []string{"ppu temperature is abnormal"},
		},
		Args: map[string]string{
			"threshold": "100",
		},
		Severity: specs.SeverityLow,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules: []specs.EventRule{
						{
							Type:    "Warning",
							Reason:  PpuTempIsHigh,
							Message: "Ppu gpu temperature exceeds threshold",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuTempIsHigh,
							Reason:  "NodeHas" + PpuTempIsHigh,
							Message: "Ppu gpu temperature exceeds threshold",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuDeviceAccessErr,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"Unable to access the PPU device; the management library returned an unknown error",
			},
			En: []string{"Failed to access PPU device, the management library returned an unknown error"},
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
							Reason:  PpuDeviceAccessErr,
							Message: "Failed to access PPU device due to management library unknown error",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuDeviceAccessErr,
							Reason:  "NodeHasDeviceAccessErr",
							Message: "Failed to access PPU device due to management library unknown error",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuHWSlowdown,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PPU HW Slowdown: the core clock has been reduced by 2x or more",
			},
			En: []string{"PPU hardware slowdown engaged, core clocks reduced by a factor of 2 or more"},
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
							Reason:  PpuHWSlowdown,
							Message: "PPU hardware slowdown is active",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuHWSlowdown,
							Reason:  "NodeHasPpuHWSlowdown",
							Message: "PPU hardware slowdown is active",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuHWThermalSlowdown,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PPU HW Thermal Slowdown: temperature exceeded the hardware threshold, causing the core clock to be reduced",
			},
			En: []string{"PPU hardware thermal slowdown engaged, temperature exceeded hardware threshold"},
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
							Reason:  PpuHWThermalSlowdown,
							Message: "PPU hardware thermal slowdown is active",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuHWThermalSlowdown,
							Reason:  "NodeHasPpuHWThermalSlowdown",
							Message: "PPU hardware thermal slowdown is active",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuHWPowerBrakeSlowdown,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"PPU HW Power Brake Slowdown: an external power brake signal triggered clock reduction",
			},
			En: []string{"PPU hardware power brake slowdown engaged, external power brake assertion triggered"},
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
							Reason:  PpuHWPowerBrakeSlowdown,
							Message: "PPU hardware power brake slowdown is active",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuHWPowerBrakeSlowdown,
							Reason:  "NodeHasPpuHWPowerBrakeSlowdown",
							Message: "PPU hardware power brake slowdown is active",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
	{
		Name:     PpuResetRequired,
		Type:     CheckingItemTypeHW,
		Checkers: []specs.CheckerName{"hgml"},
		Introduction: specs.Introduction{
			Zh: []string{
				"The PPU requires a reset before further use; the device is in an unrecoverable error state",
			},
			En: []string{"PPU requires a reset before it can be used again, device is in an unrecoverable error state"},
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
							Reason:  PpuResetRequired,
							Message: "PPU requires reset, device is in an unrecoverable error state",
						},
					},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules: []specs.ConditionRule{
						{
							Type:    PpuResetRequired,
							Reason:  "PpuResetRequired",
							Message: "PPU requires reset, device is in an unrecoverable error state",
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			RepairActionNames:   []specs.RepairActionName{},
		},
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateUnknown,
		},
	},
}
