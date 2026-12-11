// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
)

type TableRowStatus string

const (
	TableRowStatusUnfixed TableRowStatus = "UnFixed"
	TableRowStatusFixed   TableRowStatus = "Fixed"
)

type DmesgTableRowType string

const (
	DmesgTableRowTypePpuXid DmesgTableRowType = "PpuXid"
)

type DmesgTableRow struct {
	Timestamp       int64             `json:"timestamp"`
	Type            DmesgTableRowType `json:"type"`
	Id              string            `json:"id"`
	ErrorCode       string            `json:"errorCode"`
	Severity        string            `json:"severity"`
	StatusUpdatedAt int64             `json:"statusUpdatedAt"`
	QueryCount      int64             `json:"queryCount"`
	Status          TableRowStatus    `json:"status"`
	Message         string            `json:"message"`
	DevType         specs.DeviceType  `json:"devType"`
	DevId           specs.DeviceId    `json:"devId"`
	DevPciId        string            `json:"devPciId"`
	BootId          string            `json:"bootId"`
}

type DmesgTable struct {
	logger         logr.Logger
	Name           string
	db             *sql.DB
	expiredSeconds int64
	maxRows        int
	lock           *sync.Mutex
}

func NewDmesgTable(db *sql.DB, logger logr.Logger, name string, expiredSeconds int64, maxRows int) *DmesgTable {
	return &DmesgTable{
		logger:         logger,
		Name:           name,
		db:             db,
		expiredSeconds: expiredSeconds,
		maxRows:        maxRows,
		lock:           &sync.Mutex{},
	}
}

/*
type DmesgTableRow struct {
	Timestamp       int64          `json:"timestamp"`
	Type            string         `json:"type"`
	Id              string         `json:"id"`
	ErrorCode       string         `json:"errorCode"`
	Severity        string         `json:"severity"`
	StatusUpdatedAt int64          `json:"statusUpdatedAt"`
	QueryCount      int64          `json:"queryCount"`
	Status          TableRowStatus `json:"status"`
	Message         string         `json:"message"`
	DevType         DeviceType     `json:"devType"`
	DevId           string         `json:"devId"`
	DevPciId        string         `json:"devPciId"`
}

*/

func (d *DmesgTable) GetName() string {
	return d.Name

}

func (d *DmesgTable) Create() error {
	var table = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %v (
	    timestamp         INTEGER NOT NULL DEFAULT 0,
		boot_id           TEXT NOT NULL DEFAULT '',
	    dtype             TEXT NOT NULL DEFAULT '',
		err_code          TEXT NOT NULL DEFAULT '',
		severity          TEXT NOT NULL DEFAULT '',
		status_updated_at INTEGER NOT NULL DEFAULT 0,
		query_count       INTEGER NOT NULL DEFAULT 0,
		status            TEXT NOT NULL DEFAULT '',
		dev_type          TEXT NOT NULL DEFAULT '',
		dev_id            TEXT NOT NULL DEFAULT '',
		dev_pci_id        TEXT NOT NULL DEFAULT '',
		message           TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (dtype, dev_pci_id,err_code)
	)`, d.Name)
	_, err := d.db.Exec(table)
	if err != nil {
		return fmt.Errorf("failed to create table %s: %w", d.Name, err)
	}
	return nil
}

func (d *DmesgTable) Insert(db *sql.Tx, row *DmesgTableRow) error {
	d.lock.Lock()
	defer d.lock.Unlock()
	return d.insert(db, row)
}

func (d *DmesgTable) insert(db *sql.Tx, row *DmesgTableRow) error {
	sql := fmt.Sprintf(`
		INSERT INTO %v (
			timestamp,
			boot_id,
			dtype,
			err_code,
			severity,
			status_updated_at,
			query_count,
			status,
			dev_type,
			dev_id,
			dev_pci_id,
			message
		) VALUES (?,?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, d.Name)
	_, err := db.Exec(sql,
		row.Timestamp,
		row.BootId,
		row.Type,
		row.ErrorCode,
		row.Severity,
		row.StatusUpdatedAt,
		row.QueryCount,
		row.Status,
		row.DevType,
		row.DevId,
		row.DevPciId,
		row.Message,
	)
	return err
}

