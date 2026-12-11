// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

type DeviceId string

type DeviceType string

const (
	DeviceTypePPU DeviceType = "ppu"
)

type Device struct {
	Id           DeviceId   `json:"id,omitempty"`
	Name         string     `json:"name,omitempty"`
	UUID         string     `json:"uuid,omitempty"`
	Type         DeviceType `json:"type,omitempty"`
	SerialNumber string     `json:"serialNumber,omitempty"`
	// Minor is the device minor number exported by /proc (Device Minor). Note: Minor does not necessarily equal
	// The management library enumeration index; Id carries the authoritative report number (management library index, falling back to Minor on resolution failure).
	Minor   string            `json:"minor,omitempty"`
	Attrs   map[string]string `json:"attrs,omitempty"`
	Skipped int               `json:"skipped,omitempty"`
	PCI
}

func (d *Device) DeepCopy() *Device {
	if d == nil {
		return nil
	}

	data, err := json.Marshal(d)
	if err != nil {
		panic(fmt.Sprintf("failed to marshal Device: %v", err))
	}

	var copy Device
	if err := json.Unmarshal(data, &copy); err != nil {
		panic(fmt.Sprintf("failed to unmarshal Device: %v", err))
	}

	return &copy
}

func (d *Device) Equals(other *Device) bool {
	return reflect.DeepEqual(d, other)
}

type DeviceList struct {
	Type    DeviceType `json:"type,omitempty"`
	Devices []Device   `json:"devices,omitempty"`
}

/*
ppu-smi --query-gpu=pci.bus_id,pci.domain,pci.bus,pci.device,pci.device_id, --format=csv
pci.bus_id, pci.domain, pci.bus, pci.device, pci.device_id
00000000:61:00.0, 0x0000, 0x61, 0x00, 0x00000000
00000000:6B:00.0, 0x0000, 0x6B, 0x00, 0x00000000
00000000:CA:00.0, 0x0000, 0xCA, 0x00, 0x00000000
00000000:E3:00.0, 0x0000, 0xE3, 0x00, 0x00000000
*/

type PCI struct {
	PciDomain string `json:"pciDomain,omitempty" yaml:"pciDomain,omitempty"`
	PciBus    string `json:"pciBus,omitempty" yaml:"pciBus,omitempty"`
	PciDevice string `json:"pciDevice,omitempty" yaml:"pciDevice,omitempty"`
}

// Regex notes:
// - domain: 4-8 hex digits
// - bus: 2 hex digits
// - device: 2 hex digits
// - optional .function

// parse parses a PCI address string into a PCI struct

// Supports parsing the following string forms into a PCI struct
/*
0006:06:07
00000000:61:00
00000000:61:00.0
*/
func (d *PCI) ParsePCI(s string) bool {
	var pciRegex = regexp.MustCompile(`([0-9a-fA-F]{4,8}):([0-9a-fA-F]{2}):([0-9a-fA-F]{2})(?:\.[0-7])?$`)
	s = strings.TrimSpace(s)
	matches := pciRegex.FindStringSubmatch(s)
	if matches == nil {
		return false
	}

	domain := matches[1]
	// Normalize the domain to 8 digits (zero-padded)
	if len(domain) < 8 {
		domain = fmt.Sprintf("%08s", domain)
	} else {
		domain = domain[len(domain)-8:]
	}

	bus := matches[2]
	device := matches[3]

	d.PciDomain = domain
	d.PciBus = bus
	d.PciDevice = device
	return true
}

// Supports parsing the following string forms into a PCI struct:
// 0006:06:07
// 00000000:61:00
// 00000000:61:00.0

func (d *PCI) PciIsMatched(p string) bool {
	// Handle empty input
	if p == "" {
		return false
	}

	// Create a new PCI object parsing the input string
	pPCI := &PCI{}
	pPCI.ParsePCI(p)

	// Verify the integrity of both PCI objects
	if d.PciDomain == "" || d.PciBus == "" || d.PciDevice == "" {
		return false
	}
	if pPCI.PciDomain == "" || pPCI.PciBus == "" || pPCI.PciDevice == "" {
		return false
	}

	// Normalize and compare each part (case-insensitive)
	return strings.EqualFold(d.PciDomain, pPCI.PciDomain) &&
		strings.EqualFold(d.PciBus, pPCI.PciBus) &&
		strings.EqualFold(d.PciDevice, pPCI.PciDevice)
}

func (d *PCI) ToString() string {
	if d.PciDomain == "" || d.PciBus == "" || d.PciDevice == "" {
		return ""
	}
	return fmt.Sprintf("%v:%v:%v", d.PciDomain, d.PciBus, d.PciDevice)
}

func NewPCI(pci string) *PCI {
	d := &PCI{}
	d.ParsePCI(pci)
	return d
}
