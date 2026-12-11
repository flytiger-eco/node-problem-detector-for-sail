// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

var CheckerName specs.CheckerName = "dmesg"

type DmesgCheckerArgs struct {
	db                     *dbpkg.DB
	dmesgTableName         string
	dmesgRowExpiredSeconds uint64
	dmesgTableMaxRows      uint64
	resetLogBySystemReboot bool
}

type DmesgChecker struct {
	handler         *framework.Handler
	logger          logr.Logger
	args            *DmesgCheckerArgs
	watcher         *DmesgWatcher
	table           *dbpkg.DmesgTable
	lock            *sync.Mutex
	getTableRowLock *sync.Mutex
	ctx             context.Context
	rows            []*dbpkg.DmesgTableRow
	bootId          string
}

func NewDmesgChecker() *DmesgChecker {
	return &DmesgChecker{
		args: &DmesgCheckerArgs{
			dmesgTableName: "dmesg_v1",
		},
		watcher:         NewDmesgWatcher(),
		lock:            &sync.Mutex{},
		getTableRowLock: &sync.Mutex{},
		ctx:             context.Background(),
	}
}

func (d *DmesgChecker) AddCmdOptions(f *pflag.FlagSet) {
	d.watcher.AddCmdOptions(f)
	f.Uint64Var(&d.args.dmesgRowExpiredSeconds, "log-expired-seconds", 1296000, "Specify the log message expired seconds")
	f.Uint64Var(&d.args.dmesgTableMaxRows, "table-max-rows", 1000, "Specify the table max rows")
	f.BoolVar(&d.args.resetLogBySystemReboot, "reset-log-by-system-reboot", true, "Specify whether to reset log by system reboot")
}

func (d *DmesgChecker) Init(handler *framework.Handler, logger logr.Logger) error {
	d.logger = logger
	d.handler = handler
	table := dbpkg.NewDmesgTable(
		handler.DB,
		logger,
		d.args.dmesgTableName,
		int64(d.args.dmesgRowExpiredSeconds),
		int(d.args.dmesgTableMaxRows),
	)

	bootId, err := utils.GetBootId()
	if err != nil {
		return fmt.Errorf("failed to get boot id: %v", err)
	}

	d.bootId = bootId

	if err := table.Create(); err != nil {
		return fmt.Errorf("failed to create table %v: %v", d.args.dmesgTableName, err)
	}

	d.table = table

	if err := d.watcher.Init(d.bootId, handler.DB, d.table, logger, func(b bool) { d.GetTableRows(b) }); err != nil {
		return fmt.Errorf("failed to init dmesg watcher: %v", err)
	}

	go d.watcher.Run()

	// Register the dmesg manual-resolution routes to the process-level unified admin server
	// (unix socket HTTP, started uniformly by cmd/main; see pkg/adminserver).
	NewResolveServer(logger.WithName("dmesg-resolve"), handler.DB, table, func() {
		if _, err := d.GetTableRows(true); err != nil {
			logger.Error(err, "dmesg resolve: failed to refresh table rows cache")
		}
	}).Register()
	return nil
}

func (d *DmesgChecker) Run(totalCheckingItems []*specs.CheckingItem, skippedCheckingItems []string, deviceList map[specs.DeviceType]*specs.DeviceList, acceptor *framework.Acceptor) *specs.Result {
	d.lock.Lock()
	defer d.lock.Unlock()
	d.logger.V(5).Info("start to check")
	rows, err := d.GetTableRows(false)
	if err != nil {
		return &specs.Result{
			State:   specs.Failed,
			Error:   err,
			Message: "failed to get dmesg table rows",
		}
	}

	d.logger.V(6).Info("dmesg rows from table", "rows", rows)

	if acceptor.CheckingItems == nil {
		acceptor.CheckingItems = &framework.CheckSummary{
			Failed:    []*specs.CheckingItem{},
			Skipped:   []*specs.CheckingItem{},
			Succeeded: []*specs.CheckingItem{},
		}
	}

	if acceptor.CheckingItems.Failed == nil {
		acceptor.CheckingItems.Failed = []*specs.CheckingItem{}
	}

	/*
		bootTime, err := utils.GetSystemBootTimestamp()
		if err != nil {
			return &specs.Result{
				State:   specs.Failed,
				Error:   err,
				Message: "failed to get system boot timestamp",
			}
		}

		d.logger.V(7).Info("get system boot time", "time", bootTime)
	*/

	for _, row := range rows {
		if d.args.resetLogBySystemReboot {
			if d.bootId != row.BootId {
				d.logger.V(5).Info("row boot id is not equal to system boot id,skip it", "bootid", row.BootId, "row", row)
				continue
			}
		}
		item := d.buildCheckingItem(row, totalCheckingItems, skippedCheckingItems, deviceList)
		if item != nil {
			acceptor.CheckingItems.Failed = append(acceptor.CheckingItems.Failed, item)
		}
	}

	return nil
}

func (d *DmesgChecker) Close() {
	d.watcher.Close()
}

