// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"database/sql"
	"fmt"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// For example /usr/lib64/libhgml.so.1.0.0

type DB struct {
	DB *sql.DB
}

func (d *DB) GetDevices() (map[specs.DeviceType]*specs.DeviceList, error) {
	return nil, nil
}

func Open(file string) (*sql.DB, error) {
	// no need to run separate PRAGMA commands
	// ref. https://www.sqlite.org/pragma.html#pragma_busy_timeout
	// ref. https://www.sqlite.org/pragma.html#pragma_journal_mode
	// ref. https://www.sqlite.org/pragma.html#pragma_synchronous
	conns := fmt.Sprintf("%s?_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL", file)
	db, err := sql.Open("sqlite3", conns)
	if err != nil {
		return nil, err
	}
	return db, nil
}
