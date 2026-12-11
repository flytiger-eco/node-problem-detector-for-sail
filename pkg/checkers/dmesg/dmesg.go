// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/kmsgwatcher"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

type DmesgWatcher struct {
	db          *sql.DB
	bootId      string
	config      *kmsgwatcher.WatcherConfig
	watcher     kmsgwatcher.LogWatcher
	table       *dbpkg.DmesgTable
	logChan     <-chan *kmsgwatcher.Log
	logger      logr.Logger
	lock        *sync.Mutex
	parsers     []Record
	ctx         context.Context
	watcherArgs []string
	callback    func(bool)
}

func NewDmesgWatcher() *DmesgWatcher {
	return &DmesgWatcher{
		config:  &kmsgwatcher.WatcherConfig{},
		watcher: nil,
		lock:    &sync.Mutex{},
		parsers: []Record{
			NewPpuXidRecord(),
		},
		ctx: context.Background(),
	}
}

func (d *DmesgWatcher) AddCmdOptions(f *pflag.FlagSet) {
	f.StringVar(&d.config.Plugin, "log-watcher-name", "kmsg", "Specify the log watcher plugin name,value in [filelog, journald, kmsg]")
	f.StringVar(&d.config.LogPath, "log-watcher-path", "/dev/kmsg", "Specify the log watcher plugin log file path")
	f.StringSliceVar(&d.watcherArgs, "log-watcher-args", []string{}, "Specify the log watcher plugin args")
}

func (d *DmesgWatcher) Init(bootId string, db *sql.DB, table *dbpkg.DmesgTable, logger logr.Logger, callback func(bool)) error {
	d.lock.Lock()
	defer d.lock.Unlock()
	d.logger = logger
	d.bootId = bootId
	d.config.PluginConfig = parseArgs(d.watcherArgs)
	//d.watcher = kmsgwatcher.New(*d.config)
	//logChan, err := d.watcher.Watch()
	//if err != nil {
	//	return fmt.Errorf("failed to watch log: %v", err)
	//}

	//d.logChan = logChan
	d.callback = callback
	d.table = table
	d.db = db
	return nil
}

func (d *DmesgWatcher) initWatcher() error {
	if d.watcher != nil {
		d.watcher.Stop()
	}
	d.watcher = kmsgwatcher.New(*d.config)
	logChan, err := d.watcher.Watch()
	if err != nil {
		return fmt.Errorf("failed to watch log: %v", err)
	}
	d.logChan = logChan
	return nil
}

func (d *DmesgWatcher) Run() {
	for {
		if err := d.initWatcher(); err != nil {
			d.logger.Error(err, "failed to init watcher")
		} else if !d.run() {
			break
		}
		time.Sleep(3 * time.Minute)
	}
}

func (d *DmesgWatcher) run() bool {
	for {
		select {
		case <-d.ctx.Done():
			return false

		case logLine, ok := <-d.logChan:
			if !ok {
				d.logger.Info("dmesg log channel closed,try to create log watcher")
				return true
			}

			d.logger.V(8).Info("received dmesg log", "log", logLine)

			rows := []*dbpkg.DmesgTableRow{}
			for _, parser := range d.parsers {
				row, err := parser.Parse(d.logger, logLine)
				if err != nil {
					d.logger.Error(err, "failed to parse log", "log", logLine)
				}

				if row != nil {
					row.BootId = d.bootId
					rows = append(rows, row)
				}
			}

			if len(rows) > 0 {
				if err := d.Save(rows); err != nil {
					d.logger.Error(err, "failed to save rows", "rows", rows)
				} else {
					d.logger.V(6).Info("saved rows", "rows", rows)
				}
				d.callback(true)
			}
		}
	}

}

func (d *DmesgWatcher) Save(rows []*dbpkg.DmesgTableRow) error {
	d.lock.Lock()
	defer d.lock.Unlock()
	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction for storing dmesg: %v", err)
	}
	defer tx.Rollback() // ensure the transaction rolls back at function end unless explicitly committed

	if err := d.table.UpdateRows(tx, rows); err != nil {
		return fmt.Errorf("failed to update rows: %v", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %v", err)
	}

	return nil
}

func (d *DmesgWatcher) Close() {
	d.lock.Lock()
	defer d.lock.Unlock()
	if d.watcher == nil {
		return
	}
	d.ctx.Done()
	d.watcher.Stop()
	d.watcher = nil
}

func parseArgs(args []string) map[string]string {
	result := make(map[string]string)
	for _, arg := range args {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) == 0 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := ""
		if len(parts) >= 2 {
			value = strings.Join(parts[1:], "=")
		}
		result[key] = value
	}
	return result
}
