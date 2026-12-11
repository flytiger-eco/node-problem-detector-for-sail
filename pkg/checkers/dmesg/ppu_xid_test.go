// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	kmsgwatcher "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/kmsgwatcher"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// newNormalizeTestChecker builds a checker for buildCheckingItem/NormalizeCheckingItem tests.
func newNormalizeTestChecker() *DmesgChecker {
	c := NewDmesgChecker()
	c.logger = logr.Discard()
	return c
}

// TestPpuXidRecord_Parse covers various boundary conditions of ppuXidRecord.Parse.
func TestPpuXidRecord_Parse(t *testing.T) {
	testCases := []struct {
		name        string
		logMessage  string
		expectedRow *dbpkg.DmesgTableRow
	}{
		{
			name:       "full format with a complete message",
			logMessage: "[alixpu] PPU0011_default_gi Xid (0001:0b:00.0): 2703, pid=-1, engine fault",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("11"),
				DevPciId:  "0001:0b:00.0",
				ErrorCode: "2703",
				Message:   "pid=-1, engine fault",
			},
		},
		{
			name:       "new format: PPU number and defgi separated by a space",
			logMessage: "[alixpu] PPU0007 defgi Xid (0000:d7:00.0): 896, pid=2581144, Shader: vmid:1, ceid0-cuid0-puid3-warpid0, exception error, payload: 0xe3-hbm ecc error on data",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("7"),
				DevPciId:  "0000:d7:00.0",
				ErrorCode: "896",
				Message:   "pid=2581144, Shader: vmid:1, ceid0-cuid0-puid3-warpid0, exception error, payload: 0xe3-hbm ecc error on data",
			},
		},
		{
			name:       "multiple spaces between Xid and the parenthesis, with spaces around the colon",
			logMessage: "[alixpu] PPU0007 defgi Xid   (0000:d7:00.0)  : 896, pid=2581144, exception error",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("7"),
				DevPciId:  "0000:d7:00.0",
				ErrorCode: "896",
				Message:   "pid=2581144, exception error",
			},
		},
		{
			name:       "no space after the colon",
			logMessage: "[alixpu] PPU0007 defgi Xid (0000:d7:00.0):896, hbm ecc error",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("7"),
				DevPciId:  "0000:d7:00.0",
				ErrorCode: "896",
				Message:   "hbm ecc error",
			},
		},
		{
			name:       "no middle token",
			logMessage: "[alixpu] PPU0005 Xid (0001:0c:00.0): 642, hbm ecc",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("5"),
				DevPciId:  "0001:0c:00.0",
				ErrorCode: "642",
				Message:   "hbm ecc",
			},
		},
		{
			name:       "DevId left empty when there is no PPU number",
			logMessage: "[alixpu] defgi Xid (0000:d7:00.0): 896, hbm ecc error on data",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId(""),
				DevPciId:  "0000:d7:00.0",
				ErrorCode: "896",
				Message:   "hbm ecc error on data",
			},
		},
		{
			name:       "a GD IH companion line without the Xid keyword does not match",
			logMessage: "[alixpu] PPU0007 GD IH, dieid:0, vmid:1, pid:2581144, process:python3, event id:128, data0: 0xe3850",
		},
		{
			name:       "a PPU number with leading zeros should have them stripped",
			logMessage: "[alixpu] PPU0002_default_gi Xid (0001:80:00.0): 2703, some message",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("2"),
				DevPciId:  "0001:80:00.0",
				ErrorCode: "2703",
				Message:   "some message",
			},
		},
		{
			name:       "an all-zero PPU number should fall back to 0",
			logMessage: "[alixpu] PPU0000_default_gi Xid (0001:0a:00.0): 100, msg",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("0"),
				DevPciId:  "0001:0a:00.0",
				ErrorCode: "100",
				Message:   "msg",
			},
		},
		{
			name:       "falls back to Unknown error when there is no message",
			logMessage: "[alixpu] PPU0011_default_gi Xid (0001:0b:00.0): 2703",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("11"),
				DevPciId:  "0001:0b:00.0",
				ErrorCode: "2703",
				Message:   "Unknown error",
			},
		},
		{
			name:       "message containing multiple commas",
			logMessage: "[alixpu] PPU0003_default_gi Xid (0001:81:00.0): 2703, a, b, c",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("3"),
				DevPciId:  "0001:81:00.0",
				ErrorCode: "2703",
				Message:   "a, b, c",
			},
		},
		{
			name:       "leading and trailing spaces",
			logMessage: "   [alixpu] PPU0010_default_gi Xid (0001:0a:00.0): 55, spaced message   ",
			expectedRow: &dbpkg.DmesgTableRow{
				Type:      dbpkg.DmesgTableRowTypePpuXid,
				Status:    dbpkg.TableRowStatusUnfixed,
				DevType:   specs.DeviceTypePPU,
				DevId:     specs.DeviceId("10"),
				DevPciId:  "0001:0a:00.0",
				ErrorCode: "55",
				Message:   "spaced message",
			},
		},
		{
			name:       "no alixpu keyword",
			logMessage: "PPU0011_default_gi Xid (0001:0b:00.0): 2703, msg",
		},
		{
			name:       "contains alixpu but no Xid",
			logMessage: "[alixpu] PPU0011_default_gi something (0001:0b:00.0): 2703",
		},
		{
			name:       "empty message",
			logMessage: "",
		},
		{
			name:       "missing the PCI part",
			logMessage: "[alixpu] PPU0011_default_gi Xid (): 2703, msg",
		},
		{
			name:       "non-numeric XID",
			logMessage: "[alixpu] PPU0011_default_gi Xid (0001:0b:00.0): abc, msg",
		},
		{
			name:       "illegal PCI domain",
			logMessage: "[alixpu] PPU0011_default_gi Xid (ZZZZ:0b:00.0): 2703, msg",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := logr.Discard()
			logEntry := &kmsgwatcher.Log{
				Timestamp: time.Now(),
				Message:   tc.logMessage,
			}

			record := NewPpuXidRecord().(*ppuXidRecord)
			row, err := record.Parse(logger, logEntry)
			if err != nil {
				t.Fatalf("Parse should not return an error: %v", err)
			}

			if tc.expectedRow == nil {
				if row != nil {
					t.Fatalf("expected nil row, got: %+v", row)
				}
				return
			}

			if row == nil {
				t.Fatal("expected a non-nil row, got nil")
			}
			if row.Type != tc.expectedRow.Type {
				t.Errorf("Type mismatch: expected %v, got %v", tc.expectedRow.Type, row.Type)
			}
			if row.Status != tc.expectedRow.Status {
				t.Errorf("Status mismatch: expected %v, got %v", tc.expectedRow.Status, row.Status)
			}
			if row.DevType != tc.expectedRow.DevType {
				t.Errorf("DevType mismatch: expected %v, got %v", tc.expectedRow.DevType, row.DevType)
			}
			if row.DevId != tc.expectedRow.DevId {
				t.Errorf("DevId mismatch: expected %v, got %v", tc.expectedRow.DevId, row.DevId)
			}
			if row.DevPciId != tc.expectedRow.DevPciId {
				t.Errorf("DevPciId mismatch: expected %v, got %v", tc.expectedRow.DevPciId, row.DevPciId)
			}
			if row.ErrorCode != tc.expectedRow.ErrorCode {
				t.Errorf("ErrorCode mismatch: expected %v, got %v", tc.expectedRow.ErrorCode, row.ErrorCode)
			}
			if row.Message != tc.expectedRow.Message {
				t.Errorf("Message mismatch:\nexpected: %q\ngot: %q", tc.expectedRow.Message, row.Message)
			}
		})
	}
}

