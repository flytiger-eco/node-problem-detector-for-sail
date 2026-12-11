// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// Package hgml implements PPU device health collection on top of the hgml management library.

package hgml

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

type DeviceInfo struct {
	logger  logr.Logger
	UUID    string    `json:"uuid"`
	Index   int       `json:"index"`
	PCI     specs.PCI `json:"pci"`
	Name    string    `json:"name"`
	IcnLink *IcnLink  `json:"icn_link"`
	ECCMode *ECCMode  `json:"ecc_mode"`
	// ECCErrors keeps only the aggregate/volatile totals (per-location details are not supported on PPU).
	ECCErrors    *ECCErrors    `json:"ecc_errors"`
	RemappedRows *RemappedRows `json:"remapped_rows"`
	lib          libApi        `json:"-"`
	// tempThreshold is the temperature alert threshold, injected by Instance.Run from the checking item
	// Args["threshold"] (default 100), and used by GetRecords at collection time.
	tempThreshold int
	// faults is the fault latch for all hgml checking items, keyed by item name.
	// Entries are written/removed only on cycles where shouldRun=true and collection succeeded;
	// scheduler-skipped cycles and failed cycles keep the previous value (fail-hold),
	// keeping detection state continuous and avoiding duplicate reports and Condition flapping.
	faults map[string]*faultEntry
}

// faultEntry records one fault decision for a checking item, held across scheduler cycles.
type faultEntry struct {
	// Data is the snapshot used to build the Record; refreshed when the cycle re-evaluates.
	Data map[string]string
	// DetectedAt is the first detection time, unchanged while the fault persists (keeps the event TS stable).
	DetectedAt uint64
}

// setFault creates or updates a fault latch: when present, only Data is updated and the first DetectedAt is kept.
func (d *DeviceInfo) setFault(name string, data map[string]string) {
	if d.faults == nil {
		d.faults = map[string]*faultEntry{}
	}
	if e, ok := d.faults[name]; ok {
		e.Data = data
		return
	}
	d.faults[name] = &faultEntry{
		Data:       data,
		DetectedAt: uint64(time.Now().Unix()),
	}
}

// clearFault removes a fault latch (called when a cycle confirms health).
func (d *DeviceInfo) clearFault(name string) {
	delete(d.faults, name)
}

// recordsFromFaults builds Records from the latches. DeviceIds are generated from the current d.Index
// (not a latch snapshot), so PpuIds stay correct after resolveDeviceIndex corrections.
func (d *DeviceInfo) recordsFromFaults() []*Record {
	records := []*Record{}
	for name, e := range d.faults {
		records = append(records, &Record{
			Name:       name,
			Data:       e.Data,
			DeviceIds:  []string{fmt.Sprintf("%v", d.Index)},
			DetectedAt: e.DetectedAt,
		})
	}
	return records
}

func (d *DeviceInfo) GetDeviceId() specs.DeviceId {
	return specs.DeviceId(fmt.Sprintf("%v", d.Index))
}

