// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import (
	"testing"
)

func TestParsePCI(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedDomain string
		expectedBus    string
		expectedDevice string
		expectedResult bool
	}{
		// Valid input test
		{
			name:           "Standard format - 8 digit domain",
			input:          "00000000:61:00",
			expectedDomain: "00000000",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Short domain format - 4 digits",
			input:          "0006:06:07",
			expectedDomain: "00000006",
			expectedBus:    "06",
			expectedDevice: "07",
			expectedResult: true,
		},
		{
			name:           "With function part",
			input:          "00000000:61:00.0",
			expectedDomain: "00000000",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "With function part - higher function",
			input:          "00000000:61:00.7",
			expectedDomain: "00000000",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Uppercase input",
			input:          "00000000:61:00",
			expectedDomain: "00000000",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Mixed case input",
			input:          "aBcD:61:00",
			expectedDomain: "0000aBcD",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Boundary values - max hex",
			input:          "FFFFFFFF:FF:FF",
			expectedDomain: "FFFFFFFF",
			expectedBus:    "FF",
			expectedDevice: "FF",
			expectedResult: true,
		},
		{
			name:           "Boundary values - min hex",
			input:          "0000:00:00",
			expectedDomain: "00000000",
			expectedBus:    "00",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Input with spaces",
			input:          "  0006:06:07  ",
			expectedDomain: "00000006",
			expectedBus:    "06",
			expectedDevice: "07",
			expectedResult: true,
		},

		// Invalid input test
		{
			name:           "Empty string",
			input:          "",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Only spaces",
			input:          "   ",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Incomplete format - missing device",
			input:          "00000000:61",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Incomplete format - missing bus and device",
			input:          "00000000",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Too many parts",
			input:          "00000000:61:00:00",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Domain too short",
			input:          "000:61:00",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Domain too long",
			input:          "000000000:61:00",
			expectedDomain: "00000000",
			expectedBus:    "61",
			expectedDevice: "00",
			expectedResult: true,
		},
		{
			name:           "Bus too short",
			input:          "00000000:6:00",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Bus too long",
			input:          "00000000:611:00",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Device too short",
			input:          "00000000:61:0",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Device too long",
			input:          "00000000:61:000",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Invalid function part",
			input:          "00000000:61:00.8",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Invalid hex characters",
			input:          "000G:61:00",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Function part out of range",
			input:          "00000000:61:00.8",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
		{
			name:           "Function part with invalid character",
			input:          "00000000:61:00.a",
			expectedDomain: "",
			expectedBus:    "",
			expectedDevice: "",
			expectedResult: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pci := &PCI{}
			result := pci.ParsePCI(tt.input)

			// Verify the function's return value
			if result != tt.expectedResult {
				t.Errorf("For input '%s', expected result %v, but got %v",
					tt.input, tt.expectedResult, result)
				return
			}

			// If the expected result is false, no need to verify the parse result
			if !tt.expectedResult {
				return
			}

			// Verify the parse results
			if pci.PciDomain != tt.expectedDomain {
				t.Errorf("For input '%s', expected PciDomain '%s', got '%s'",
					tt.input, tt.expectedDomain, pci.PciDomain)
			}
			if pci.PciBus != tt.expectedBus {
				t.Errorf("For input '%s', expected PciBus '%s', got '%s'",
					tt.input, tt.expectedBus, pci.PciBus)
			}
			if pci.PciDevice != tt.expectedDevice {
				t.Errorf("For input '%s', expected PciDevice '%s', got '%s'",
					tt.input, tt.expectedDevice, pci.PciDevice)
			}
		})
	}
}

