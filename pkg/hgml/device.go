// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

/*
#include "hgmlc.h"
*/
import "C"

import (
	"unsafe"
)

// Device is a PPU device handle (whole card or MIG instance).
type Device struct {
	handle C.hgmlDevice_t
}

// Valid reports whether the handle is non-nil.
func (d Device) Valid() bool {
	return d.handle != nil
}

// GetIndex returns the device index.
func (d Device) GetIndex() (int, Return) {
	var idx C.uint
	ret := Return(C.w_get_index(d.handle, &idx))
	trace("hgmlDeviceGetIndex", ret, "index", int(idx))
	return int(idx), ret
}

// GetUUID returns the device UUID.
func (d Device) GetUUID() (string, Return) {
	buf := make([]C.char, uuidBufferSize)
	ret := Return(C.w_get_uuid(d.handle, &buf[0], C.uint(len(buf))))
	trace("hgmlDeviceGetUUID", ret, "uuid", C.GoString(&buf[0]))
	return C.GoString(&buf[0]), ret
}

// GetName returns the device name.
func (d Device) GetName() (string, Return) {
	buf := make([]C.char, nameBufferSize)
	ret := Return(C.w_get_name(d.handle, &buf[0], C.uint(len(buf))))
	trace("hgmlDeviceGetName", ret, "name", C.GoString(&buf[0]))
	return C.GoString(&buf[0]), ret
}

// GetTemperature returns the sensor temperature in Celsius.
func (d Device) GetTemperature(sensor TemperatureSensors) (uint32, Return) {
	var t C.uint
	ret := Return(C.w_get_temp(d.handle, C.int(sensor), &t))
	trace("hgmlDeviceGetTemperature", ret, "sensor", int(sensor), "temp", uint(t))
	return uint32(t), ret
}

// GetEccMode returns the current/pending ECC modes.
func (d Device) GetEccMode() (EnableState, EnableState, Return) {
	var cur, pend C.uint
	ret := Return(C.w_get_ecc_mode(d.handle, &cur, &pend))
	trace("hgmlDeviceGetEccMode", ret, "current", uint(cur), "pending", uint(pend))
	return EnableState(cur), EnableState(pend), ret
}

// GetMemoryErrorCounter returns the ECC error count for the given type/counter/location.
func (d Device) GetMemoryErrorCounter(errorType MemoryErrorType, eccType EccCounterType, location MemoryLocation) (uint64, Return) {
	var c C.ulonglong
	ret := Return(C.w_get_mem_err(d.handle, C.int(errorType), C.int(eccType), C.int(location), &c))
	trace("hgmlDeviceGetMemoryErrorCounter", ret, "errorType", int(errorType), "eccType", int(eccType), "location", int(location), "count", uint64(c))
	return uint64(c), ret
}

// GetTotalEccErrors returns the total ECC error count of the device.
func (d Device) GetTotalEccErrors(errorType MemoryErrorType, eccType EccCounterType) (uint64, Return) {
	var c C.ulonglong
	ret := Return(C.w_get_total_ecc(d.handle, C.int(errorType), C.int(eccType), &c))
	trace("hgmlDeviceGetTotalEccErrors", ret, "errorType", int(errorType), "eccType", int(eccType), "total", uint64(c))
	return uint64(c), ret
}

// GetRetiredPagesPendingStatus reports whether retired pages are pending.
func (d Device) GetRetiredPagesPendingStatus() (EnableState, Return) {
	var p C.uint
	ret := Return(C.w_get_retired_pending(d.handle, &p))
	trace("hgmlDeviceGetRetiredPagesPendingStatus", ret, "pending", uint(p))
	return EnableState(p), ret
}

// GetRemappedRows returns row-remapping status (corr/uncorr counts, pending, failed).
func (d Device) GetRemappedRows() (int, int, bool, bool, Return) {
	var corr, unc C.int
	var pend, failed C.uint
	ret := Return(C.w_get_remapped(d.handle, &corr, &unc, &pend, &failed))
	trace("hgmlDeviceGetRemappedRows", ret, "corr", int(corr), "uncorr", int(unc), "pending", uint(pend), "failed", uint(failed))
	return int(corr), int(unc), pend != 0, failed != 0, ret
}