// TestDmesgBuildCheckingItem_PpuXid covers the PPU XID branch of buildCheckingItem.
func TestDmesgBuildCheckingItem_PpuXid(t *testing.T) {
	baseRow := func() *dbpkg.DmesgTableRow {
		return &dbpkg.DmesgTableRow{
			Type:      dbpkg.DmesgTableRowTypePpuXid,
			Status:    dbpkg.TableRowStatusUnfixed,
			DevType:   specs.DeviceTypePPU,
			DevId:     specs.DeviceId("11"),
			DevPciId:  "0001:0b:00.0",
			ErrorCode: "2703",
			Message:   "engine fault",
			Timestamp: 1700000000,
		}
	}

	t.Run("dynamically generated checking item falls back to ppuid", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		item := checker.buildCheckingItem(baseRow(), nil, nil, nil)
		if item == nil {
			t.Fatal("expected a non-nil checking item")
		}
		if item.Name != "PPUXid2703Error" {
			t.Errorf("checking item name should be PpuXid2703Error, got: %s", item.Name)
		}
		if item.Status.State != specs.CheckingItemStateFailed {
			t.Errorf("state should be Failed, got: %v", item.Status.State)
		}
		if len(item.Status.AffectedDevices) != 1 || item.Status.AffectedDevices[0].ID != specs.DeviceId("11") {
			t.Errorf("with no device match it should fall back to ppuid=11, got: %+v", item.Status.AffectedDevices)
		}
		if item.Status.AffectedDevices[0].Type != specs.DeviceTypePPU {
			t.Errorf("device type should be ppu, got: %v", item.Status.AffectedDevices[0].Type)
		}
		info, ok := item.Status.Data["info"].(PpuXidData)
		if !ok {
			t.Fatalf("Data[info] should be PpuXidData, got: %T", item.Status.Data["info"])
		}
		if info.XID != "2703" || info.PCI != "0001:0b:00.0" || info.PpuId != "11" {
			t.Errorf("PpuXidData fields mismatch, got: %+v", info)
		}
		if item.Status.DetectedAt != 1700000000 {
			t.Errorf("DetectedAt mismatch, got: %d", item.Status.DetectedAt)
		}
	})

	t.Run("clone when a predefined checking item is hit", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		predefined := checking.NewPpuXIDError("2703")
		predefined.Introduction.Zh = []string{"predefined-marker"}
		item := checker.buildCheckingItem(baseRow(), []*specs.CheckingItem{predefined}, nil, nil)
		if item == nil {
			t.Fatal("expected a non-nil checking item")
		}
		if len(item.Introduction.Zh) == 0 || item.Introduction.Zh[0] != "predefined-marker" {
			t.Errorf("should be cloned from the predefined checking item, got Introduction: %+v", item.Introduction.Zh)
		}
	})

	t.Run("uses the device index when device matching succeeds", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		deviceList := map[specs.DeviceType]*specs.DeviceList{
			specs.DeviceTypePPU: {
				Type: specs.DeviceTypePPU,
				Devices: []specs.Device{
					{
						Id:   specs.DeviceId("5"),
						Type: specs.DeviceTypePPU,
						PCI:  *specs.NewPCI("0001:0b:00.0"),
					},
				},
			},
		}
		item := checker.buildCheckingItem(baseRow(), nil, nil, deviceList)
		if item == nil {
			t.Fatal("expected a non-nil checking item")
		}
		if len(item.Status.AffectedDevices) != 1 || item.Status.AffectedDevices[0].ID != specs.DeviceId("5") {
			t.Errorf("after device matching it should use device index=5, got: %+v", item.Status.AffectedDevices)
		}
		info := item.Status.Data["info"].(PpuXidData)
		if info.Index != "5" {
			t.Errorf("PpuXidData.Index should be 5, got: %s", info.Index)
		}
	})

	t.Run("returns nil when skipped", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		item := checker.buildCheckingItem(baseRow(), nil, []string{"PPUXid2703Error"}, nil)
		if item != nil {
			t.Errorf("a skipped checking item should return nil, got: %+v", item)
		}
	})

	t.Run("non-Unfixed status returns nil", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		row := baseRow()
		row.Status = dbpkg.TableRowStatusFixed
		item := checker.buildCheckingItem(row, nil, nil, nil)
		if item != nil {
			t.Errorf("a fixed row should return nil, got: %+v", item)
		}
	})

	t.Run("falls back to PCI when no ppuid and no match", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		row := baseRow()
		row.DevId = ""
		item := checker.buildCheckingItem(row, nil, nil, nil)
		if item == nil {
			t.Fatal("expected a non-nil checking item")
		}
		if item.Status.AffectedDevices[0].ID != specs.DeviceId("0001:0b:00.0") {
			t.Errorf("without ppuid it should fall back to PCI, got: %+v", item.Status.AffectedDevices)
		}
	})
}

