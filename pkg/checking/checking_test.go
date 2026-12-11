// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import (
	"testing"
)

// TestGetAllCheckingItems verifies GetAllCheckingItems returns a non-empty list
// where every item has both Name and Type fields set.
func TestGetAllCheckingItems(t *testing.T) {
	allCheckingItems := GetAllCheckingItems()

	if len(allCheckingItems) == 0 {
		t.Fatal("GetAllCheckingItems() returned empty list, expected non-empty")
	}

	for idx, checkingItem := range allCheckingItems {
		if checkingItem == nil {
			t.Errorf("item[%d] is nil", idx)
			continue
		}
		if checkingItem.Name == "" {
			t.Errorf("item[%d] has empty Name", idx)
		}
		if checkingItem.Type == "" {
			t.Errorf("item[%d] (Name=%q) has empty Type", idx, checkingItem.Name)
		}
	}
}

// TestGetAllCheckingItemsContainsKnownItems verifies that the retained checking
// items (hgml hardware, alixpu kernel module, PPU resource) are present.
func TestGetAllCheckingItemsContainsKnownItems(t *testing.T) {
	knownItemNames := []string{
		PpuEccModeNotEnabled,
		PpuDeviceLost,
		PpuTempIsHigh,
		AlixpuKernelModuleMismatch,
		PpuResourceMismatch,
	}

	allCheckingItems := GetAllCheckingItems()
	itemNameSet := make(map[string]bool, len(allCheckingItems))
	for _, checkingItem := range allCheckingItems {
		itemNameSet[checkingItem.Name] = true
	}

	for _, expectedName := range knownItemNames {
		if !itemNameSet[expectedName] {
			t.Errorf("expected item %q not found in GetAllCheckingItems()", expectedName)
		}
	}
}

// TestGetAllCheckingItemsNoDuplicateNames verifies there are no duplicate item names.
func TestGetAllCheckingItemsNoDuplicateNames(t *testing.T) {
	allCheckingItems := GetAllCheckingItems()
	seenItemNames := make(map[string]int)

	for _, checkingItem := range allCheckingItems {
		seenItemNames[checkingItem.Name]++
	}

	for itemName, occurrenceCount := range seenItemNames {
		if occurrenceCount > 1 {
			t.Errorf("duplicate checking item name %q appears %d times", itemName, occurrenceCount)
		}
	}
}

// TestCheckingItemTypeConstants verifies that the type constants are defined
// and non-empty.
func TestCheckingItemTypeConstants(t *testing.T) {
	typeConstantCases := []struct {
		constantValue string
		constantName  string
	}{
		{CheckingItemTypeECC, "CheckingItemTypeECC"},
		{CheckingItemTypeHW, "CheckingItemTypeHW"},
		{CheckingItemTypePpuXID, "CheckingItemTypePpuXID"},
	}

	for _, typeCase := range typeConstantCases {
		t.Run(typeCase.constantName, func(t *testing.T) {
			if typeCase.constantValue == "" {
				t.Errorf("constant %s is empty", typeCase.constantName)
			}
		})
	}
}

// TestRetainedItemNames verifies the retained item name constants are correctly set.
func TestRetainedItemNames(t *testing.T) {
	testCases := []struct {
		actualName   string
		expectedName string
	}{
		{AlixpuKernelModuleMismatch, "AlixpuKernelModuleMismatch"},
		{PpuResourceMismatch, "PpuResourceMismatch"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.expectedName, func(t *testing.T) {
			if testCase.actualName != testCase.expectedName {
				t.Errorf("name constant = %q, want %q", testCase.actualName, testCase.expectedName)
			}
		})
	}
}
