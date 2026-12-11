// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// Checkpoint convergence scenario tests after the low-frequency scheduling latch fix
// Design doc: docs/designs/plan-a-scheduler-state-continuity.md 6.3
// Simulate the Report sequence produced by the hgml checker under plan A (fault latch):
// During a persistent failure, every tick carries the same Failed item (constant ID, constant DetectedAt).
// ---------------------------------------------------------------------------

const latchChecker = specs.CheckerName("hgml")

// latchReport builds an hgml checker Report carrying the specified Failed items.
func latchReport(items ...*specs.CheckingItem) *specs.Report {
	return &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			latchChecker: {State: specs.Succeeded},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			latchChecker: items,
		},
	}
}

// remappingItem simulates the RemappingRowsRequireReset checking item after the latch fix:
// The ID stays constant (IncludeTimestampInID=false) and DetectedAt keeps the first-detection time.
func remappingItem(detectedAt uint64) *specs.CheckingItem {
	return &specs.CheckingItem{
		Id:   "remap-id-stable",
		Name: "PpuRemappingRowsRequireReset",
		Status: specs.CheckingItemStatus{
			State:                specs.CheckingItemStateFailed,
			DetectedAt:           detectedAt,
			IncludeTimestampInID: false,
			Message:              "GpuIds=6;TS=1785116442;MSG=Remapping rows requires GPU reset.",
		},
	}
}

// TestCheckpoint_NoOscillationWithLatch: persistent failure for 10 ticks:
// Only the first tick triggers an update (reports once); the remaining ticks do not (no repeated reporting).
func TestCheckpoint_NoOscillationWithLatch(t *testing.T) {
	cp := NewCheckpoint("boot")
	const firstTS = uint64(1785116442)

	assert.True(t, cp.Update(latchReport(remappingItem(firstTS))),
		"tick1 first failure should trigger an update")

	for tick := 2; tick <= 10; tick++ {
		// The latch guarantees constant item ID and DetectedAt on every tick
		updated := cp.Update(latchReport(remappingItem(firstTS)))
		assert.False(t, updated, "tick%d persistent failure should not trigger a repeated update", tick)
	}
}

// TestCheckpoint_OtherItemChangeNoNewTS: when a change to another item of the same checker triggers a full replacement,
// This item's DetectedAt is constant (latch-guaranteed), so the copy replaced into the checkpoint has an unchanged message,
// The DetectedAt of report items produced by Build remains the first-detection time.
func TestCheckpoint_OtherItemChangeNoNewTS(t *testing.T) {
	cp := NewCheckpoint("boot")
	const firstTS = uint64(1785116442)

	assert.True(t, cp.Update(latchReport(remappingItem(firstTS))))

	// A new failure appears for another item → triggers full replacement
	other := &specs.CheckingItem{
		Id:   "other-id",
		Name: "PpuEccModeNotEnabled",
		Status: specs.CheckingItemStatus{
			State:      specs.CheckingItemStateFailed,
			DetectedAt: firstTS + 600,
		},
	}
	assert.True(t, cp.Update(latchReport(remappingItem(firstTS), other)),
		"new failures of other items should trigger an update")

	simple, _, _, _ := cp.Build()
	found := false
	for _, it := range simple.Items {
		if it.Name == "PpuRemappingRowsRequireReset" {
			found = true
			assert.Equal(t, firstTS, it.DetectedAt,
				"after full replacement, this item's DetectedAt should still be the first detection time")
		}
	}
	assert.True(t, found, "the report should contain the RemappingRowsRequireReset item")
}

// TestCheckpoint_RecoveryRemovesCondition: failure recovery (Failed items disappear):
// Triggers an update; Build no longer contains the item.
func TestCheckpoint_RecoveryRemovesCondition(t *testing.T) {
	cp := NewCheckpoint("boot")
	assert.True(t, cp.Update(latchReport(remappingItem(1785116442))))

	// Recovery: this checker has no Failed items
	assert.True(t, cp.Update(latchReport()), "failure recovery should trigger an update")

	simple, events, _, _ := cp.Build()
	assert.Empty(t, simple.Items, "the report should no longer contain failure items after recovery")
	assert.Empty(t, events, "no events should be produced after recovery")
}