// TestDmesgNormalize_PpuXid covers the PPU XID branch of NormalizeCheckingItem.
func TestDmesgNormalize_PpuXid(t *testing.T) {
	makePpuItem := func(detectedAt uint64, ppuIds []string, data *PpuXidData) *specs.CheckingItem {
		affected := []specs.AffectedDevice{}
		for _, id := range ppuIds {
			affected = append(affected, specs.AffectedDevice{ID: specs.DeviceId(id), Type: specs.DeviceTypePPU})
		}
		statusData := map[string]any(nil)
		if data != nil {
			statusData = map[string]any{"info": *data}
		}
		return &specs.CheckingItem{
			Name: "PPUXid2703Error",
			Type: checking.CheckingItemTypePpuXID,
			Status: specs.CheckingItemStatus{
				State:           specs.CheckingItemStateFailed,
				DetectedAt:      detectedAt,
				AffectedDevices: affected,
				Data:            statusData,
			},
			SuggestedActions: specs.SuggestedActions{
				Notification: specs.NotificationPolicy{
					Events: specs.EventNotification{
						Rules: []specs.EventRule{{Reason: "PPUXid2703Error", Message: "ppu event"}},
					},
					Conditions: specs.ConditionNotification{
						Rules: []specs.ConditionRule{{Type: "PPUXid2703Error", Message: "ppu condition"}},
					},
				},
			},
		}
	}

	t.Run("outputs PPUIds/TS/Xid when PpuXidData is present", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		detectedAt := uint64(1700009000)
		item := makePpuItem(detectedAt, []string{"11"}, &PpuXidData{XID: "2703", PCI: "0001:0b:00.0", PpuId: "11"})
		out := checker.NormalizeCheckingItem([]*specs.CheckingItem{item})
		if len(out) != 1 {
			t.Fatalf("expected 1 result, got %d", len(out))
		}
		msg := out[0].SuggestedActions.Notification.Events.Rules[0].Message
		expected := fmt.Sprintf("PPUIds=11;TS=%d;Xid=2703;MSG=ppu event", detectedAt)
		if msg != expected {
			t.Errorf("event message mismatch\nexpected: %s\ngot: %s", expected, msg)
		}
		condMsg := out[0].SuggestedActions.Notification.Conditions.Rules[0].Message
		if !strings.Contains(condMsg, "PPUIds=11") || !strings.Contains(condMsg, "Xid=2703") {
			t.Errorf("the condition message should contain PPUIds and Xid, got: %s", condMsg)
		}
	})

	t.Run("PPUIds are sorted lexicographically with multiple devices", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		item := makePpuItem(1700009100, []string{"3", "11", "2", "10"}, nil)
		out := checker.NormalizeCheckingItem([]*specs.CheckingItem{item})
		msg := out[0].SuggestedActions.Notification.Events.Rules[0].Message
		if !strings.Contains(msg, "PPUIds=10,11,2,3") {
			t.Errorf("PPUIds should be sorted lexicographically, got: %s", msg)
		}
	})

	t.Run("no Xid field without PpuXidData", func(t *testing.T) {
		checker := newNormalizeTestChecker()
		item := makePpuItem(1700009200, []string{"11"}, nil)
		out := checker.NormalizeCheckingItem([]*specs.CheckingItem{item})
		msg := out[0].SuggestedActions.Notification.Events.Rules[0].Message
		if strings.Contains(msg, "Xid=") {
			t.Errorf("without PpuXidData the Xid= field should not be present, got: %s", msg)
		}
		if !strings.Contains(msg, "PPUIds=11") {
			t.Errorf("should contain PPUIds=11, got: %s", msg)
		}
	})
}