func (d *DmesgTable) update(db *sql.Tx, keys map[string]any, vals map[string]any) error {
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
		d.Name,
		strings.Join(colNames, ","),
		strings.Join(conditions, " AND "),
	)
	_, err := db.Exec(sql, values...)

	return err
}

func (d *DmesgTable) delete(db *sql.Tx, keys map[string]any) error {
	conditions := []string{}
	values := []any{}
	for key := range keys {
		conditions = append(conditions, fmt.Sprintf("%v = ?", key))
		values = append(values, keys[key])
	}
	sql := fmt.Sprintf(`DELETE FROM %v WHERE %v`, d.Name, strings.Join(conditions, " AND "))
	_, err := db.Exec(sql, values...)
	return err
}

func (d *DmesgTable) Query(db *sql.Tx, conditions map[string]any) ([]*DmesgTableRow, error) {
	d.lock.Lock()
	defer d.lock.Unlock()
	return d.query(db, conditions)
}

func (d *DmesgTable) query(db *sql.Tx, conditions map[string]any) ([]*DmesgTableRow, error) {
	results := []*DmesgTableRow{}
	err := SafeExecute(d.logger, func() error {
		cond := ""
		fields := []string{}
		vals := []any{}
		for key := range conditions {
			fields = append(fields, fmt.Sprintf("%v = ?", key))
			vals = append(vals, conditions[key])
		}
		if len(fields) != 0 {
			cond = fmt.Sprintf("WHERE %v", strings.Join(fields, " AND "))
		}
		sql := fmt.Sprintf(`
		SELECT 
		timestamp,
		boot_id,
		dtype,
		err_code,
		severity,
		status_updated_at,
		query_count,
		status,
		dev_type,
		dev_id,
		dev_pci_id,
		message FROM %v %v`, d.Name, cond)
		rows, err := db.Query(sql, vals...)
		if err != nil {
			return fmt.Errorf("failed to query all rows for table %v: %v", d.Name, err)
		}

		defer rows.Close()

		for rows.Next() {
			row := &DmesgTableRow{
				Timestamp:       0,
				BootId:          "",
				Type:            "",
				ErrorCode:       "",
				Severity:        "",
				StatusUpdatedAt: 0,
				QueryCount:      0,
				Status:          "",
				DevType:         "",
				DevId:           "",
				DevPciId:        "",
				Message:         "",
			}
			if err := rows.Scan(
				&row.Timestamp,
				&row.BootId,
				&row.Type,
				&row.ErrorCode,
				&row.Severity,
				&row.StatusUpdatedAt,
				&row.QueryCount,
				&row.Status,
				&row.DevType,
				&row.DevId,
				&row.DevPciId,
				&row.Message,
			); err != nil {
				return fmt.Errorf("failed to scan row: %v", err)
			}
			results = append(results, row)
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("failed to query all records: %v", err)
		}
		return nil
	})
	return results, err
}

