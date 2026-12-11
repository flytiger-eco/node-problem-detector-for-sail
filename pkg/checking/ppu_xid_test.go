// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// TestPpuXidName covers boundary conditions of PpuXidName.
func TestPpuXidName(t *testing.T) {
	testCases := []struct {
		name     string
		xid      string
		expected string
	}{
		{name: "plain number", xid: "2703", expected: "PPUXid2703Error"},
		{name: "leading zeros should be normalized", xid: "0011", expected: "PPUXid11Error"},
		{name: "a single zero", xid: "0", expected: "PPUXid0Error"},
		{name: "non-numeric falls back as-is", xid: "abc", expected: "PPUXidabcError"},
		{name: "empty string falls back as-is", xid: "", expected: "PPUXidError"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := PpuXidName(tc.xid)
			if got != tc.expected {
				t.Errorf("PPUXidName(%q)=%q, expected %q", tc.xid, got, tc.expected)
			}
		})
	}
}

// TestParsePpuXidFromName covers boundary conditions of ParsePpuXidFromName.
func TestParsePpuXidFromName(t *testing.T) {
	testCases := []struct {
		name     string
		itemName string
		expected string
	}{
		{name: "valid name", itemName: "PPUXid2703Error", expected: "2703"},
		{name: "single digit", itemName: "PPUXid0Error", expected: "0"},
		{name: "illegal prefix", itemName: "GpuXID13Error", expected: ""},
		{name: "missing suffix", itemName: "PPUXid2703", expected: ""},
		{name: "non-numeric part", itemName: "PPUXidabcError", expected: ""},
		{name: "empty string", itemName: "", expected: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParsePpuXidFromName(tc.itemName)
			if got != tc.expected {
				t.Errorf("ParsePpuXidFromName(%q)=%q, expected %q", tc.itemName, got, tc.expected)
			}
		})
	}
}

// TestPpuXidNameRoundTrip verifies PpuXidName and ParsePpuXidFromName are mutual inverses.
func TestPpuXidNameRoundTrip(t *testing.T) {
	for _, xid := range []string{"2703", "1", "100"} {
		name := PpuXidName(xid)
		got := ParsePpuXidFromName(name)
		if got != xid {
			t.Errorf("round-trip conversion failed: xid=%s -> name=%s -> %s", xid, name, got)
		}
	}
}

// TestNewPpuXIDError verifies the dynamically generated PPU XID checking item fields.
func TestNewPpuXIDError(t *testing.T) {
	item := NewPpuXIDError("2703")

	if item.Name != "PPUXid2703Error" {
		t.Errorf("Name should be PpuXid2703Error, got: %s", item.Name)
	}
	if item.Type != CheckingItemTypePpuXID {
		t.Errorf("Type should be %s, got: %s", CheckingItemTypePpuXID, item.Type)
	}
	if len(item.Checkers) != 1 || item.Checkers[0] != specs.CheckerName("dmesg") {
		t.Errorf("Checkers should be [dmesg], got: %+v", item.Checkers)
	}
	if item.Severity != specs.SeverityNone {
		t.Errorf("Severity should be None, got: %v", item.Severity)
	}
	if item.SuggestedActions.IsolateDevicePolicy != specs.IsolateDevicePolicyNone {
		t.Errorf("IsolateDevicePolicy should be None, got: %v", item.SuggestedActions.IsolateDevicePolicy)
	}

	notification := item.SuggestedActions.Notification
	if !notification.Enabled {
		t.Error("Notification should be enabled")
	}
	if !notification.Events.Enabled {
		t.Error("the Event notification should be enabled")
	}
	if len(notification.Events.Rules) != 1 || notification.Events.Rules[0].Reason != "PPUXid2703Error" {
		t.Errorf("the Event rule Reason should be the item name, got: %+v", notification.Events.Rules)
	}
	// PPU XIDs uniformly do not set a Condition for now (Enabled=false), but the condition definition is kept
	if notification.Conditions.Enabled {
		t.Error("the Condition notification should be off")
	}
	if len(notification.Conditions.Rules) != 1 {
		t.Fatalf("Condition should have 1 rule defined, got: %+v", notification.Conditions.Rules)
	}
	rule := notification.Conditions.Rules[0]
	if rule.Type != "PPUXid2703Error" {
		t.Errorf("Condition Type should be the item name, got: %s", rule.Type)
	}
	if rule.Reason != "NodeHasPPUXid2703Error" {
		t.Errorf("Condition Reason should be NodeHas+item name, got: %s", rule.Reason)
	}
	if rule.Message == "" {
		t.Error("the Condition Message should not be empty")
	}
	if !item.Status.IncludeTimestampInID {
		t.Error("IncludeTimestampInID should be true")
	}
	if item.Status.State != specs.CheckingItemStateUnknown {
		t.Errorf("initial state should be Unknown, got: %v", item.Status.State)
	}
}

