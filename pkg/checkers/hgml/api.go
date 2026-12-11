// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
)

// libApi is the library-level hgml call surface. The production implementation is
// realLib (calling the pkg/hgml package-level functions directly); unit tests may
// substitute a fake implementation.
type libApi interface {
	Init() hgml.Return
	Shutdown() hgml.Return
	DeviceGetCount() (int, hgml.Return)
	DeviceGetHandleByIndex(index int) (deviceApi, hgml.Return)
	DeviceGetHandleByPciBusId(pci string) (deviceApi, hgml.Return)
	SystemGetDriverVersion() (string, hgml.Return)
}

// deviceApi is the device-level call surface. The production implementation is satisfied by hgml.Device (value-receiver methods).
type deviceApi interface {
	Valid() bool
	GetIndex() (int, hgml.Return)
	GetUUID() (string, hgml.Return)
	GetName() (string, hgml.Return)
	GetTemperature(sensor hgml.TemperatureSensors) (uint32, hgml.Return)
	GetEccMode() (hgml.EnableState, hgml.EnableState, hgml.Return)
	GetTotalEccErrors(errorType hgml.MemoryErrorType, eccType hgml.EccCounterType) (uint64, hgml.Return)
	GetRetiredPagesPendingStatus() (hgml.EnableState, hgml.Return)
	GetRemappedRows() (int, int, bool, bool, hgml.Return)
	GetCurrentClocksEventReasons() (uint64, hgml.Return)
	GetMaxPcieLinkWidth() (uint32, hgml.Return)
	GetCurrPcieLinkWidth() (uint32, hgml.Return)
	GetGpuFabricInfoV() (hgml.GpuFabricInfoV, hgml.Return)
	GetIcnLinkState(link int) (hgml.EnableState, hgml.Return)
	GetFieldValues(values []hgml.FieldValue) hgml.Return
	ValidateInforom() hgml.Return
}

// realLib is the production implementation calling the pkg/hgml package-level functions directly.
type realLib struct{}

func (realLib) Init() hgml.Return     { return hgml.Init() }
func (realLib) Shutdown() hgml.Return { return hgml.Shutdown() }
func (realLib) DeviceGetCount() (int, hgml.Return) {
	return hgml.DeviceGetCount()
}
func (realLib) DeviceGetHandleByIndex(index int) (deviceApi, hgml.Return) {
	d, ret := hgml.DeviceGetHandleByIndex(index)
	return d, ret
}
func (realLib) DeviceGetHandleByPciBusId(pci string) (deviceApi, hgml.Return) {
	d, ret := hgml.DeviceGetHandleByPciBusId(pci)
	return d, ret
}
func (realLib) SystemGetDriverVersion() (string, hgml.Return) {
	return hgml.SystemGetDriverVersion()
}