func (d *DmesgTable) UpdateRows(db *sql.Tx, newRows []*DmesgTableRow) error {
	d.lock.Lock()
	defer d.lock.Unlock()
	var updateErr error
	for i := 0; i < 3; i++ {
		err := SafeExecute(d.logger, func() error {
			for _, newRow := range newRows {
				key := map[string]any{
					"dtype":      newRow.Type,
					"err_code":   newRow.ErrorCode,
					"dev_pci_id": newRow.DevPciId,
				}
				oldRows, err := d.query(db, key)
				if err != nil {
					d.logger.V(1).Info("Failed to query row", "key", key, "err", err)
					continue
				}

				if len(oldRows) == 0 {
					if err := d.insert(db, newRow); err != nil {
						d.logger.Error(err, "Failed to insert record", "row", newRow)
					} else {
						d.logger.V(5).Info("Inserted record", "row", newRow)
					}
					continue
				}

				sort.Slice(oldRows, func(i, j int) bool {
					return oldRows[i].Timestamp >= oldRows[j].Timestamp
				})

				// Only the newer xid information is kept
				if oldRows[0].Timestamp >= newRow.Timestamp {
					continue
				}

				vals := map[string]any{
					"timestamp":         newRow.Timestamp,
					"boot_id":           newRow.BootId,
					"dtype":             newRow.Type,
					"err_code":          newRow.ErrorCode,
					"severity":          newRow.Severity,
					"status_updated_at": newRow.StatusUpdatedAt,
					"query_count":       newRow.QueryCount,
					"message":           newRow.Message,
				}

				if newRow.Status != "" {
					vals["status"] = newRow.Status
				}

				if err := d.update(db, vals, key); err != nil {
					d.logger.Error(err, "Failed to update record", "row", newRow)
				} else {
					d.logger.V(5).Info("Updated record", "row", newRow)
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

// MarkResolved marks matching UnFixed records as Fixed (the manual-resolution entry point; see
// docs/designs/dmesg-resolve-socket-api.md）。
// errCode is required; empty dtype/devPciId are excluded from filtering. Returns the affected row count.
// buildCheckingItem skips rows that are not UnFixed, so after marking Fixed, the next check cycle
// The corresponding condition/event then subsides; when the same XID recurs, UpdateRows sets it back to UnFixed.
func (d *DmesgTable) MarkResolved(db *sql.Tx, dtype, errCode, devPciId string) (int64, error) {
	d.lock.Lock()
	defer d.lock.Unlock()

	conditions := []string{"err_code = ?", "status = ?"}
	values := []any{string(TableRowStatusFixed), time.Now().Unix(), errCode, string(TableRowStatusUnfixed)}
	if dtype != "" {
		conditions = append(conditions, "dtype = ?")
		values = append(values, dtype)
	}
	if devPciId != "" {
		conditions = append(conditions, "dev_pci_id = ?")
		values = append(values, devPciId)
	}

	sql := fmt.Sprintf(`UPDATE %v SET status = ?, status_updated_at = ? WHERE %v`,
		d.Name, strings.Join(conditions, " AND "))
	res, err := db.Exec(sql, values...)
	if err != nil {
		return 0, fmt.Errorf("failed to mark resolved in table %v: %w", d.Name, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (d *DmesgTable) GetRows(db *sql.Tx, now int64) ([]*DmesgTableRow, error) {
	d.lock.Lock()
	defer d.lock.Unlock()
	rows, err := d.query(db, nil)
	if err != nil {
		return nil, err
	}

	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Timestamp > rows[j].Timestamp
	})
	rowLimit := len(rows)
	if d.maxRows != 0 && len(rows) > d.maxRows {
		rowLimit = d.maxRows
	}
	results := []*DmesgTableRow{}
	for _, row := range rows[:rowLimit] {
		keys := map[string]any{
			"timestamp":  row.Timestamp,
			"dtype":      row.Type,
			"err_code":   row.ErrorCode,
			"dev_pci_id": row.DevPciId,
		}
		if row.Timestamp+d.expiredSeconds < now {
			if err := d.delete(db, keys); err != nil {
				d.logger.Error(err, "Failed to delete record", "row", row)
			} else {
				d.logger.V(5).Info("Deleted expired record", "row", row)
			}
			continue
		}

		//if row.Status == TableRowStatusUnfixed {
		results = append(results, row)
		//}
	}

	for _, row := range rows[rowLimit:] {
		keys := map[string]any{
			"timestamp":  row.Timestamp,
			"dtype":      row.Type,
			"err_code":   row.ErrorCode,
			"dev_pci_id": row.DevPciId,
		}
		if err := d.delete(db, keys); err != nil {
			d.logger.Error(err, "Failed to delete expired record", "row", row)
		}
	}

	return results, nil
}
