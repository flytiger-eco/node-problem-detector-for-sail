// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

var CheckerName specs.CheckerName = "hgml"

type HgmlChecker struct {
	libPaths     []string
	handler      *framework.Handler
	logger       logr.Logger
	lock         *sync.Mutex
	ctx          context.Context
	inst         *Instance
	hgmlInited   bool
	initialDelay uint64 // ticks to wait before the first detection
	// indexResolved marks whether the hgml UUID→index resolution has been written back
	// to device_v3. once-guard: never runs again after success; retried each cycle otherwise.
	indexResolved bool
}

func NewHgmlChecker() *HgmlChecker {
	return &HgmlChecker{
		lock: &sync.Mutex{},
		ctx:  context.Background(),
	}
}

func (d *HgmlChecker) AddCmdOptions(f *pflag.FlagSet) {
	f.StringSliceVar(&d.libPaths, "lib-path", []string{"/usr/lib64", "/usr/lib"}, "Specify the hgml library paths")
	f.Uint64Var(&d.initialDelay, "initial-delay-seconds", 0, "Seconds to delay before first detection execution")
}

func (d *HgmlChecker) Init(handler *framework.Handler, logger logr.Logger) error {
	d.logger = logger
	d.handler = handler
	return nil
}

func (d *HgmlChecker) Run(totalCheckingItems []*specs.CheckingItem, skippedCheckingItems []string, deviceList map[specs.DeviceType]*specs.DeviceList, acceptor *framework.Acceptor) *specs.Result {
	d.lock.Lock()
	defer d.lock.Unlock()
	d.logger.V(5).Info("run hgml checker")

	if !d.hgmlInited {
		if err := utils.InitHgmlLibs(d.logger, d.libPaths); err != nil {
			return &specs.Result{
				State:   specs.Failed,
				Error:   err,
				Message: "failed to init hgml libs",
			}
		}
		d.hgmlInited = true
	}

	if d.inst == nil {
		inst := NewInstance(d.initialDelay)
		if err := inst.Init(d.logger, deviceList); err != nil {
			return &specs.Result{
				State:   specs.Failed,
				Error:   err,
				Message: "failed to init hgml instance",
			}
		} else {
			d.inst = inst
		}
	}

	if err := d.inst.Run(totalCheckingItems, skippedCheckingItems, deviceList, acceptor); err != nil {
		return &specs.Result{
			State:   specs.Failed,
			Error:   err,
			Message: "failed to run hgml instance",
		}
	}

	// hgml is healthy right now: best-effort correction of dev_id in the device table
	// using the UUID→index map from the hgml enumeration.
	// once-guard: never runs again after a successful write-back; any failure affects
	// neither this checker nor overall availability.
	d.resolveDeviceIndex(deviceList)

	return nil
}

// Close does not call hgmlShutdown: Shutdown→dlclose is never allowed at runtime or
// on exit, to avoid use-after-free against in-flight cgo calls; process teardown is
// reclaimed by the kernel.
func (d *HgmlChecker) Close() {
}