func (d *DeviceInfo) GetRecords(shouldRun func(string) bool) []*Record {
	records := []*Record{}

	// The handle probe call is kept (it is the basis of all later collection); only the
	// record production of the corresponding items is filtered by shouldRun (with the disabled check applied).
	dev, ret := d.lib.DeviceGetHandleByPciBusId(d.PCI.ToString())

	switch ret {
	case hgml.ErrorUnknown:
		d.logger.V(5).Info("failed to get device handle, unknown error", "index", d.Index)
		if shouldRun(checking.PpuDeviceAccessErr) {
			d.setFault(checking.PpuDeviceAccessErr, map[string]string{})
		}
	case hgml.ErrorInsufficientPower:
		d.logger.V(5).Info("device is insufficient power", "index", d.Index)
		if shouldRun(checking.PpuPowerCableErr) {
			d.setFault(checking.PpuPowerCableErr, map[string]string{})
		}
	case hgml.ErrorGpuIsLost, hgml.ErrorNotFound:
		if shouldRun(checking.PpuDeviceLost) {
			d.setFault(checking.PpuDeviceLost, map[string]string{})
		}
		d.logger.V(5).Info("device is lost", "index", d.Index)
	case hgml.ErrorResetRequired:
		d.logger.V(5).Info("device requires reset", "index", d.Index)
		if shouldRun(checking.PpuResetRequired) {
			d.setFault(checking.PpuResetRequired, map[string]string{})
		}
	}

	// Early-exit semantics preserved: the known probe error codes above stop any further collection
	// regardless of whether their items are disabled, so no further hgml calls are made against an
	// inaccessible device; other error codes keep the original continue path. High-frequency items are already in faults, and the early-exit path builds records uniformly from recordsFromFaults (all items included).
	switch ret {
	case hgml.ErrorUnknown, hgml.ErrorInsufficientPower,
		hgml.ErrorGpuIsLost, hgml.ErrorNotFound, hgml.ErrorResetRequired:
		return d.recordsFromFaults()
	}

	if dev == nil || !dev.Valid() {
		d.logger.V(3).Info("invalid device handle, skip collection", "index", d.Index)
		return d.recordsFromFaults()
	}

	// The handle probe succeeded (ret=Success): the device is healthy again, so clear the latches of the handle-probe items to avoid faults that never clear.
	// clearFault for temperature/throttle items is handled in their own collection logic.
	d.clearFault(checking.PpuDeviceLost)
	d.clearFault(checking.PpuPowerCableErr)
	d.clearFault(checking.PpuResetRequired)
	d.clearFault(checking.PpuDeviceAccessErr)

	if d.UUID == "" {
		uuid, ret := dev.GetUUID()
		if ret == hgml.Success {
			d.UUID = uuid
			d.logger.V(5).Info("get device uuid", "uuid", uuid, "index", d.Index)
		}
	}

	// Temperature collection: guarded by shouldRun (with the disabled check); when disabled the GetTemperature call is truly skipped.
	// The threshold is injected by Instance.Run from the checking item's Args["threshold"] into d.tempThreshold
	// (default 100); at collection time we simply compare tempCur > threshold -> setFault/clearFault,
	// instead of a framework-level Condition closure (which could not see the live tempCur while a latch is held across cycles).
	if shouldRun(checking.PpuTempIsHigh) {
		tempCur, ret := dev.GetTemperature(hgml.TemperatureGpu)
		if ret == hgml.Success {
			d.logger.V(6).Info("get device temperature", "tempCur", tempCur, "index", d.Index)
			threshold := uint32(d.tempThreshold)
			if threshold == 0 {
				threshold = 100
			}
			if tempCur > threshold {
				d.setFault(checking.PpuTempIsHigh, map[string]string{
					"Threshold": fmt.Sprintf("%v", threshold),
				})
			} else {
				d.clearFault(checking.PpuTempIsHigh)
			}
		}
	}

	// All remaining items share the faults latch:
	// latches are updated/removed only on cycles where shouldRun=true and collection succeeded;
	// skipped cycles and failed cycles keep the previous value (fail-hold) instead of unconditionally clearing the cache.
	// Items sharing one collection call are OR-gated: the call is skipped only when all are disabled;
	// disabling one only skips that item's latch write.
	if shouldRun(checking.PpuIcnLinkStateErr) {
		icnLink, err := GetIcnLink(d.UUID, dev, d.logger)
		if err != nil {
			d.logger.V(1).Info("failed to get icn link", "uuid", d.UUID, "err", err)
		} else {
			d.IcnLink = &icnLink
			d.logger.V(5).Info("get icn link", "uuid", d.UUID, "icnLink", icnLink)

			linkDown := []int{}
			for _, state := range icnLink.States {
				d.logger.V(6).Info("icn link state", "link", state.Link, "supported", state.Supported, "enabled", state.FeatureEnabled)
				if state.Supported && !state.FeatureEnabled {
					linkDown = append(linkDown, state.Link)
				}
			}
			if len(linkDown) > 0 {
				d.setFault(checking.PpuIcnLinkStateErr, map[string]string{
					"IcnLinkStateDown": fmt.Sprintf("%v", linkDown),
				})
			} else {
				d.clearFault(checking.PpuIcnLinkStateErr)
			}
		}
	}

	if shouldRun(checking.PpuEccModeNotEnabled) {
		var mode *ECCMode
		eccMode, err := GetECCModeEnabled(d.UUID, dev)
		if err != nil {
			d.logger.V(1).Info("failed to get ecc mode", "uuid", d.UUID, "err", err)
		} else {
			mode = &eccMode
			d.logger.V(5).Info("get ecc mode", "uuid", d.UUID, "eccMode", eccMode)
		}

		if mode != nil {
			d.ECCMode = mode
			if !mode.EnabledCurrent {
				d.setFault(checking.PpuEccModeNotEnabled, map[string]string{
					"EccModeCurrent": fmt.Sprintf("%v", mode.EnabledCurrent),
					"EccModePending": fmt.Sprintf("%v", mode.EnabledPending),
				})
			} else {
				d.clearFault(checking.PpuEccModeNotEnabled)
			}
		}
	}

	if shouldRun(checking.PpuPendingRetiredPages) || shouldRun(checking.PpuEccUncorrectedErr) {
		var errs *ECCErrors
		eccErrors, err := GetECCErrors(d.UUID, dev, d.logger)
		if err != nil {
			d.logger.V(1).Info("failed to get ecc errors", "uuid", d.UUID, "err", err)
		} else {
			errs = &eccErrors
			d.logger.V(5).Info("get ecc errors", "uuid", d.UUID, "eccErrors", eccErrors)
		}

		if errs != nil {
			d.ECCErrors = errs
			if shouldRun(checking.PpuPendingRetiredPages) {
				if errs.FoundPendingRetiredPages {
					d.setFault(checking.PpuPendingRetiredPages, map[string]string{
						"VolatileTotalUncorrected":  fmt.Sprintf("%v", errs.Volatile.Uncorrected),
						"AggregateTotalUncorrected": fmt.Sprintf("%v", errs.Aggregate.Uncorrected),
					})
				} else {
					d.clearFault(checking.PpuPendingRetiredPages)
				}
			}
			if shouldRun(checking.PpuEccUncorrectedErr) {
				if errs.Volatile.Uncorrected > 0 {
					d.setFault(checking.PpuEccUncorrectedErr, map[string]string{
						"VolatileTotalUncorrected":  fmt.Sprintf("%v", errs.Volatile.Uncorrected),
						"AggregateTotalUncorrected": fmt.Sprintf("%v", errs.Aggregate.Uncorrected),
						"FoundPendingRetiredPages":  fmt.Sprintf("%v", errs.FoundPendingRetiredPages),
					})
				} else {
					d.clearFault(checking.PpuEccUncorrectedErr)
				}
			}
		}
	}

	if shouldRun(checking.PpuRemappingRowsFailed) || shouldRun(checking.PpuRemappingRowsRequireReset) {
		var rr *RemappedRows
		remappedRows, err := GetRemappedRows(d.UUID, dev, d.logger)
		if err != nil {
			d.logger.V(1).Info("failed to get remapped rows", "uuid", d.UUID, "err", err)
		} else {
			rr = &remappedRows
			d.logger.V(5).Info("get remapped rows", "uuid", d.UUID, "remappedRows", remappedRows)
		}

		if rr != nil {
			d.RemappedRows = rr
			data := map[string]string{
				"RemappedDueToCorrectableErrors":   fmt.Sprintf("%v", rr.RemappedDueToCorrectableErrors),
				"RemappedDueToUncorrectableErrors": fmt.Sprintf("%v", rr.RemappedDueToUncorrectableErrors),
			}
			if shouldRun(checking.PpuRemappingRowsFailed) {
				if rr.RemappingFailed {
					d.setFault(checking.PpuRemappingRowsFailed, data)
				} else {
					d.clearFault(checking.PpuRemappingRowsFailed)
				}
			}
			if shouldRun(checking.PpuRemappingRowsRequireReset) {
				if rr.RequiresReset() {
					d.setFault(checking.PpuRemappingRowsRequireReset, data)
				} else {
					d.clearFault(checking.PpuRemappingRowsRequireReset)
				}
			}
		}
	}

	// PCIe link width check: compare only when both max and current are retrieved successfully
	if shouldRun(checking.PpuPcieLinkWidthDegraded) {
		maxLinkWidth, retMax := dev.GetMaxPcieLinkWidth()
		currLinkWidth, retCurr := dev.GetCurrPcieLinkWidth()
		if retMax == hgml.Success && retCurr == hgml.Success {
			d.logger.V(6).Info("pcie link width", "index", d.Index, "max", maxLinkWidth, "current", currLinkWidth)
			if currLinkWidth < maxLinkWidth {
				d.setFault(checking.PpuPcieLinkWidthDegraded, map[string]string{
					"MaxLinkWidth":     fmt.Sprintf("%vx", maxLinkWidth),
					"CurrentLinkWidth": fmt.Sprintf("%vx", currLinkWidth),
				})
			} else {
				d.clearFault(checking.PpuPcieLinkWidthDegraded)
			}
		}
	}

	// HW Slowdown check: the three slowdown items share one GetCurrentClocksEventReasons call:
	// the call is skipped only when all are disabled; disabling one skips only that item's record.
	if shouldRun(checking.PpuHWSlowdown) || shouldRun(checking.PpuHWThermalSlowdown) ||
		shouldRun(checking.PpuHWPowerBrakeSlowdown) {
		reasons, ret := dev.GetCurrentClocksEventReasons()
		if ret == hgml.Success {
			if shouldRun(checking.PpuHWSlowdown) {
				if reasons&hgml.ClocksReasonHwSlowdown != 0 {
					d.setFault(checking.PpuHWSlowdown, map[string]string{})
				} else {
					d.clearFault(checking.PpuHWSlowdown)
				}
			}
			if shouldRun(checking.PpuHWThermalSlowdown) {
				if reasons&hgml.ClocksReasonHwThermalSlowdown != 0 {
					d.setFault(checking.PpuHWThermalSlowdown, map[string]string{})
				} else {
					d.clearFault(checking.PpuHWThermalSlowdown)
				}
			}
			if shouldRun(checking.PpuHWPowerBrakeSlowdown) {
				if reasons&hgml.ClocksReasonHwPowerBrakeSlowdown != 0 {
					d.setFault(checking.PpuHWPowerBrakeSlowdown, map[string]string{})
				} else {
					d.clearFault(checking.PpuHWPowerBrakeSlowdown)
				}
			}
		}
	}

	// Fabric health check (PPU ICN fabric).
	if shouldRun(checking.PpuFabricUnhealthy) {
		fabricInfo, retFabric := dev.GetGpuFabricInfoV()
		if retFabric == hgml.Success {
			fabricState := fabricInfo.State
			healthMask := fabricInfo.HealthMask
			healthSummary := fabricInfo.HealthSummary

			// Parse the health-mask fields for detailed logging
			bandwidth := parseFabricHealthField(healthMask, fabricHealthShiftDegradedBw, fabricHealthWidthDegradedBw)
			routeRecovery := parseFabricHealthField(healthMask, fabricHealthShiftRouteRecovery, fabricHealthWidthRouteRecovery)
			routeUnhealthy := parseFabricHealthField(healthMask, fabricHealthShiftRouteUnhealthy, fabricHealthWidthRouteUnhealthy)
			accessTimeout := parseFabricHealthField(healthMask, fabricHealthShiftAccessTimeoutRecov, fabricHealthWidthAccessTimeoutRecov)
			incorrectConfig := parseFabricHealthField(healthMask, fabricHealthShiftIncorrectConfig, fabricHealthWidthIncorrectConfig)

			d.logger.V(2).Info("fabric info",
				"index", d.Index,
				"fabricState", fabricStateStr(fabricState),
				"fabricStatus", fabricInfo.Status,
				"healthSummary", fabricHealthSummaryStr(healthSummary),
				"healthMask", fmt.Sprintf("0x%x", healthMask),
				"bandwidth", fabricBandwidthStr(bandwidth),
				"routeRecoveryInProgress", fabricBoolFieldStr(routeRecovery),
				"routeUnhealthy", fabricBoolFieldStr(routeUnhealthy),
				"accessTimeoutRecovery", fabricBoolFieldStr(accessTimeout),
				"incorrectConfiguration", fabricIncorrectConfigStr(incorrectConfig),
				"cliqueId", fabricInfo.CliqueId,
			)

			unhealthy := false
			data := map[string]string{}

			switch fabricState {
			case hgml.GpuFabricStateNotSupported:
				// fabric is not supported on this device; skip

			case hgml.GpuFabricStateCompleted:
				// fabric probe completed; evaluate the health summary
				switch healthSummary {
				case hgml.GpuFabricHealthSummaryHealthy, hgml.GpuFabricHealthSummaryNotSupported:
					// healthy or not supported; no action

				case hgml.GpuFabricHealthSummaryUnhealthy:
					unhealthy = true
					data["FabricState"] = "Completed"
					data["HealthSummary"] = "Unhealthy"
					data["HealthMask"] = fmt.Sprintf("0x%x", healthMask)
					data["Bandwidth"] = fabricBandwidthStr(bandwidth)
					data["RouteRecoveryInProgress"] = fabricBoolFieldStr(routeRecovery)
					data["RouteUnhealthy"] = fabricBoolFieldStr(routeUnhealthy)
					data["AccessTimeoutRecovery"] = fabricBoolFieldStr(accessTimeout)
					data["IncorrectConfiguration"] = fabricIncorrectConfigStr(incorrectConfig)

				case hgml.GpuFabricHealthSummaryLimitedCapacity:
					// LIMITED_CAPACITY is not treated as unhealthy for now; not reported
					d.logger.V(2).Info("fabric health summary is LIMITED_CAPACITY, skipping", "index", d.Index)
				}

			case hgml.GpuFabricStateNotStarted, hgml.GpuFabricStateInProgress:
				// the device has not joined the fabric yet
				unhealthy = true
				data["FabricState"] = fabricStateStr(fabricState)
				data["FabricStatus"] = fmt.Sprintf("%v", fabricInfo.Status)
			}

			if unhealthy {
				d.setFault(checking.PpuFabricUnhealthy, data)
			} else {
				d.clearFault(checking.PpuFabricUnhealthy)
			}
		} else {
			// collection failed: fail-hold, keep the existing latch.
			d.logger.V(2).Info("fabric info query failed", "index", d.Index, "ret", retFabric)
		}
	}

	// All hgml item Records are built uniformly from the latches (including state continuity across scheduler-skipped cycles).
	records = append(records, d.recordsFromFaults()...)

	return records
}