func (d *DmesgChecker) GetTableRows(force bool) ([]*dbpkg.DmesgTableRow, error) {
	d.getTableRowLock.Lock()
	defer d.getTableRowLock.Unlock()
	if force || d.rows == nil {
		d.rows = nil
		rows, err := d.getTableRows()
		if err != nil {
			d.rows = nil
			return nil, err
		} else {
			d.logger.V(5).Info("get table rows from db", "rows", rows)
			d.rows = rows
		}
		return rows, nil
	}

	d.logger.V(5).Info("get table rows from cache", "rows", d.rows)

	if len(d.rows) == 0 {
		return []*dbpkg.DmesgTableRow{}, nil
	}

	return d.rows, nil
}

func (d *DmesgChecker) getTableRows() ([]*dbpkg.DmesgTableRow, error) {
	tx, err := d.handler.DB.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction for query table %v: %v", d.args.dmesgTableName, err)
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	rows, err := d.table.GetRows(tx, now)
	if err != nil {
		return nil, fmt.Errorf("failed to query table %v: %v", d.args.dmesgTableName, err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction for query table %v: %v", d.args.dmesgTableName, err)
	}

	return rows, nil
}

func (d *DmesgChecker) getMatchedDevice(row *dbpkg.DmesgTableRow, deviceList map[specs.DeviceType]*specs.DeviceList) *specs.Device {
	for devType, devices := range deviceList {

		if devType != row.DevType {
			continue
		}

		for _, device := range devices.Devices {
			if device.PciIsMatched(row.DevPciId) || strings.EqualFold(device.UUID, string(row.DevId)) {
				d.logger.V(6).Info("row is matched device", "row", row, "device", device)
				return device.DeepCopy()
			}
		}
	}
	d.logger.V(6).Info("row is not matched device", "row", row)
	return nil
}

func (d *DmesgChecker) buildCheckingItem(row *dbpkg.DmesgTableRow, total []*specs.CheckingItem, skipped []string, deviceList map[specs.DeviceType]*specs.DeviceList) *specs.CheckingItem {
	if row.Status != dbpkg.TableRowStatusUnfixed {
		return nil
	}

	skippedItems := map[string]bool{}
	for _, name := range skipped {
		skippedItems[name] = true
	}

	var item *specs.CheckingItem

	switch row.Type {
	case dbpkg.DmesgTableRowTypePpuXid:
		name := checking.PpuXidName(row.ErrorCode)
		if skippedItems[name] {
			return item
		}

		for _, checkingItem := range total {
			if checkingItem.Name == name {
				item = checkingItem.Clone()
				break
			}
		}
		if item == nil {
			item = checking.NewPpuXIDError(row.ErrorCode)
		}

		item.Status.State = specs.CheckingItemStateFailed

		var deviceIndexId string
		dev := d.getMatchedDevice(row, deviceList)
		if dev != nil {
			item.Status.AffectedDevices = []specs.AffectedDevice{
				{
					ID:   dev.Id,
					Type: dev.Type,
					UUID: dev.UUID,
					PCI:  dev.PCI.ToString(),
				},
			}
			deviceIndexId = string(dev.Id)
		} else if row.DevId != "" {
			item.Status.AffectedDevices = []specs.AffectedDevice{
				{
					ID:   specs.DeviceId(row.DevId),
					Type: row.DevType,
					PCI:  row.DevPciId,
				},
			}
		} else {
			item.Status.AffectedDevices = []specs.AffectedDevice{
				{
					ID:   specs.DeviceId(row.DevPciId),
					Type: row.DevType,
					PCI:  row.DevPciId,
				},
			}
		}

		item.Status.Message = row.Message
		item.Status.Data = map[string]any{
			"info": PpuXidData{
				Message: row.Message,
				PCI:     row.DevPciId,
				XID:     row.ErrorCode,
				PpuId:   string(row.DevId),
				Index:   deviceIndexId,
			},
		}

		item.Status.DetectedAt = uint64(row.Timestamp)
	}
	d.logger.V(6).Info("build checking item", "row", row, "item", item)
	return item
}

func (d *DmesgChecker) NormalizeCheckingItem(items []*specs.CheckingItem) []*specs.CheckingItem {
	newItems := []*specs.CheckingItem{}
	for _, item := range items {
		if item.Status.State != specs.CheckingItemStateFailed {
			newItems = append(newItems, item)
			continue
		}
		msg := []string{}
		switch item.Type {
		case checking.CheckingItemTypePpuXID:
			devIds := []string{}
			for _, dev := range item.Status.AffectedDevices {
				devIds = append(devIds, string(dev.ID))
			}
			sort.Slice(devIds, func(i, j int) bool {
				return devIds[i] < devIds[j]
			})
			msg = append(msg, fmt.Sprintf("PPUIds=%v", strings.Join(devIds, ",")))
			msg = append(msg, fmt.Sprintf("TS=%v", item.Status.DetectedAt))
			if item.Status.Data != nil && item.Status.Data["info"] != nil {
				i, ok := item.Status.Data["info"].(PpuXidData)
				if ok {
					msg = append(msg, fmt.Sprintf("Xid=%v", i.XID))
				}
			}
		default:
			// Other types: only TS is added
			msg = append(msg, fmt.Sprintf("TS=%v", item.Status.DetectedAt))
		}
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
		d.logger.V(8).Info("normalized checking item", "item", item)
		newItems = append(newItems, item.Clone())
	}

	return newItems
}

// PpuIds=1;TS=%d;Xid=100;MSG=example PPU XID condition message
