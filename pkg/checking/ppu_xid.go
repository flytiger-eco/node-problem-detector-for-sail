// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

const (
	PpuXidFormat = "PPUXid%dError"
)

// ppuXidMeta describes the metadata of one PPU XID, used for table-driven checking item generation.
type ppuXidMeta struct {
	xid       int                       // XID code, XID = CLIENT_ID*256 + EVENT_ID
	severity  specs.Severity            // severity level
	isolate   specs.IsolateDevicePolicy // device isolation policy
	repair    []specs.RepairActionName  // suggested repair actions
	condition bool                      // whether to set a NodeCondition
}

var (
	repairReset  = []specs.RepairActionName{specs.RepairDevice} // device reset via ppu-smi -r
	repairReboot = []specs.RepairActionName{specs.RebootNode}   // warm reboot via os reboot / cold reboot via BMC
)

// ppuXidMetaTable holds the known PPU XIDs and their grading mappings.
// Grading rules:
//   - Device reset (RepairDevice, high, list): 384,386,3467,8576,16256
//   - Warm reboot (RebootNode, high, none): 1157,4480,4481,4224-4227,3479,3470,3471,3718,3719,3971,3972
//   - ECC(RepairDevice, high, list)：642,1154,1665,1922,3713,3717,3468,3464,4997,5005
//   - Card lost (RebootNode, critical, all): 16257
//   - Others (none, none, no repair, no Condition): everything else
var ppuXidMetaTable = []ppuXidMeta{
	// ===== Device-reset category (ppu-smi -r) =====
	{384, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{386, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{3467, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{8576, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{16256, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},

	// ===== Warm-reboot category (os reboot / ICN Link errors) =====
	{1157, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3470, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3471, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3479, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3718, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3719, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3971, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{3972, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4224, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4225, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4226, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4227, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4480, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},
	{4481, specs.SeverityHigh, specs.IsolateDevicePolicyNone, repairReboot, true},

	// ===== ECC category =====
	{642, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{1154, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{1665, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{1922, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{3464, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{3468, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{3713, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{3717, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{4997, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},
	{5005, specs.SeverityHigh, specs.IsolateDevicePolicyList, repairReset, true},

	// ===== Card-lost category (cold reboot via BMC) =====
	{16257, specs.SeverityCritical, specs.IsolateDevicePolicyAll, repairReboot, true},

	// ===== Other category (current business interrupted; just restart the business, no repair needed) =====
	{385, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{641, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{643, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{644, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{896, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1153, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1155, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1156, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1664, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1666, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1667, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1669, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1920, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1921, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{1923, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{2944, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{2945, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{2947, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{2948, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3456, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3457, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3458, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3459, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3460, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3461, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3462, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3463, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3465, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3466, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3469, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3472, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3473, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3477, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3478, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3480, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3481, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3482, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3483, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3712, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3714, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3715, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3716, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3720, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3968, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3969, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{3970, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{4228, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{4482, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{4996, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{5004, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{5008, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{8833, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{8834, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{8835, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{9088, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{16258, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
	{16259, specs.SeverityNone, specs.IsolateDevicePolicyNone, nil, false},
}

// PpuXIDErrorList is the predefined PPU XID checking item list, generated table-driven from ppuXidMetaTable.
var PpuXIDErrorList = buildPpuXIDErrorList()

func buildPpuXIDErrorList() []*specs.CheckingItem {
	items := make([]*specs.CheckingItem, 0, len(ppuXidMetaTable))
	for i := range ppuXidMetaTable {
		items = append(items, newPpuXIDErrorFromMeta(ppuXidMetaTable[i]))
	}
	return items
}

// PpuXidName builds a checking item name from an XID code, like PpuXid2703Error
func PpuXidName(xid string) string {
	if n, err := strconv.Atoi(xid); err == nil {
		return fmt.Sprintf(PpuXidFormat, n)
	}
	return fmt.Sprintf("PPUXid%sError", xid)
}

// newPpuXIDErrorFromMeta generates a PPU XID checking item with grading/repair strategy from the metadata.
func newPpuXIDErrorFromMeta(m ppuXidMeta) *specs.CheckingItem {
	name := fmt.Sprintf(PpuXidFormat, m.xid)
	desc := fmt.Sprintf("A ppu xid %d error has occurred.", m.xid)
	zh := desc
	en := desc
	msg := desc

	item := &specs.CheckingItem{
		Name:     name,
		Type:     CheckingItemTypePpuXID,
		Checkers: []specs.CheckerName{"dmesg"},
		Introduction: specs.Introduction{
			Zh: []string{zh},
			En: []string{en},
		},
		Severity: m.severity,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules: []specs.EventRule{
						{Type: "Warning", Reason: name, Message: msg},
					},
				},
				// PPU XIDs uniformly do not set a NodeCondition for now, only emit Events (Enabled=false),
				// But the condition definition (Rules) is kept, so consumers can display it and enable it on demand later;
				// The m.condition field is kept to record the design intent, to be restored when enabled later.
				Conditions: specs.ConditionNotification{
					Enabled: false,
					Rules: []specs.ConditionRule{
						{
							Type:    name,
							Reason:  "NodeHas" + name,
							Message: msg,
						},
					},
				},
			},
			IsolateDevicePolicy: m.isolate,
			RepairActionNames:   m.repair,
		},
		Status: specs.CheckingItemStatus{
			State:                specs.CheckingItemStateUnknown,
			IncludeTimestampInID: true,
		},
	}
	return item
}

// NewPpuXIDError dynamically generates a PPU XID checking item from an XID code (a fallback for XIDs not predefined in the doc).
func NewPpuXIDError(xid string) *specs.CheckingItem {
	name := PpuXidName(xid)
	item := &specs.CheckingItem{
		Name:     name,
		Type:     CheckingItemTypePpuXID,
		Checkers: []specs.CheckerName{"dmesg"},
		Introduction: specs.Introduction{
			Zh: []string{
				fmt.Sprintf("A PPU XID %v error was detected on the node.", xid),
			},
			En: []string{fmt.Sprintf("detected ppu xid %v error on this node.", xid)},
		},
		Severity: specs.SeverityNone,
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules: []specs.EventRule{
						{
							Type:    "Warning",
							Reason:  name,
							Message: fmt.Sprintf("A ppu xid %v error has occurred.", xid),
						},
					},
				},
				// PPU XIDs uniformly do not set a NodeCondition for now, only emit Events (Enabled=false),
				// But the condition definition (Rules) is kept, so consumers can display it and enable it on demand later.
				Conditions: specs.ConditionNotification{
					Enabled: false,
					Rules: []specs.ConditionRule{
						{
							Type:    name,
							Reason:  "NodeHas" + name,
							Message: fmt.Sprintf("A ppu xid %v error has occurred.", xid),
						},
					},
				},
			},
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
		},
		Status: specs.CheckingItemStatus{
			State:                specs.CheckingItemStateUnknown,
			IncludeTimestampInID: true,
		},
	}
	return item
}

// ParsePpuXidFromName extracts the XID code back from a checking item name
func ParsePpuXidFromName(name string) string {
	re := regexp.MustCompile(`^PPUXid(\d+)Error$`)
	matches := re.FindStringSubmatch(name)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}
