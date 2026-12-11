// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"fmt"
	"sync"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

type DeviceManager struct {
	logger    logr.Logger
	db        *sql.DB
	table     *db.DeviceTable
	detectors []func() (*specs.DeviceList, error)
	lock      *sync.Mutex
}

func NewDeviceManager(logger logr.Logger, d *sql.DB, detectors []func() (*specs.DeviceList, error)) *DeviceManager {
	table := db.NewDeviceTable(logger, d)
	return &DeviceManager{
		logger:    logger,
		table:     table,
		db:        d,
		detectors: detectors,
		lock:      &sync.Mutex{},
	}
}

func (d *DeviceManager) GetDevices() (map[specs.DeviceType]*specs.DeviceList, error) {
	d.lock.Lock()
	defer d.lock.Unlock()
	return d.getDevices()
}

func (d *DeviceManager) getDevices() (map[specs.DeviceType]*specs.DeviceList, error) {
	devices := map[specs.DeviceType]*specs.DeviceList{}
	if d.db == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %v", err)
	}
	defer tx.Rollback() // ensure the transaction rolls back at function end unless explicitly committed
	rows, err := d.table.Query(tx)
	if err != nil {
		return nil, fmt.Errorf("failed to query all devices: %v", err)
	}

	for _, row := range rows {
		dev := row.Device
		if devices[row.Type] == nil {
			devices[row.Type] = &specs.DeviceList{
				Type:    dev.Type,
				Devices: []specs.Device{},
			}
		}
		devices[dev.Type].Devices = append(devices[dev.Type].Devices, dev)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %v", err)
	}
	return devices, nil
}

func (d *DeviceManager) Init() error {
	d.lock.Lock()
	defer d.lock.Unlock()
	if err := d.table.Create(); err != nil {
		return fmt.Errorf("failed to create device table: %v", err)
	}

	d.logger.Info("device table initialized")

	allDevices, err := d.getDevices()
	if err != nil {
		return fmt.Errorf("failed to get current all devices: %v", err)
	}

	d.logger.Info("current all devices in device table", "devices", allDevices)

	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction for device table: %v", err)
	}
	defer func() {
		err = tx.Rollback()
		if err != nil && err != sql.ErrTxDone {
			d.logger.Error(err, "failed to rollback transaction")
		}
	}()

	for _, detector := range d.detectors {
		deviceList, err := detector()
		if err != nil {
			d.logger.Error(err, "failed to detect devices")
			continue
		}
		for _, dev := range deviceList.Devices {
			if err := d.addOrUpdate(tx, dev, allDevices); err != nil {
				d.logger.Error(err, "failed to add or update devices")
				continue
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction for device table: %v", err)
	}

	return nil
}

func (d *DeviceManager) addOrUpdate(tx *sql.Tx, devices specs.Device, allDevices map[specs.DeviceType]*specs.DeviceList) error {
	var old *specs.Device
	oldDevices := allDevices[devices.Type]
	if oldDevices != nil {
		// Match the same card by UUID (stable physical identity) first: dev_id is corrected by hgml to the real index,
		// After a restart the detector still outputs minor as Id; Id can no longer serve as identity, otherwise it would be misjudged as a "device change".
		if devices.UUID != "" {
			for _, oldDev := range oldDevices.Devices {
				if oldDev.UUID == devices.UUID {
					old = oldDev.DeepCopy()
					break
				}
			}
		}
		// Fallback: match by Id or PCI (no UUID or card-replaced scenario)
		if old == nil {
			for _, oldDev := range oldDevices.Devices {
				if oldDev.Id == devices.Id || oldDev.PCI.PciIsMatched(devices.PCI.ToString()) {
					old = oldDev.DeepCopy()
					break
				}
			}
		}
	}

	if old == nil {
		return d.table.Insert(tx, &db.DeviceTableRow{Device: devices})
	}

	devices.Name = ""
	old.Name = ""
	devices.Attrs = nil
	old.Attrs = nil

	// Same physical card (same UUID): dev_id is maintained by hgml correction; the detector-output Id(minor) must not overwrite it;
	// Keep the corrected dev_id and ensure present devices have dev_skipped=0 (fixing historical mis-marking).
	// Use single-row in-place update, avoiding the (dev_type,dev_uuid) unique-constraint conflict of "mark old row skipped + insert new row".
	if devices.UUID != "" && old.UUID == devices.UUID {
		devices.Id = old.Id
		devices.Skipped = 0
		if devices.Equals(old) {
			return nil
		}
		return d.table.UpdateRows(tx, []*db.DeviceTableRow{{Device: devices}})
	}

	equals := devices.Equals(old)

	d.logger.V(1).Info("device already exists in device table", "equals", equals, "oldDevice", old, "newDevice", devices)

	if !equals {
		old.Skipped = 1
		rows := []*db.DeviceTableRow{
			{Device: *old},
			{Device: devices},
		}
		return d.table.UpdateRows(tx, rows)
	}

	return nil
}
