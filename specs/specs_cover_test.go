// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import "testing"

// TestDevice_DeepCopy_Nil covers the nil receiver branch.
func TestDevice_DeepCopy_Nil(t *testing.T) {
	var d *Device
	if got := d.DeepCopy(); got != nil {
		t.Fatalf("nil DeepCopy expects nil, got %+v", got)
	}
}

// TestDevice_DeepCopy_NonNil covers the normal copy branch.
func TestDevice_DeepCopy_NonNil(t *testing.T) {
	d := &Device{Id: "0", UUID: "u0", Type: DeviceTypePPU}
	cp := d.DeepCopy()
	if cp == nil || cp.Id != d.Id || cp.UUID != d.UUID || cp == d {
		t.Fatalf("DeepCopy result is abnormal: %+v", cp)
	}
}
