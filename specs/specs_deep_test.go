// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import (
	"testing"
)

// TestDeep_DeviceDeepCopy verifies that DeepCopy produces an independent clone
// with equal field values.
func TestDeep_DeviceDeepCopy(t *testing.T) {
	original := &Device{
		Id:           DeviceId("0"),
		Name:         "PPU Accelerator B",
		UUID:         "GPU-aabb1122-ccdd-3344-eeff-55667788aabb",
		Type:         DeviceTypePPU,
		SerialNumber: "SN-12345",
		PCI:          *NewPCI("0000:3b:00.0"),
	}

	copied := original.DeepCopy()

	if copied == nil {
		t.Fatal("DeepCopy() returned nil for a non-nil Device")
	}

	if copied == original {
		t.Error("DeepCopy() returned the same pointer; expected a new allocation")
	}

	if copied.Id != original.Id {
		t.Errorf("Id: got %q, want %q", copied.Id, original.Id)
	}
	if copied.Name != original.Name {
		t.Errorf("Name: got %q, want %q", copied.Name, original.Name)
	}
	if copied.UUID != original.UUID {
		t.Errorf("UUID: got %q, want %q", copied.UUID, original.UUID)
	}
	if copied.Type != original.Type {
		t.Errorf("Type: got %q, want %q", copied.Type, original.Type)
	}
	if copied.SerialNumber != original.SerialNumber {
		t.Errorf("SerialNumber: got %q, want %q", copied.SerialNumber, original.SerialNumber)
	}
	if copied.PCI.PciBus != original.PCI.PciBus {
		t.Errorf("PCI.PciBus: got %q, want %q", copied.PCI.PciBus, original.PCI.PciBus)
	}
}

// TestDeep_DeviceDeepCopy_Nil confirms that DeepCopy on a nil *Device returns nil.
func TestDeep_DeviceDeepCopy_Nil(t *testing.T) {
	var d *Device
	result := d.DeepCopy()
	if result != nil {
		t.Errorf("DeepCopy() on nil Device returned non-nil value: %+v", result)
	}
}

// TestDeep_DeviceDeepCopy_WithAttrs verifies that the Attrs map is deep-copied
// such that mutations to the copy do not affect the original.
func TestDeep_DeviceDeepCopy_WithAttrs(t *testing.T) {
	original := &Device{
		Id:   DeviceId("1"),
		Name: "PPU Accelerator C",
		UUID: "GPU-11223344-5566-7788-99aa-bbccddeeff00",
		Type: DeviceTypePPU,
		Attrs: map[string]string{
			"driverVersion": "1.2.3",
			"topology":      "ring",
		},
		PCI: *NewPCI("0000:86:00.0"),
	}

	copied := original.DeepCopy()

	if copied == nil {
		t.Fatal("DeepCopy() returned nil")
	}

	// Mutate the copy's Attrs and confirm the original is unchanged.
	copied.Attrs["driverVersion"] = "999.0.0"
	if original.Attrs["driverVersion"] != "1.2.3" {
		t.Errorf("mutating copied Attrs affected original: original.Attrs[\"driverVersion\"] = %q, want %q",
			original.Attrs["driverVersion"], "1.2.3")
	}

	// Confirm equal value count.
	if len(copied.Attrs) != len(original.Attrs) {
		t.Errorf("Attrs length: got %d, want %d", len(copied.Attrs), len(original.Attrs))
	}
}

// TestDeep_DeviceDeepCopy_IsIndependent verifies that mutating scalar fields
// of the copy does not affect the original.
func TestDeep_DeviceDeepCopy_IsIndependent(t *testing.T) {
	original := &Device{
		Id:   DeviceId("2"),
		Name: "PPU Accelerator A",
		UUID: "GPU-ffffffff-aaaa-bbbb-cccc-dddddddddddd",
		Type: DeviceTypePPU,
		PCI:  *NewPCI("0000:ca:00.0"),
	}

	copied := original.DeepCopy()
	copied.Name = "MUTATED"

	if original.Name != "PPU Accelerator A" {
		t.Errorf("mutating copied Name affected original: original.Name = %q", original.Name)
	}
}

// ---------------------------------------------------------------------------
// PCI.ToString tests
// ---------------------------------------------------------------------------

// TestDeep_PCIToString verifies the formatted output for a fully populated PCI.
func TestDeep_PCIToString(t *testing.T) {
	pci := NewPCI("0000:3b:00.0")
	result := pci.ToString()
	if result == "" {
		t.Error("ToString() returned empty string for valid PCI address")
	}

	// The result must contain domain, bus and device separated by colons.
	if pci.PciDomain == "" || pci.PciBus == "" || pci.PciDevice == "" {
		t.Fatalf("NewPCI failed to parse test PCI address; domain=%q bus=%q device=%q",
			pci.PciDomain, pci.PciBus, pci.PciDevice)
	}

	expectedResult := pci.PciDomain + ":" + pci.PciBus + ":" + pci.PciDevice
	if result != expectedResult {
		t.Errorf("ToString() = %q, want %q", result, expectedResult)
	}
}

// TestDeep_PCIToString_Empty confirms that an empty (zero-value) PCI returns
// an empty string.
func TestDeep_PCIToString_Empty(t *testing.T) {
	emptyPCI := &PCI{}
	result := emptyPCI.ToString()
	if result != "" {
		t.Errorf("ToString() on empty PCI = %q, want empty string", result)
	}
}

// TestDeep_PCIToString_PartiallyPopulated confirms that a PCI with only some
// fields populated also returns an empty string.
func TestDeep_PCIToString_PartiallyPopulated(t *testing.T) {
	partialPCI := &PCI{
		PciDomain: "00000000",
		// PciBus and PciDevice intentionally left empty.
	}
	result := partialPCI.ToString()
	if result != "" {
		t.Errorf("ToString() on partially populated PCI = %q, want empty string", result)
	}
}

// ---------------------------------------------------------------------------
// AffectedDevice.String tests
// ---------------------------------------------------------------------------

// TestDeep_AffectedDeviceString verifies the standard "type:id" formatting.
func TestDeep_AffectedDeviceString(t *testing.T) {
	ad := AffectedDevice{
		Type: DeviceTypePPU,
		ID:   DeviceId("3"),
	}
	result := ad.String()

	expectedResult := string(DeviceTypePPU) + ":" + "3"
	if result != expectedResult {
		t.Errorf("AffectedDevice.String() = %q, want %q", result, expectedResult)
	}
}

// TestDeep_AffectedDeviceString_PPUType confirms the format for the
// PPU device type.
func TestDeep_AffectedDeviceString_PPUType(t *testing.T) {
	ad := AffectedDevice{
		Type: DeviceTypePPU,
		ID:   DeviceId("0"),
	}
	result := ad.String()

	expectedResult := string(DeviceTypePPU) + ":" + "0"
	if result != expectedResult {
		t.Errorf("AffectedDevice.String() = %q, want %q", result, expectedResult)
	}
}

// TestDeep_AffectedDeviceString_EmptyFields verifies the output when both
// fields are empty strings.
func TestDeep_AffectedDeviceString_EmptyFields(t *testing.T) {
	ad := AffectedDevice{}
	result := ad.String()

	// Both fields are empty so the result should be ":"
	if result != ":" {
		t.Errorf("AffectedDevice.String() with empty fields = %q, want %q", result, ":")
	}
}
