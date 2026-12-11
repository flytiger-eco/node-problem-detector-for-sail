// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checking

import "github.com/flytiger-eco/node-problem-detector-for-sail/specs"

func GetAllCheckingItems() []*specs.CheckingItem {
	items := []*specs.CheckingItem{}
	items = append(items, PpuHWErrorList...)
	items = append(items, PpuEccErrorList...)
	items = append(items, PpuPcieErrorList...)
	items = append(items, PpuFabricErrorList...)
	items = append(items, AlixpuKernelModuleMismatchItem)
	items = append(items, PpuResourceMismatchItem)
	items = append(items, PpuXIDErrorList...)
	return items
}
