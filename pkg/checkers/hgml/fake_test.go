// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
)

// fakeLib is a fake libApi for tests: returns are configured via fields.
type fakeLib struct {
	initRet       hgml.Return
	count         int
	countRet      hgml.Return
	driverVersion string
	driverRet     hgml.Return
	dev           deviceApi
	devRet        hgml.Return
	initCalled    bool
}

func (f *fakeLib) Init() hgml.Return                                         { f.initCalled = true; return f.initRet }
func (f *fakeLib) Shutdown() hgml.Return                                     { return hgml.Success }
func (f *fakeLib) DeviceGetCount() (int, hgml.Return)                        { return f.count, f.countRet }
func (f *fakeLib) DeviceGetHandleByIndex(int) (deviceApi, hgml.Return)       { return f.dev, f.devRet }
func (f *fakeLib) DeviceGetHandleByPciBusId(string) (deviceApi, hgml.Return) { return f.dev, f.devRet }
func (f *fakeLib) SystemGetDriverVersion() (string, hgml.Return)             { return f.driverVersion, f.driverRet }

// fakeDevice is a fake deviceApi for tests.
type fakeDevice struct {
	valid       bool
	uuid        string
	uuidRet     hgml.Return
	name        string
	index       int
	temp        uint32
	tempRet     hgml.Return
	eccCur      hgml.EnableState
	eccPend     hgml.EnableState
	eccModeRet  hgml.Return
	totalEcc    map[[2]int]uint64 // [errType, eccType] -> count
	totalEccRet hgml.Return
	retiredPend hgml.EnableState
	retiredRet  hgml.Return
	remapCorr   int
	remapUnc    int
	remapPend   bool
	remapFail   bool
	remapRet    hgml.Return
	clkReasons  uint64
	clkRet      hgml.Return
	maxPcie     uint32
	maxPcieRet  hgml.Return
	currPcie    uint32
	currPcieRet hgml.Return
	fabric      hgml.GpuFabricInfoV
	fabricRet   hgml.Return
	icnStates   map[int]hgml.EnableState
	icnRet      hgml.Return
	fieldValues map[uint32]uint64
	fieldsRet   hgml.Return
	inforomRet  hgml.Return
}

func (d *fakeDevice) Valid() bool                    { return d.valid }
func (d *fakeDevice) GetIndex() (int, hgml.Return)   { return d.index, hgml.Success }
func (d *fakeDevice) GetUUID() (string, hgml.Return) { return d.uuid, d.uuidRet }
func (d *fakeDevice) GetName() (string, hgml.Return) { return d.name, hgml.Success }
func (d *fakeDevice) GetTemperature(hgml.TemperatureSensors) (uint32, hgml.Return) {
	return d.temp, d.tempRet
}
func (d *fakeDevice) GetEccMode() (hgml.EnableState, hgml.EnableState, hgml.Return) {
	return d.eccCur, d.eccPend, d.eccModeRet
}
func (d *fakeDevice) GetTotalEccErrors(t hgml.MemoryErrorType, e hgml.EccCounterType) (uint64, hgml.Return) {
	if d.totalEccRet != hgml.Success {
		return 0, d.totalEccRet
	}
	return d.totalEcc[[2]int{int(t), int(e)}], hgml.Success
}
func (d *fakeDevice) GetRetiredPagesPendingStatus() (hgml.EnableState, hgml.Return) {
	return d.retiredPend, d.retiredRet
}
func (d *fakeDevice) GetRemappedRows() (int, int, bool, bool, hgml.Return) {
	return d.remapCorr, d.remapUnc, d.remapPend, d.remapFail, d.remapRet
}
func (d *fakeDevice) GetCurrentClocksEventReasons() (uint64, hgml.Return) {
	return d.clkReasons, d.clkRet
}
func (d *fakeDevice) GetMaxPcieLinkWidth() (uint32, hgml.Return)  { return d.maxPcie, d.maxPcieRet }
func (d *fakeDevice) GetCurrPcieLinkWidth() (uint32, hgml.Return) { return d.currPcie, d.currPcieRet }
func (d *fakeDevice) GetGpuFabricInfoV() (hgml.GpuFabricInfoV, hgml.Return) {
	return d.fabric, d.fabricRet
}
func (d *fakeDevice) GetIcnLinkState(link int) (hgml.EnableState, hgml.Return) {
	if d.icnRet != hgml.Success {
		return 0, d.icnRet
	}
	s, ok := d.icnStates[link]
	if !ok {
		return 0, hgml.ErrorNotFound
	}
	return s, hgml.Success
}
func (d *fakeDevice) GetFieldValues(values []hgml.FieldValue) hgml.Return {
	if d.fieldsRet != hgml.Success {
		return d.fieldsRet
	}
	for i := range values {
		if v, ok := d.fieldValues[values[i].FieldId]; ok {
			values[i].Ret = uint32(hgml.Success)
			for j := 0; j < 8; j++ {
				values[i].Value[j] = byte(v >> (8 * j))
			}
		} else {
			values[i].Ret = uint32(hgml.ErrorNotFound)
		}
	}
	return hgml.Success
}
func (d *fakeDevice) ValidateInforom() hgml.Return { return d.inforomRet }