type Instance struct {
	logger logr.Logger

	driverVersion string

	lib libApi

	// maps from index to device info
	// note: cannot assume that the key of the map is the index of the device ！！！
	devices   map[int]*DeviceInfo
	records   []*Record
	scheduler *framework.CheckItemScheduler
}

// GetDriverVersion reads the driver version (call after hgml init succeeded).
func (i *Instance) GetDriverVersion() (string, error) {
	if i.lib == nil {
		return "", fmt.Errorf("hgml is not initialized")
	}

	ver, ret := i.lib.SystemGetDriverVersion()
	if ret != hgml.Success {
		return "", fmt.Errorf("failed to get driver version: %v", hgml.ErrorString(ret))
	}
	return ver, nil
}

func NewInstance(initialDelay uint64) *Instance {
	sch := framework.NewCheckItemScheduler(initialDelay)
	sch.Register(checking.PpuHWSlowdown, framework.Schedule{Interval: 1})
	sch.Register(checking.PpuHWThermalSlowdown, framework.Schedule{Interval: 1})
	sch.Register(checking.PpuHWPowerBrakeSlowdown, framework.Schedule{Interval: 1})

	// medium-frequency items (3x)
	sch.Register(checking.PpuIcnLinkStateErr, framework.Schedule{InitialDelaySeconds: 300, Interval: 3})
	sch.Register(checking.PpuEccUncorrectedErr, framework.Schedule{Interval: 3})
	sch.Register(checking.PpuPendingRetiredPages, framework.Schedule{Interval: 3})
	// low-frequency items (5x)
	sch.Register(checking.PpuPcieLinkWidthDegraded, framework.Schedule{Interval: 5})
	sch.Register(checking.PpuEccModeNotEnabled, framework.Schedule{Interval: 5})
	sch.Register(checking.PpuRemappingRowsFailed, framework.Schedule{Interval: 5})
	sch.Register(checking.PpuRemappingRowsRequireReset, framework.Schedule{Interval: 5})
	sch.Register(checking.PpuFabricUnhealthy, framework.Schedule{InitialDelaySeconds: 300, Interval: 3})
	return &Instance{
		scheduler: sch,
	}
}