// GetCurrentClocksEventReasons returns the current throttle/event reason bitmask.
func (d Device) GetCurrentClocksEventReasons() (uint64, Return) {
	var r C.ulonglong
	ret := Return(C.w_get_clk_reasons(d.handle, &r))
	trace("hgmlDeviceGetCurrentClocksEventReasons", ret, "reasons", uint64(r))
	return uint64(r), ret
}

// GetMaxPcieLinkWidth returns the maximum PCIe link width.
func (d Device) GetMaxPcieLinkWidth() (uint32, Return) {
	var w C.uint
	ret := Return(C.w_get_max_pcie(d.handle, &w))
	trace("hgmlDeviceGetMaxPcieLinkWidth", ret, "width", uint(w))
	return uint32(w), ret
}

// GetCurrPcieLinkWidth returns the current PCIe link width.
func (d Device) GetCurrPcieLinkWidth() (uint32, Return) {
	var w C.uint
	ret := Return(C.w_get_curr_pcie(d.handle, &w))
	trace("hgmlDeviceGetCurrPcieLinkWidth", ret, "width", uint(w))
	return uint32(w), ret
}

// GetGpuFabricInfoV returns fabric info (Version is fixed to the v3 encoding internally).
func (d Device) GetGpuFabricInfoV() (GpuFabricInfoV, Return) {
	info := GpuFabricInfoV{Version: uint32(unsafe.Sizeof(GpuFabricInfoV{})) | gpuFabricInfoV3VersionPart}
	ret := Return(C.w_get_fabric(d.handle, (*C.hgmlGpuFabricInfoC_t)(unsafe.Pointer(&info))))
	trace("hgmlDeviceGetGpuFabricInfoV", ret, "state", info.State, "status", info.Status, "healthMask", info.HealthMask, "healthSummary", info.HealthSummary)
	return info, ret
}

// GetIcnLinkState returns the ICN link state (FeatureEnabled/FeatureDisabled).
func (d Device) GetIcnLinkState(link int) (EnableState, Return) {
	var s C.uint
	ret := Return(C.w_get_icn_state(d.handle, C.uint(link), &s))
	trace("hgmlDeviceGetIcnLinkState", ret, "link", link, "state", uint(s))
	return EnableState(s), ret
}

// GetFieldValues queries field values in bulk (Ret/Value are filled in place).
func (d Device) GetFieldValues(values []FieldValue) Return {
	if len(values) == 0 {
		return Success
	}
	ret := Return(C.w_get_fields(d.handle, C.int(len(values)), (*C.hgmlFieldValueC_t)(unsafe.Pointer(&values[0]))))
	trace("hgmlDeviceGetFieldValues", ret, "count", len(values))
	return ret
}

// GetMaxMigDeviceCount returns the maximum number of MIG instances the device supports.
func (d Device) GetMaxMigDeviceCount() (int, Return) {
	var c C.uint
	ret := Return(C.w_max_mig(d.handle, &c))
	trace("hgmlDeviceGetMaxMigDeviceCount", ret, "max", int(c))
	return int(c), ret
}

// GetMigDeviceHandleByIndex returns a MIG instance handle by index.
func (d Device) GetMigDeviceHandleByIndex(index int) (Device, Return) {
	var h C.hgmlDevice_t
	ret := Return(C.w_mig_handle(d.handle, C.uint(index), &h))
	trace("hgmlDeviceGetMigDeviceHandleByIndex", ret, "index", index)
	return Device{handle: h}, ret
}

// GetGpuInstanceId returns the GPU Instance ID of a MIG instance.
func (d Device) GetGpuInstanceId() (int, Return) {
	var id C.uint
	ret := Return(C.w_gpu_inst(d.handle, &id))
	trace("hgmlDeviceGetGpuInstanceId", ret, "id", int(id))
	return int(id), ret
}

// GetComputeInstanceId returns the Compute Instance ID of a MIG instance.
func (d Device) GetComputeInstanceId() (int, Return) {
	var id C.uint
	ret := Return(C.w_compute_inst(d.handle, &id))
	trace("hgmlDeviceGetComputeInstanceId", ret, "id", int(id))
	return int(id), ret
}

// ValidateInforom validates device InfoROM integrity (ErrorCorruptedInforom when corrupted).
func (d Device) ValidateInforom() Return {
	ret := Return(C.w_validate_inforom(d.handle))
	trace("hgmlDeviceValidateInforom", ret)
	return ret
}
