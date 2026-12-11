// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

type Record struct {
	Name      string
	Data      map[string]string
	DeviceIds []string
	// DevUUID/DevPCI are the stable physical identity of the affected device, used to fill AffectedDevice.UUID/PCI.
	DevUUID string
	DevPCI  string
	// When DetectedAt is non-zero, Setup uses it as the detection time (low-frequency items keep
	// the first detection time across cycles, keeping the event message TS stable); 0 means the current time.
	DetectedAt uint64
	Condition  func(r *Record, args map[string]string) bool `json:"-" yaml:"-"`
}

func NewRecord(name string) *Record {
	return &Record{
		Name:      name,
		DeviceIds: []string{},
	}
}

func (r *Record) WithData(key, val string) *Record {
	if r.Data == nil {
		r.Data = map[string]string{}
	}
	r.Data[key] = val
	return r
}

func (r *Record) WithDevice(id string) *Record {
	r.DeviceIds = append(r.DeviceIds, id)
	return r
}

func (r *Record) IsMatched(c *specs.CheckingItem) bool {
	return r.Name == c.Name
}

func (r *Record) Setup(c *specs.CheckingItem) {
	if c.Status.Data == nil {
		c.Status.Data = map[string]any{}
	}
	c.Status.State = specs.CheckingItemStateFailed
	if r.DetectedAt != 0 {
		// Low-frequency item latch scenario: keep the first detection time so the TS stays stable across cycles.
		c.Status.DetectedAt = r.DetectedAt
	} else {
		c.Status.DetectedAt = uint64(time.Now().Unix())
	}
	c.Status.Data["info"] = r.Data
	for _, id := range r.DeviceIds {
		c.Status.AffectedDevices = append(c.Status.AffectedDevices, specs.AffectedDevice{
			ID:   specs.DeviceId(id),
			Type: specs.DeviceTypePPU,
			UUID: r.DevUUID,
			PCI:  r.DevPCI,
		})
	}
}