func (i *Instance) Init(logger logr.Logger, deviceList map[specs.DeviceType]*specs.DeviceList) error {
	i.logger = logger
	i.records = []*Record{}
	i.devices = make(map[int]*DeviceInfo)
	// tests may pre-set a fake implementation; otherwise the production one is used.
	lib := i.lib
	if lib == nil {
		lib = realLib{}
	}

	// Production path: InitHgmlLibs has already done the process-level init (single-instance semantics), so skip a duplicate Init;
	// test path (pre-set fake): lib.Init goes to the fake, verifying the Init call semantics.
	if !utils.HgmlInited() {
		if ret := lib.Init(); ret != hgml.Success {
			return fmt.Errorf("failed to init hgml: %v", hgml.ErrorString(ret))
		}
	}

	i.lib = lib

	// Take in PPU devices.
	for _, dl := range deviceList {
		if dl == nil {
			continue
		}
		if dl.Type != specs.DeviceTypePPU {
			continue
		}
		for _, dev := range dl.Devices {
			devIndex, err := strconv.Atoi(string(dev.Id))
			if err != nil {
				logger.Error(err, "failed to parse devId", "devId", dev.Id)
				continue
			}
			i.devices[devIndex] = &DeviceInfo{
				PCI:    dev.PCI,
				Index:  devIndex,
				UUID:   dev.UUID,
				logger: i.logger,
				lib:    lib,
			}
		}
	}

	return nil
}

