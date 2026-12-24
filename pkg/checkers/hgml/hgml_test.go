// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
)

// newTestDevice builds a default-healthy fake device.
func newTestDevice() *fakeDevice {
	return &fakeDevice{
		valid:       true,
		uuid:        "PPU-test-uuid",
		name:        "PPU-X",
		temp:        40,
		tempRet:     hgml.Success,
		eccCur:      hgml.FeatureEnabled,
		eccPend:     hgml.FeatureEnabled,
		eccModeRet:  hgml.Success,
		totalEcc:    map[[2]int]uint64{},
		totalEccRet: hgml.Success,
		retiredRet:  hgml.Success,
		remapRet:    hgml.Success,
		clkRet:      hgml.Success,
		maxPcie:     16,
		maxPcieRet:  hgml.Success,
		currPcie:    16,
		currPcieRet: hgml.Success,
		fabric: hgml.GpuFabricInfoV{
			State:         hgml.GpuFabricStateCompleted,
			HealthSummary: hgml.GpuFabricHealthSummaryHealthy,
		},
		fabricRet: hgml.Success,
		icnStates: map[int]hgml.EnableState{0: hgml.FeatureEnabled, 1: hgml.FeatureEnabled},
	}
}

// newTestDeviceInfo builds a DeviceInfo wired to a fake device.
func newTestDeviceInfo(dev deviceApi) *DeviceInfo {
	pci := specs.NewPCI("0001:03:00")
	return &DeviceInfo{
		Index:  0,
		PCI:    *pci,
		UUID:   "PPU-test-uuid",
		logger: logr.Discard(),
		lib:    &fakeLib{dev: dev},
	}
}

// allRun allows every checking item.
func allRun(string) bool { return true }

func faultNames(d *DeviceInfo) []string {
	names := []string{}
	for _, r := range d.recordsFromFaults() {
		names = append(names, r.Name)
	}
	return names
}

func TestGetRecords_HealthyDevice(t *testing.T) {
	d := newTestDeviceInfo(newTestDevice())
	records := d.GetRecords(allRun)
	assert.Empty(t, records, "a healthy device must produce no fault records")
}

func TestGetRecords_HandleProbeErrorMapping(t *testing.T) {
	cases := []struct {
		name     string
		devRet   hgml.Return
		wantItem string
	}{
		{name: "unknown", devRet: hgml.ErrorUnknown, wantItem: checking.PpuDeviceAccessErr},
		{name: "insufficient-power", devRet: hgml.ErrorInsufficientPower, wantItem: checking.PpuPowerCableErr},
		{name: "lost", devRet: hgml.ErrorGpuIsLost, wantItem: checking.PpuDeviceLost},
		{name: "not-found", devRet: hgml.ErrorNotFound, wantItem: checking.PpuDeviceLost},
		{name: "reset-required", devRet: hgml.ErrorResetRequired, wantItem: checking.PpuResetRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDeviceInfo(nil)
			d.lib = &fakeLib{devRet: tc.devRet}
			records := d.GetRecords(allRun)
			assert.Len(t, records, 1)
			assert.Equal(t, tc.wantItem, records[0].Name)
		})
	}
}

func TestGetRecords_HandleProbeError_Skipped(t *testing.T) {
	// when the item is disabled, no record is produced even if the probe returns an error code
	d := newTestDeviceInfo(nil)
	d.lib = &fakeLib{devRet: hgml.ErrorGpuIsLost}
	records := d.GetRecords(func(string) bool { return false })
	assert.Empty(t, records)
}

func TestGetRecords_HandleProbeRecovers(t *testing.T) {
	// fault latched first, then recovered -> latch cleared
	d := newTestDeviceInfo(nil)
	d.lib = &fakeLib{devRet: hgml.ErrorGpuIsLost}
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuDeviceLost)

	d.lib = &fakeLib{dev: newTestDevice(), devRet: hgml.Success}
	records := d.GetRecords(allRun)
	assert.Empty(t, records, "the latch must be cleared after recovery")
}

func TestGetRecords_TemperatureHigh(t *testing.T) {
	dev := newTestDevice()
	dev.temp = 101
	d := newTestDeviceInfo(dev)
	d.tempThreshold = 100
	records := d.GetRecords(allRun)
	assert.Len(t, records, 1)
	assert.Equal(t, checking.PpuTempIsHigh, records[0].Name)
	assert.Equal(t, "100", records[0].Data["Threshold"])

	// recover
	dev.temp = 50
	records = d.GetRecords(allRun)
	assert.Empty(t, records)
}

func TestGetRecords_TemperatureDefaultThreshold(t *testing.T) {
	// tempThreshold=0 -> default 100; 99C does not alert
	dev := newTestDevice()
	dev.temp = 99
	d := newTestDeviceInfo(dev)
	d.tempThreshold = 0
	assert.Empty(t, d.GetRecords(allRun))

	// 101C alerts
	dev.temp = 101
	records := d.GetRecords(allRun)
	assert.Len(t, records, 1)
	assert.Equal(t, checking.PpuTempIsHigh, records[0].Name)
	assert.Equal(t, "100", records[0].Data["Threshold"])
}

