// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// TestStub_Run_ConfigDisabled_And_SkippedItems covers in checker.go:
//   - updateCheckingItemConfig: config.Enabled=false → Disabled+skipped hit
//   - Run: skippedCheckingItemMap hits item.Disabled=true
//   - normalizedItems: no.Disabled → State=Skipped；skippedItems continue
//   - normalize: setupCheckingItemConfig matches the itemConfig branch
func TestStub_Run_ConfigDisabled_And_SkippedItems(t *testing.T) {
	checkerName := specs.CheckerName("cfg-checker")

	itemEnabledOff := &specs.CheckingItem{
		Id:       "off-item",
		Name:     "off-item",
		Type:     "t",
		Checkers: []specs.CheckerName{checkerName},
	}
	itemSkipped := &specs.CheckingItem{
		Id:       "skip-item",
		Name:     "skip-item",
		Type:     "t",
		Checkers: []specs.CheckerName{checkerName},
	}
	itemNormal := &specs.CheckingItem{
		Id:       "ok-item",
		Name:     "ok-item",
		Type:     "t",
		Checkers: []specs.CheckerName{checkerName},
	}

	// dh.Run returns and puts Failed/Skipped items into the acceptor, covering the normalize branches
	mockRun := &mockCheckerRun{
		runFn: func(items []*specs.CheckingItem, skipped []string, _ map[specs.DeviceType]*specs.DeviceList, acceptor *Acceptor) *specs.Result {
			acceptor.CheckingItems.Failed = append(acceptor.CheckingItems.Failed, &specs.CheckingItem{
				Id: "ok-item", Name: "ok-item", Type: "t",
				Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed},
			})
			acceptor.CheckingItems.Skipped = append(acceptor.CheckingItems.Skipped, &specs.CheckingItem{
				Id: "skip-acc", Name: "skip-acc", Type: "t",
				Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSkipped},
			})
			return &specs.Result{State: specs.Succeeded}
		},
	}

	mgr := newTestManager()
	if err := NewChecker(mockRun, mgr, WithCheckerName(checkerName)); err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	registeredStub := mgr.stubs[checkerName]

	// config: off-item is disabled (Enabled=false) → updateCheckingItemConfig disabled branch
	itemConfigs := []*types.CheckItemConfig{
		{Name: "off-item", Enabled: false, Args: map[string]string{"a": "b"}},
		{Name: "ok-item", Enabled: true},
	}
	handler := newTestHandlerWithItems(
		&Config{SQLiteDBPath: "/tmp/test.db", SkippedCheckingItems: []string{"skip-item"}},
		[]*specs.CheckingItem{itemEnabledOff, itemSkipped, itemNormal},
		itemConfigs,
	)
	if err := registeredStub.Init(handler, ""); err != nil {
		t.Fatalf("Init: %v", err)
	}

	var got []*specs.CheckingItem
	result := registeredStub.Run(nil, func(items []*specs.CheckingItem, _ *Acceptor) {
		got = items
	})
	if result == nil || result.State != specs.Succeeded {
		t.Fatalf("expected Succeeded, got %v", result)
	}
	// skip-item is filtered by SkippedCheckingItems and must not appear in the normalized result
	for _, it := range got {
		if it.Name == "skip-item" {
			t.Fatal("skip-item should be filtered out")
		}
	}
}