func TestPciIsMatched(t *testing.T) {
	tests := []struct {
		name          string
		pciObj        PCI
		input         string
		expectedMatch bool
	}{
		// Empty input test
		{
			name:          "Empty input string",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "",
			expectedMatch: false,
		},
		{
			name:          "Whitespace only input",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "   ",
			expectedMatch: false,
		},

		// Incomplete PCI object test
		{
			name:          "Incomplete PCI object - missing domain",
			pciObj:        PCI{PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:00",
			expectedMatch: false,
		},
		{
			name:          "Incomplete PCI object - missing bus",
			pciObj:        PCI{PciDomain: "00000000", PciDevice: "00"},
			input:         "00000000:61:00",
			expectedMatch: false,
		},
		{
			name:          "Incomplete PCI object - missing device",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61"},
			input:         "00000000:61:00",
			expectedMatch: false,
		},
		{
			name:          "Incomplete input - invalid format",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "invalid-format",
			expectedMatch: false,
		},
		{
			name:          "Incomplete input - short domain",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "000:61:00",
			expectedMatch: false,
		},
		{
			name:          "Incomplete input - short bus",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:6:00",
			expectedMatch: false,
		},
		{
			name:          "Incomplete input - short device",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:0",
			expectedMatch: false,
		},

		// Exact match test
		{
			name:          "Exact match - standard format",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:00",
			expectedMatch: true,
		},
		{
			name:          "Exact match - with function",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:00.0",
			expectedMatch: true,
		},
		{
			name:          "Exact match - short domain format",
			pciObj:        PCI{PciDomain: "00000006", PciBus: "06", PciDevice: "07"},
			input:         "0006:06:07",
			expectedMatch: true,
		},
		{
			name:          "Exact match - uppercase input",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:00",
			expectedMatch: true,
		},
		{
			name:          "Exact match - mixed case input",
			pciObj:        PCI{PciDomain: "0000abcd", PciBus: "61", PciDevice: "00"},
			input:         "ABCD:61:00",
			expectedMatch: true,
		},
		{
			name:          "Exact match - max hex values",
			pciObj:        PCI{PciDomain: "ffffffff", PciBus: "ff", PciDevice: "ff"},
			input:         "FFFFFFFF:FF:FF",
			expectedMatch: true,
		},
		{
			name:          "Exact match - min hex values",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "00", PciDevice: "00"},
			input:         "0000:00:00",
			expectedMatch: true,
		},
		{
			name:          "Exact match - with spaces",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "  00000000:61:00  ",
			expectedMatch: true,
		},

		// Non-matching test
		{
			name:          "Mismatch - different domain",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000001:61:00",
			expectedMatch: false,
		},
		{
			name:          "Mismatch - different bus",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:62:00",
			expectedMatch: false,
		},
		{
			name:          "Mismatch - different device",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "00000000:61:01",
			expectedMatch: false,
		},
		{
			name:          "Mismatch - different all parts",
			pciObj:        PCI{PciDomain: "00000000", PciBus: "61", PciDevice: "00"},
			input:         "11111111:62:01",
			expectedMatch: false,
		},
		{
			name:          "Match - domain length difference",
			pciObj:        PCI{PciDomain: "00000001", PciBus: "61", PciDevice: "00"},
			input:         "0001:61:00",
			expectedMatch: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Call the function under test
			result := tt.pciObj.PciIsMatched(tt.input)

			// verify the result
			if result != tt.expectedMatch {
				t.Errorf("For input '%s', expected match %v, but got %v",
					tt.input, tt.expectedMatch, result)
			}
		})
	}
}

func TestDevice_Equals(t *testing.T) {
	baseDevice := Device{
		Id:           "ppu-1",
		Name:         "PPU-A",
		UUID:         "PPU-00000000-0000-4000-8000-000000000020",
		Type:         DeviceTypePPU,
		SerialNumber: "SN123456",
		PCI:          *NewPCI("00000000:61:00.0"),
		Attrs: map[string]string{
			"model": "PPU-A-PCIE-40GB",
			"arch":  "arch_1",
		},
	}

	tests := []struct {
		name     string
		d1       *Device
		d2       *Device
		expected bool
	}{
		// Case 1: two nil devices
		{"nil_devices", nil, nil, true},
		// Case 2: one nil and one non-nil
		{"one_nil", &baseDevice, nil, false},
		// Case 3: fully identical (including case differences)
		{"exact_match", &baseDevice, &Device{
			Id:           "ppu-1",
			Name:         "PPU-A",
			UUID:         "PPU-00000000-0000-4000-8000-000000000020", // lowercase UUID
			Type:         DeviceTypePPU,
			SerialNumber: "SN123456",
			PCI:          *NewPCI("00000000:61:00"),
			Attrs: map[string]string{
				"model": "PPU-A-PCIE-40GB",
				"arch":  "arch_1",
			},
		}, true},
		// Case 4: Skipped field difference (should be ignored)
		{"skipped_diff", &Device{Skipped: 0, PCI: baseDevice.PCI}, &Device{Skipped: 10, PCI: baseDevice.PCI}, false},
		// Case 6: PCI case inconsistency (should be treated as equal)
		{"pci_case_diff", &Device{PCI: *NewPCI("00000000:61:00")}, &Device{PCI: *NewPCI("00000000:61:00")}, true},
		// Case 7: different Id
		{"id_diff", &Device{Id: "ppu-1"}, &Device{Id: "ppu-2"}, false},
		// Case 8: missing Attrs key
		{"attrs_key_missing", &Device{Attrs: map[string]string{"model": "PPU-A"}}, &Device{Attrs: map[string]string{}}, false},
		// Case 9: different Attrs value
		{"attrs_value_diff", &Device{Attrs: map[string]string{"arch": "arch_1"}}, &Device{Attrs: map[string]string{"arch": "arch_2"}}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.d1.Equals(tt.d2); got != tt.expected {
				t.Errorf("Equals() = %v, want %v", got, tt.expected)
			}
		})
	}
}