// resolveDeviceIndex builds a UUID→index map from the hgml enumeration and corrects
// dev_id in the device table to the real hgml enumeration index (the numbering used
// by ppu-smi and the device plugin).
//
// Design notes (availability first):
//   - best-effort: any failure in DeviceGetCount / DeviceGetHandleByIndex / GetUUID
//     aborts the round without returning an error and without affecting the hgml checker
//     or other checkers; dev_id keeps the Minor baseline from discovery.
//   - once-guard: d.indexResolved is set only after a successful write-back; otherwise
//     retried next cycle so the correction lands once hgml recovers. After success it
//     never runs again, avoiding per-cycle backfill.
func (d *HgmlChecker) resolveDeviceIndex(deviceList map[specs.DeviceType]*specs.DeviceList) {
	if d.indexResolved {
		return
	}
	if d.handler == nil || d.handler.DB == nil || d.inst == nil || d.inst.lib == nil {
		return
	}

	// 1. Enumerate hgml devices and build the uuid -> index map
	count, ret := d.inst.lib.DeviceGetCount()
	if ret != hgml.Success || count <= 0 {
		d.logger.V(3).Info("skip device index resolution: device count unavailable", "ret", hgml.ErrorString(ret))
		return
	}
	uuidToIndex := map[string]int{}
	for i := 0; i < count; i++ {
		dev, r := d.inst.lib.DeviceGetHandleByIndex(i)
		if r != hgml.Success || dev == nil {
			d.logger.V(3).Info("skip device index resolution: get handle failed", "index", i)
			return
		}
		uuid, r := dev.GetUUID()
		if r != hgml.Success || uuid == "" {
			d.logger.V(3).Info("skip device index resolution: get uuid failed", "index", i)
			return
		}
		uuidToIndex[uuid] = i
	}

	// 2. Update the Index of each device in the hgml in-memory instance.
	// The Instance is initialized only once and DeviceInfo.Index comes from the startup
	// snapshot (possibly the minor); without this correction the DeviceIds reported by
	// hgml itself would stay minors instead of the real hgml index.
	for _, di := range d.inst.devices {
		if di == nil || di.UUID == "" {
			continue
		}
		if idx, ok := uuidToIndex[di.UUID]; ok {
			di.Index = idx
		}
	}

	// 3. Write back the device table: correct dev_id to the hgml index by uuid
	table := dbpkg.NewDeviceTable(d.logger, d.handler.DB)
	tx, err := d.handler.DB.Begin()
	if err != nil {
		d.logger.Error(err, "device index resolution: begin tx failed")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	updated := 0
	for _, dl := range deviceList {
		if dl == nil {
			continue
		}
		if dl.Type != specs.DeviceTypePPU {
			continue
		}
		for _, dev := range dl.Devices {
			if dev.UUID == "" {
				continue
			}
			idx, ok := uuidToIndex[dev.UUID]
			if !ok {
				continue
			}
			newId := fmt.Sprintf("%d", idx)
			if string(dev.Id) == newId {
				continue // already consistent; nothing to update
			}
			if err := table.UpdateDeviceId(tx, dl.Type, dev.UUID, newId); err != nil {
				d.logger.Error(err, "device index resolution: update dev_id failed, will retry next cycle", "uuid", dev.UUID)
				return // roll back and retry next cycle
			}
			updated++
		}
	}

	if err := tx.Commit(); err != nil {
		d.logger.Error(err, "device index resolution: commit failed, will retry next cycle")
		return
	}
	committed = true
	d.indexResolved = true
	// Notify the Manager: the device table changed, so reload the device cache once on the next round (avoiding a per-cycle refresh).
	if d.handler != nil && d.handler.DevicesDirty != nil {
		d.handler.DevicesDirty.Store(true)
	}
	d.logger.Info("device index resolved by hgml and written back to device table",
		"updatedRows", updated, "hgmlDeviceCount", count)
}

func (d *HgmlChecker) NormalizeCheckingItem(items []*specs.CheckingItem) []*specs.CheckingItem {
	newItems := []*specs.CheckingItem{}
	for _, item := range items {
		if item.Status.State != specs.CheckingItemStateFailed {
			newItems = append(newItems, item)
			continue
		}
		msg := []string{}
		devIds := []string{}
		for _, dev := range item.Status.AffectedDevices {
			devIds = append(devIds, string(dev.ID))
		}
		sort.Slice(devIds, func(i, j int) bool {
			return devIds[i] < devIds[j]
		})
		if len(devIds) != 0 {
			msg = append(msg, fmt.Sprintf("PpuIds=%v", strings.Join(devIds, ",")))
		}

		msg = append(msg, fmt.Sprintf("TS=%v", item.Status.DetectedAt))

		if item.Status.Data != nil {
			data := map[string]map[string]string{}
			if err := item.Status.UnmarshalData(&data); err != nil {
				d.logger.Error(err, "failed to unmarshal item status data")
			} else {
				i, ok := data["info"]
				if ok {
					for key, val := range i {
						msg = append(msg, fmt.Sprintf("%v=%v", key, val))
					}
				}
			}
		}
		d.logger.V(4).Info("normalize item notification message", "item.Name", item.Name, "msg", msg)
		events := []specs.EventRule{}
		for _, eventRule := range item.SuggestedActions.Notification.Events.Rules {
			if eventRule.Reason == item.Name {
				eventRule.Message = strings.ReplaceAll(eventRule.Message, "=", ":")
				eventRule.Message = fmt.Sprintf("%v;MSG=%v", strings.Join(msg, ";"), eventRule.Message)
			}
			events = append(events, eventRule)
		}
		item.SuggestedActions.Notification.Events.Rules = events
		conditions := []specs.ConditionRule{}
		for _, conditionRule := range item.SuggestedActions.Notification.Conditions.Rules {
			if conditionRule.Type == item.Name {
				conditionRule.Message = strings.ReplaceAll(conditionRule.Message, "=", ":")
				conditionRule.Message = fmt.Sprintf("%v;MSG=%v", strings.Join(msg, ";"), conditionRule.Message)
			}
			conditions = append(conditions, conditionRule)
		}
		item.SuggestedActions.Notification.Conditions.Rules = conditions
		newItems = append(newItems, item.Clone())
	}

	return newItems
}