// Run performs one hgml collection round. skippedCheckingItems are items disabled by
// config (enabled=false or --SkipCheckingItem): disabled items truly skip their collection calls instead of being filtered only at the reporting layer.
func (i *Instance) Run(items []*specs.CheckingItem, skippedCheckingItems []string, deviceList map[specs.DeviceType]*specs.DeviceList, acceptor *framework.Acceptor) error {
	if i.lib == nil {
		return nil
	}

	skipped := map[string]bool{}
	for _, name := range skippedCheckingItems {
		skipped[name] = true
	}

	data := DeviceData{}
	records := []*Record{}
	ver, ret := i.lib.SystemGetDriverVersion()
	if ret != hgml.Success {
		err := fmt.Errorf("%v", hgml.ErrorString(ret))
		i.logger.V(1).Info("failed to get driver version", "err", err)
	} else {
		data.DriverVersion = ver
		i.driverVersion = ver
	}

	// Advance the scheduler tick; used for shouldRun decisions
	i.scheduler.Tick()

	// Check whether hgml reports fewer devices than deviceList contains
	hgmlCount, retCount := i.lib.DeviceGetCount()
	if retCount == hgml.Success {
		expectedCount := 0
		for _, dl := range deviceList {
			if dl == nil {
				continue
			}
			if dl.Type == specs.DeviceTypePPU {
				expectedCount += len(dl.Devices)
			}
		}
		if expectedCount > 0 && hgmlCount < expectedCount && !skipped[checking.PpuDeviceLost] {
			i.logger.V(1).Info("hgml device count mismatch, possible device lost",
				"expected", expectedCount, "hgmlCount", hgmlCount)
			// A system-level check cannot tell exactly which device is lost, so DeviceIds is left empty;
			// the exact lost device is identified per-device by GetRecords.
			records = append(records, &Record{
				Data: map[string]string{
					"ExpectedCount": fmt.Sprintf("%d", expectedCount),
					"HgmlCount":     fmt.Sprintf("%d", hgmlCount),
				},
				Name: checking.PpuDeviceLost,
			})
		}
	}

	// shouldRun = scheduled AND not disabled: disabled items are truly skipped at the collection layer.
	shouldRun := func(name string) bool {
		return !skipped[name] && i.scheduler.ShouldRun(name)
	}

	// Extract the temperature alert threshold from the checking items and inject it into every DeviceInfo.
	// The threshold comes from item.Args (overridable via the ConfigMap), default 100.
	tempThreshold := 100
	for _, item := range items {
		if item.Name == checking.PpuTempIsHigh && item.Args != nil {
			if v, ok := item.Args["threshold"]; ok {
				if t, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					tempThreshold = t
				}
			}
		}
	}

	for _, dev := range i.devices {
		dev.tempThreshold = tempThreshold
		// Latches of disabled items are cleared immediately so recordsFromFaults stops reporting disabled faults.
		for name := range dev.faults {
			if skipped[name] {
				dev.clearFault(name)
			}
		}
		devRecords := dev.GetRecords(shouldRun)
		// Annotate the stable physical identity used to fill AffectedDevice.UUID/PCI and for per-UUID isolation.
		for _, r := range devRecords {
			if r.DevUUID == "" {
				r.DevUUID = dev.UUID
			}
			if r.DevPCI == "" {
				r.DevPCI = dev.PCI.ToString()
			}
		}
		i.logger.V(5).Info("found records", "device", dev.Index, "records", devRecords)
		records = append(records, devRecords...)
	}

	for _, r := range records {
		// Backstop: even if a disabled item produced a record, it is not reported.
		if skipped[r.Name] {
			continue
		}
		for _, item := range items {
			if item.Disabled {
				continue
			}
			if r.IsMatched(item) {
				if r.Condition != nil && !r.Condition(r, item.Args) {
					continue
				}
				cpy := item.Clone()
				r.Setup(cpy)
				if acceptor.CheckingItems == nil {
					acceptor.CheckingItems = &framework.CheckSummary{
						Succeeded: []*specs.CheckingItem{},
						Failed:    []*specs.CheckingItem{},
						Skipped:   []*specs.CheckingItem{},
					}
				}
				if acceptor.CheckingItems.Failed == nil {
					acceptor.CheckingItems.Failed = []*specs.CheckingItem{}
				}
				acceptor.CheckingItems.Failed = append(acceptor.CheckingItems.Failed, cpy)
			}
		}

	}

	return nil
}

// DeviceData is device-level shared data for a collection round.
type DeviceData struct {
	DriverVersion string `json:"driver_version"`
}