func TestGetRecords_TemperatureQueryFailed_FailHold(t *testing.T) {
	// latch on high temperature first, then collection fails -> the latch holds (fail-hold)
	dev := newTestDevice()
	dev.temp = 120
	d := newTestDeviceInfo(dev)
	d.tempThreshold = 100
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuTempIsHigh)

	dev.tempRet = hgml.ErrorUnknown
	d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuTempIsHigh, "the latch holds across failed collection cycles")
}

func TestGetRecords_EccModeDisabled(t *testing.T) {
	dev := newTestDevice()
	dev.eccCur = hgml.FeatureDisabled
	d := newTestDeviceInfo(dev)
	d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuEccModeNotEnabled)

	dev.eccCur = hgml.FeatureEnabled
	assert.Empty(t, d.GetRecords(allRun))
}

func TestGetRecords_PendingRetiredPages(t *testing.T) {
	dev := newTestDevice()
	dev.retiredPend = hgml.FeatureEnabled
	d := newTestDeviceInfo(dev)
	d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuPendingRetiredPages)
}

func TestGetRecords_EccUncorrected(t *testing.T) {
	dev := newTestDevice()
	dev.totalEcc[[2]int{int(hgml.MemoryErrorTypeUncorrected), int(hgml.VolatileEcc)}] = 3
	d := newTestDeviceInfo(dev)
	d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuEccUncorrectedErr)
}

func TestGetRecords_RemappingRowsPending(t *testing.T) {
	dev := newTestDevice()
	dev.remapPend = true
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuRemappingRowsRequireReset)
	assert.NotContains(t, faultNames(d), checking.PpuRemappingRowsFailed)
}

func TestGetRecords_RemappingRowsFailed(t *testing.T) {
	dev := newTestDevice()
	dev.remapFail = true
	dev.remapUnc = 8
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuRemappingRowsFailed)
}

func TestGetRecords_PcieWidthDegraded(t *testing.T) {
	dev := newTestDevice()
	dev.currPcie = 8
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuPcieLinkWidthDegraded)

	dev.currPcie = 16
	assert.Empty(t, d.GetRecords(allRun))
}

func TestGetRecords_HWSlowdown(t *testing.T) {
	cases := []struct {
		reasons uint64
		want    string
	}{
		{hgml.ClocksReasonHwSlowdown, checking.PpuHWSlowdown},
		{hgml.ClocksReasonHwThermalSlowdown, checking.PpuHWThermalSlowdown},
		{hgml.ClocksReasonHwPowerBrakeSlowdown, checking.PpuHWPowerBrakeSlowdown},
	}
	for _, tc := range cases {
		dev := newTestDevice()
		dev.clkReasons = tc.reasons
		d := newTestDeviceInfo(dev)
		_ = d.GetRecords(allRun)
		assert.Contains(t, faultNames(d), tc.want)
	}
}

func TestGetRecords_FabricUnhealthy(t *testing.T) {
	dev := newTestDevice()
	dev.fabric.HealthSummary = hgml.GpuFabricHealthSummaryUnhealthy
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuFabricUnhealthy)
}

func TestGetRecords_FabricNotStarted(t *testing.T) {
	dev := newTestDevice()
	dev.fabric.State = hgml.GpuFabricStateInProgress
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuFabricUnhealthy)
}

func TestGetRecords_FabricNotSupported(t *testing.T) {
	dev := newTestDevice()
	dev.fabric.State = hgml.GpuFabricStateNotSupported
	d := newTestDeviceInfo(dev)
	assert.Empty(t, d.GetRecords(allRun))
}

func TestGetRecords_IcnLinkDown(t *testing.T) {
	dev := newTestDevice()
	dev.icnStates[1] = hgml.FeatureDisabled
	d := newTestDeviceInfo(dev)
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuIcnLinkStateErr)
}

func TestGetRecords_IcnAllLinksNotFound_ClearsLatch(t *testing.T) {
	// Latch on a down link first; then all per-link queries return NotFound (GetIcnLink
	// returns an empty list, succeeding overall) -> treated as "no down links" and the
	// latch is cleared (consistent with existing semantics).
	dev := newTestDevice()
	dev.icnStates[0] = hgml.FeatureDisabled
	d := newTestDeviceInfo(dev)
	d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuIcnLinkStateErr)

	dev.icnStates = map[int]hgml.EnableState{}
	d.GetRecords(allRun)
	assert.NotContains(t, faultNames(d), checking.PpuIcnLinkStateErr)
}

func TestGetRecords_SkippedItemLatchCleared(t *testing.T) {
	// after latching on high temperature, disabling the item clears the latch on Run
	dev := newTestDevice()
	dev.temp = 120
	d := newTestDeviceInfo(dev)
	d.tempThreshold = 100
	_ = d.GetRecords(allRun)
	assert.Contains(t, faultNames(d), checking.PpuTempIsHigh)

	// Instance.Run clears latches of disabled items (at the Instance layer); here we verify the DeviceInfo-level clearFault semantics
	d.clearFault(checking.PpuTempIsHigh)
	assert.Empty(t, d.recordsFromFaults())
}
