// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"fmt"
)

// fabric health-mask bit-field definitions (aligned with the management library semantics).
const (
	// Shift and width mask of each field within healthMask.
	fabricHealthShiftDegradedBw         = 0
	fabricHealthWidthDegradedBw         = 0x3
	fabricHealthShiftRouteRecovery      = 2
	fabricHealthWidthRouteRecovery      = 0x3
	fabricHealthShiftRouteUnhealthy     = 4
	fabricHealthWidthRouteUnhealthy     = 0x3
	fabricHealthShiftAccessTimeoutRecov = 6
	fabricHealthWidthAccessTimeoutRecov = 0x3
	fabricHealthShiftIncorrectConfig    = 8
	fabricHealthWidthIncorrectConfig    = 0xF

	// DegradedBw values.
	fabricDegradedBwNotSupported = 0x0
	fabricDegradedBwTrue         = 0x1
	fabricDegradedBwFalse        = 0x2

	// Boolean field values (shared by RouteRecovery/RouteUnhealthy/AccessTimeoutRecovery).
	fabricBoolTrue  = 0x1
	fabricBoolFalse = 0x2

	// IncorrectConfiguration values.
	fabricIncorrectConfigNotSupported       = 0x0
	fabricIncorrectConfigNone               = 0x1
	fabricIncorrectConfigIncorrectSysGUID   = 0x2
	fabricIncorrectConfigIncorrectChassisSN = 0x3
	fabricIncorrectConfigNoPartition        = 0x4
	fabricIncorrectConfigInsufficientLinks  = 0x5
)

// parseFabricHealthField extracts a field from healthMask using shift and width masks.
func parseFabricHealthField(mask uint32, shift uint32, widthMask uint32) uint32 {
	return (mask >> shift) & widthMask
}

func fabricStateStr(state uint8) string {
	switch state {
	case 0:
		return "NotSupported"
	case 1:
		return "NotStarted"
	case 2:
		return "InProgress"
	case 3:
		return "Completed"
	default:
		return fmt.Sprintf("Unknown(%d)", state)
	}
}

func fabricHealthSummaryStr(summary uint8) string {
	switch summary {
	case 0:
		return "N/A"
	case 1:
		return "Healthy"
	case 2:
		return "Unhealthy"
	case 3:
		return "LimitedCapacity"
	default:
		return fmt.Sprintf("Unknown(%d)", summary)
	}
}

func fabricBandwidthStr(val uint32) string {
	switch val {
	case fabricDegradedBwNotSupported:
		return "N/A"
	case fabricDegradedBwTrue:
		return "Degraded"
	case fabricDegradedBwFalse:
		return "Full"
	default:
		return fmt.Sprintf("Unknown(%d)", val)
	}
}

func fabricBoolFieldStr(val uint32) string {
	switch val {
	case fabricBoolTrue:
		return "True"
	case fabricBoolFalse:
		return "False"
	case 0:
		return "N/A"
	default:
		return fmt.Sprintf("Unknown(%d)", val)
	}
}

func fabricIncorrectConfigStr(val uint32) string {
	switch val {
	case fabricIncorrectConfigNotSupported:
		return "N/A"
	case fabricIncorrectConfigNone:
		return "None"
	case fabricIncorrectConfigIncorrectSysGUID:
		return "IncorrectSysGUID"
	case fabricIncorrectConfigIncorrectChassisSN:
		return "IncorrectChassisSN"
	case fabricIncorrectConfigNoPartition:
		return "NoPartition"
	case fabricIncorrectConfigInsufficientLinks:
		return "InsufficientICNLinks"
	default:
		return fmt.Sprintf("Unknown(%d)", val)
	}
}
