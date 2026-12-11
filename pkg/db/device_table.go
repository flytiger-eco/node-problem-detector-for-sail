// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

type DeviceTable struct {
	db     *sql.DB
	logger logr.Logger
	name   string
}

func NewDeviceTable(logger logr.Logger, db *sql.DB) *DeviceTable {
	return &DeviceTable{
		db:     db,
		logger: logger,
		name:   "device_v3",
	}
}

type DeviceTableRow struct {
	specs.Device
}

func (d *DeviceTable) GetName() string {
	return d.name
}

func (d *DeviceTable) Create() error {
	sql := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %v (
			dev_type TEXT NOT NULL DEFAULT '',
			dev_id TEXT NOT NULL DEFAULT '',
			dev_uuid TEXT NOT NULL DEFAULT '',
			dev_serial TEXT NOT NULL DEFAULT '',
			dev_minor TEXT NOT NULL DEFAULT '',
			pci TEXT NOT NULL DEFAULT '',
			dev_skipped INTEGER DEFAULT 0,
			PRIMARY KEY (dev_type, dev_uuid)
		)`, d.name)
	_, err := d.db.Exec(sql)
	if err != nil {
		return fmt.Errorf("failed to create table %s: %w", d.name, err)
	}
	return nil
}

func (d *DeviceTable) Insert(db *sql.Tx, row *DeviceTableRow) error {
	sql := fmt.Sprintf(`
		INSERT INTO %v (
			dev_type,
			dev_id,
			dev_uuid,
			dev_serial,
			dev_minor,
			pci,
			dev_skipped
		) VALUES (?, ?, ?, ?, ?, ?, ?)`, d.name)
	_, err := db.Exec(sql, row.Type, row.Id, row.UUID, row.SerialNumber, row.Minor, row.PCI.ToString(), row.Skipped)
	if err != nil {
		return fmt.Errorf("failed to insert row: %v", err)
	}
	return nil
}

// Upsert inserts a device row or refreshes its mutable fields when the
// (dev_type, dev_uuid) identity already exists.  Checkers that maintain a
// stable historical identity should use this instead of marking an old row
// skipped and inserting another row.
func (d *DeviceTable) Upsert(db *sql.Tx, row *DeviceTableRow) error {
	if row == nil {
		return fmt.Errorf("cannot upsert a nil device row")
	}
	sql := fmt.Sprintf(`
		INSERT INTO %v (
			dev_type,
			dev_id,
			dev_uuid,
			dev_serial,
			dev_minor,
			pci,
			dev_skipped
		) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (dev_type, dev_uuid) DO UPDATE SET
			dev_id = excluded.dev_id,
			dev_serial = excluded.dev_serial,
			dev_minor = excluded.dev_minor,
			pci = excluded.pci,
			dev_skipped = excluded.dev_skipped`, d.name)
	_, err := db.Exec(sql, row.Type, row.Id, row.UUID, row.SerialNumber, row.Minor, row.PCI.ToString(), row.Skipped)
	if err != nil {
		return fmt.Errorf("failed to upsert row: %v", err)
	}
	return nil
}

func (d *DeviceTable) Query(db *sql.Tx) ([]*DeviceTableRow, error) {
	devices := []*DeviceTableRow{}
	err := SafeExecute(d.logger, func() error {
		sql := fmt.Sprintf(`
		SELECT
			dev_type,
			dev_id,
			dev_uuid,
			dev_serial,
			dev_minor,
			pci,
			dev_skipped
		FROM %v`, d.name)
		rows, err := db.Query(sql)
		if err != nil {
			return fmt.Errorf("failed to query table %s: %v", d.name, err)
		}

		defer rows.Close()

		for rows.Next() {
			pci := ""
			device := specs.Device{
				Type:         specs.DeviceType(""),
				Id:           "",
				UUID:         "",
				SerialNumber: "",
				Minor:        "",
				Skipped:      0,
				Name:         "",
				PCI:          specs.PCI{},
				Attrs:        map[string]string{},
			}

			if err := rows.Scan(
				&device.Type,
				&device.Id,
				&device.UUID,
				&device.SerialNumber,
				&device.Minor,
				&pci,
				&device.Skipped,
			); err != nil {
				return fmt.Errorf("failed to scan row: %v", err)
			}
			device.ParsePCI(pci)
			devices = append(devices, &DeviceTableRow{
				Device: device,
			})
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("failed to query all records: %v", err)
		}
		return nil
	})

	return devices, err
}

func (d *DeviceTable) UpdateRows(db *sql.Tx, newRows []*DeviceTableRow) error {
	var updateErr error
	for i := 0; i < 3; i++ {
		err := SafeExecute(d.logger, func() error {
			for _, row := range newRows {
				keys := map[string]any{}
				conditions := map[string]any{}
				if row.Type != "" {
					keys["dev_type"] = row.Type
					conditions["dev_type"] = row.Type
				}
				if row.Id != "" {
					keys["dev_id"] = row.Id
					conditions["dev_id"] = row.Id
				}
				if row.UUID != "" {
					keys["dev_uuid"] = row.UUID
				}
				if row.SerialNumber != "" {
					keys["dev_serial"] = row.SerialNumber
				}
				if row.Minor != "" {
					keys["dev_minor"] = row.Minor
				}

				if row.PCI.ToString() != "" {
					pci := row.PCI.ToString()
					keys["pci"] = pci
				}

				// Always write dev_skipped so it can reset from 1 to 0 (otherwise a present device wrongly marked cannot recover).
				keys["dev_skipped"] = row.Skipped
				if err := d.update(db, keys, conditions); err != nil {
					return fmt.Errorf("failed to update row: %v", err)
				}
			}
			return nil
		})
		if err == nil {
			return nil
		} else {
			updateErr = err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return updateErr
}

func (d *DeviceTable) update(db *sql.Tx, keys map[string]any, vals map[string]any) error {
	if len(keys) == 0 || len(vals) == 0 {
		return nil
	}
	colNames := []string{}
	conditions := []string{}
	values := []any{}

	for key := range keys {
		colNames = append(colNames, fmt.Sprintf("%v = ?", key))
		values = append(values, keys[key])
	}

	for val := range vals {
		conditions = append(conditions, fmt.Sprintf("%v = ?", val))
		values = append(values, vals[val])
	}

	sql := fmt.Sprintf(`
		UPDATE %v SET %v
		WHERE %v`,
		d.name,
		strings.Join(colNames, ","),
		strings.Join(conditions, " AND "),
	)
	_, err := db.Exec(sql, values...)

	return err
}

// UpdateDeviceId corrects dev_id to the new value by primary key (dev_type, dev_uuid).
// Used by the hgml checker to write the management library enumeration index back to the device table (dev_id itself changes,
// so dev_id cannot be used as the condition; dev_type+dev_uuid must be used for locating).
func (d *DeviceTable) UpdateDeviceId(db *sql.Tx, devType specs.DeviceType, uuid, newId string) error {
	if uuid == "" {
		return fmt.Errorf("empty uuid for UpdateDeviceId")
	}
	sql := fmt.Sprintf(`UPDATE %v SET dev_id = ? WHERE dev_type = ? AND dev_uuid = ?`, d.name)
	_, err := db.Exec(sql, newId, string(devType), uuid)
	if err != nil {
		return fmt.Errorf("failed to update dev_id by uuid: %v", err)
	}
	return nil
}

func (d *DeviceTable) Delete(db *sql.Tx, conditions map[string]any) error {
	// Build the WHERE clause
	whereClauses := make([]string, 0, len(conditions))
	args := make([]any, 0, len(conditions))

	// Handle conditional parameters
	for col, val := range conditions {
		whereClauses = append(whereClauses, fmt.Sprintf("%s = ?", col))
		args = append(args, val)
	}

	// Build the SQL statement
	sqlStmt := fmt.Sprintf("DELETE FROM %s", d.name)
	if len(whereClauses) > 0 {
		sqlStmt += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Execute the delete operation
	_, err := db.Exec(sqlStmt, args...)
	if err != nil {
		return fmt.Errorf("failed to delete from %s: %v", d.name, err)
	}
	return nil
}