// TestPpuXIDErrorList verifies the count, format, and dedup of the table-driven predefined list.
func TestPpuXIDErrorList(t *testing.T) {
	if len(PpuXIDErrorList) == 0 {
		t.Fatal("PpuXIDErrorList should not be empty")
	}
	if len(PpuXIDErrorList) != len(ppuXidMetaTable) {
		t.Errorf("the predefined list size should equal the meta table length %d, got: %d", len(ppuXidMetaTable), len(PpuXIDErrorList))
	}

	seen := map[string]bool{}
	for _, item := range PpuXIDErrorList {
		if item.Type != CheckingItemTypePpuXID {
			t.Errorf("checking item %s type should be %s, got: %s", item.Name, CheckingItemTypePpuXID, item.Type)
		}
		if ParsePpuXidFromName(item.Name) == "" {
			t.Errorf("checking item name %s does not match the PpuXid<code>Error format", item.Name)
		}
		if seen[item.Name] {
			t.Errorf("duplicate checking item in the predefined list: %s", item.Name)
		}
		seen[item.Name] = true
	}
	if !seen["PPUXid384Error"] {
		t.Error("the predefined list should contain PpuXid384Error")
	}
}

// findPpuItem looks up a checking item by name from the predefined list.
func findPpuItem(name string) *specs.CheckingItem {
	for _, item := range PpuXIDErrorList {
		if item.Name == name {
			return item
		}
	}
	return nil
}

// TestPpuXIDErrorList_Grading verifies the grading mapping of each repair strategy is correct.
func TestPpuXIDErrorList_Grading(t *testing.T) {
	testCases := []struct {
		name     string
		itemName string
		severity specs.Severity
		isolate  specs.IsolateDevicePolicy
		repair   specs.RepairActionName // empty means no repair action
	}{
		{"device-reset-384", "PPUXid384Error", specs.SeverityHigh, specs.IsolateDevicePolicyList, specs.RepairDevice},
		{"device-reset-16256", "PPUXid16256Error", specs.SeverityHigh, specs.IsolateDevicePolicyList, specs.RepairDevice},
		{"warm-reboot-4480", "PPUXid4480Error", specs.SeverityHigh, specs.IsolateDevicePolicyNone, specs.RebootNode},
		{"ECC-642", "PPUXid642Error", specs.SeverityHigh, specs.IsolateDevicePolicyList, specs.RepairDevice},
		{"card-lost-16257", "PPUXid16257Error", specs.SeverityCritical, specs.IsolateDevicePolicyAll, specs.RebootNode},
		{"other-385", "PPUXid385Error", specs.SeverityNone, specs.IsolateDevicePolicyNone, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			item := findPpuItem(tc.itemName)
			if item == nil {
				t.Fatalf("checking item %s not found", tc.itemName)
			}
			if item.Severity != tc.severity {
				t.Errorf("Severity should be %v, got: %v", tc.severity, item.Severity)
			}
			if item.SuggestedActions.IsolateDevicePolicy != tc.isolate {
				t.Errorf("IsolateDevicePolicy should be %v, got: %v", tc.isolate, item.SuggestedActions.IsolateDevicePolicy)
			}
			repairs := item.SuggestedActions.RepairActionNames
			if tc.repair == "" {
				if len(repairs) != 0 {
					t.Errorf("should have no repair actions, got: %+v", repairs)
				}
			} else {
				if len(repairs) != 1 || repairs[0] != tc.repair {
					t.Errorf("repair actions should be [%v], got: %+v", tc.repair, repairs)
				}
			}
			// PPU XIDs uniformly do not set a Condition for now (Enabled=false), but the condition definition is kept
			conds := item.SuggestedActions.Notification.Conditions
			if conds.Enabled {
				t.Error("the Condition notification should be off")
			}
			if len(conds.Rules) != 1 {
				t.Fatalf("Condition should have 1 rule defined, got: %+v", conds.Rules)
			}
			if conds.Rules[0].Type != item.Name {
				t.Errorf("Condition Type should be the item name %s, got: %s", item.Name, conds.Rules[0].Type)
			}
			if conds.Rules[0].Reason != "NodeHas"+item.Name {
				t.Errorf("Condition Reason should be NodeHas%s, got: %s", item.Name, conds.Rules[0].Reason)
			}
			if conds.Rules[0].Message == "" {
				t.Error("the Condition Message should not be empty")
			}
			// Event notifications should be enabled for all items
			if !item.SuggestedActions.Notification.Events.Enabled {
				t.Error("the Event notification should always be enabled")
			}
		})
	}
}

// TestGetAllCheckingItems_IncludesPpuXid verifies the PPU XID checking items are registered in the global list.
func TestGetAllCheckingItems_IncludesPpuXid(t *testing.T) {
	items := GetAllCheckingItems()
	for _, item := range items {
		if item.Name == "PPUXid384Error" {
			return
		}
	}
	t.Error("GetAllCheckingItems should contain PpuXid384Error")
}
