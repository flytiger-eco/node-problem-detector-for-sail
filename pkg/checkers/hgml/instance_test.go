// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
)

func newTestInstance(lib libApi) *Instance {
	i := NewInstance(0)
	i.logger = logr.Discard()
	i.lib = lib
	i.devices = map[int]*DeviceInfo{}
	i.records = []*Record{}
	return i
}

func ppuDeviceList(n int) map[specs.DeviceType]*specs.DeviceList {
	devs := []specs.Device{}
	for i := 0; i < n; i++ {
		pci := specs.NewPCI("0001:03:00")
		devs = append(devs, specs.Device{
			Id:   specs.DeviceId(string(rune('0' + i))),
			Type: specs.DeviceTypePPU,
			UUID: "PPU-test-uuid",
			PCI:  *pci,
		})
	}
	return map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {Type: specs.DeviceTypePPU, Devices: devs},
	}
}

// findItem fetches a checking item from the registry by name.
func findItem(name string) *specs.CheckingItem {
	for _, item := range checking.GetAllCheckingItems() {
		if item.Name == name {
			return item
		}
	}
	return nil
}

func newAcceptor() *framework.Acceptor {
	return &framework.Acceptor{CheckingItems: &framework.CheckSummary{
		Succeeded: []*specs.CheckingItem{},
		Failed:    []*specs.CheckingItem{},
		Skipped:   []*specs.CheckingItem{},
	}}
}

func TestInstance_Init_NilLib(t *testing.T) {
	i := NewInstance(0)
	assert.Nil(t, i.lib)
	// Run on a non-initialized instance returns nil directly
	err := i.Run(nil, nil, nil, newAcceptor())
	assert.NoError(t, err)
}

func TestInstance_Init_SkipsLibInitWhenHgmlReady(t *testing.T) {
	// production semantics: once InitHgmlLibs has done the process-level init, Instance.Init does not repeat it
	fake := &fakeLib{initRet: hgml.Success}
	i := NewInstance(0)
	i.lib = fake
	// simulate the process state where InitHgmlLibs has completed
	p := gomonkey.ApplyFunc(utils.HgmlInited, func() bool { return true })
	defer p.Reset()
	err := i.Init(logr.Discard(), ppuDeviceList(1))
	assert.NoError(t, err)
	assert.False(t, fake.initCalled, "lib.Init must not be called again once the process is initialized")
}

func TestInstance_Init_CallsLibInitWhenNotReady(t *testing.T) {
	fake := &fakeLib{initRet: hgml.Success}
	i := NewInstance(0)
	i.lib = fake
	p := gomonkey.ApplyFunc(utils.HgmlInited, func() bool { return false })
	defer p.Reset()
	err := i.Init(logr.Discard(), ppuDeviceList(1))
	assert.NoError(t, err)
	assert.True(t, fake.initCalled, "lib.Init must be called when the process is not initialized")
}

func TestInstance_Init_DevicesFromList(t *testing.T) {
	i := NewInstance(0)
	i.lib = &fakeLib{initRet: hgml.Success}
	err := i.Init(logr.Discard(), ppuDeviceList(3))
	assert.NoError(t, err)
	assert.Len(t, i.devices, 3)
	// non-PPU types are ignored
	mixed := ppuDeviceList(2)
	mixed[specs.DeviceType("nic")] = &specs.DeviceList{Type: specs.DeviceType("nic"), Devices: []specs.Device{{Id: "0"}}}
	i2 := NewInstance(0)
	i2.lib = &fakeLib{initRet: hgml.Success}
	_ = i2.Init(logr.Discard(), mixed)
	assert.Len(t, i2.devices, 2)
}

func TestInstance_Init_BadDevIdSkipped(t *testing.T) {
	dl := ppuDeviceList(1)
	dl[specs.DeviceTypePPU].Devices[0].Id = "not-a-number"
	i := NewInstance(0)
	i.lib = &fakeLib{initRet: hgml.Success}
	err := i.Init(logr.Discard(), dl)
	assert.NoError(t, err)
	assert.Len(t, i.devices, 0)
}

func TestInstance_Run_DeviceLost(t *testing.T) {
	dev := newTestDevice()
	lib := &fakeLib{dev: dev, count: 1, countRet: hgml.Success, driverVersion: "2.3.1", driverRet: hgml.Success}
	i := newTestInstance(lib)
	pci := specs.NewPCI("0001:03:00")
	i.devices[0] = &DeviceInfo{Index: 0, PCI: *pci, UUID: "PPU-test-uuid", logger: logr.Discard(), lib: lib}

	items := []*specs.CheckingItem{findItem(checking.PpuDeviceLost).Clone()}
	acceptor := newAcceptor()
	// 2 cards expected but hgml sees 1 -> PpuDeviceLost
	err := i.Run(items, nil, ppuDeviceList(2), acceptor)
	assert.NoError(t, err)
	found := false
	for _, item := range acceptor.CheckingItems.Failed {
		if item.Name == checking.PpuDeviceLost {
			found = true
			assert.Equal(t, specs.CheckingItemStateFailed, item.Status.State)
		}
	}
	assert.True(t, found, "PpuDeviceLost must be reported")
}

func TestInstance_Run_DeviceLostSkipped(t *testing.T) {
	dev := newTestDevice()
	lib := &fakeLib{dev: dev, count: 1, countRet: hgml.Success, driverVersion: "2.3.1", driverRet: hgml.Success}
	i := newTestInstance(lib)
	acceptor := newAcceptor()
	err := i.Run([]*specs.CheckingItem{findItem(checking.PpuDeviceLost).Clone()}, []string{checking.PpuDeviceLost}, ppuDeviceList(2), acceptor)
	assert.NoError(t, err)
	assert.Empty(t, acceptor.CheckingItems.Failed)
}

func TestInstance_Run_CountOk(t *testing.T) {
	dev := newTestDevice()
	lib := &fakeLib{dev: dev, count: 2, countRet: hgml.Success, driverVersion: "2.3.1", driverRet: hgml.Success}
	i := newTestInstance(lib)
	acceptor := newAcceptor()
	err := i.Run([]*specs.CheckingItem{findItem(checking.PpuDeviceLost).Clone()}, nil, ppuDeviceList(2), acceptor)
	assert.NoError(t, err)
	assert.Empty(t, acceptor.CheckingItems.Failed)
}

func TestInstance_Run_DriverVersionFails(t *testing.T) {
	dev := newTestDevice()
	lib := &fakeLib{dev: dev, count: 1, countRet: hgml.Success, driverRet: hgml.ErrorUnknown}
	i := newTestInstance(lib)
	acceptor := newAcceptor()
	// a driver-version failure does not affect the rest
	err := i.Run(nil, nil, ppuDeviceList(1), acceptor)
	assert.NoError(t, err)
	assert.Empty(t, i.driverVersion)
}

func TestInstance_GetDriverVersion(t *testing.T) {
	i := NewInstance(0)
	_, err := i.GetDriverVersion()
	assert.Error(t, err, "an error is expected when not initialized")

	i.lib = &fakeLib{driverVersion: "2.3.1-r684ce111119", driverRet: hgml.Success}
	ver, err := i.GetDriverVersion()
	assert.NoError(t, err)
	assert.Equal(t, "2.3.1-r684ce111119", ver)

	i.lib = &fakeLib{driverRet: hgml.ErrorUnknown}
	_, err = i.GetDriverVersion()
	assert.Error(t, err)
}
