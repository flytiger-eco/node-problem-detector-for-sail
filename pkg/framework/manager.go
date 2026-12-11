// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/fsnotify/fsnotify"
	"github.com/go-logr/logr"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type Ticker struct {
	Internal uint64
	Current  uint64
	Last     map[specs.CheckerName]uint64
	lock     *sync.Mutex
}

func NewTicker(internal uint64) *Ticker {
	return &Ticker{
		Internal: internal,
		Current:  0,
		Last:     map[specs.CheckerName]uint64{},
		lock:     &sync.Mutex{},
	}
}

// ShouldTick determines whether the specified checker should fire on the current tick
// interval: the actual trigger interval (in base time units, e.g. 5)
// Return value: whether it should fire
func (t *Ticker) ShouldTick(checker specs.CheckerName, interval uint64) bool {
	t.lock.Lock()
	defer t.lock.Unlock()
	if interval == 0 {
		return false // prevents division by zero or infinite triggering
	}

	lastTick, exists := t.Last[checker]
	if !exists {
		// First run; fires directly
		t.Last[checker] = t.Current
		return true
	}

	// Compute the real time delta: (Current - last) * Internal
	elapsed := (t.Current - lastTick) * t.Internal

	if elapsed >= interval {
		// Update the last trigger time
		t.Last[checker] = t.Current
		return true
	}

	return false
}

func (t *Ticker) Tick() {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.Current++
}

var once sync.Once

var _m *Manager

// GetManager returns a Manager instance.
// Use once.Do to ensure initialization happens only once during program execution.
// This approach guarantees the Manager instance is created only once, even under concurrency.
func GetManager() *Manager {
	once.Do(func() {
		_m = NewManager()
	})
	return _m
}

type Manager struct {
	handler         *Handler
	logger          *logr.Logger
	lock            *sync.Mutex
	stubs           map[specs.CheckerName]Stub
	deviceManager   *DeviceManager
	deviceDetectors []func() (*specs.DeviceList, error)
	ticker          *Ticker
	checkingItems   []*specs.CheckingItem
	devices         map[specs.DeviceType]*specs.DeviceList
	isChecking      atomic.Bool
	// When devicesDirty is true, the next Check reloads m.devices from the device table once, then clears the flag.
	// Set after the hgml checker successfully writes back the index, implementing the "event-driven one-shot refresh",
	// Avoids per-cycle refresh while ensuring the hgml-updated index is usable by all checkers in the next round.
	devicesDirty atomic.Bool
}

func NewManager() *Manager {
	l := log.GetLogger().WithValues("module", "manager")

	detectPpus := func() (*specs.DeviceList, error) {
		return utils.ParsePpusFromProcFile(l)
	}

	return &Manager{
		logger: &l,
		lock:   &sync.Mutex{},
		stubs:  make(map[specs.CheckerName]Stub),
		deviceDetectors: []func() (*specs.DeviceList, error){
			// PPU (alixpu) device discovery: parses /proc/driver/alixpu/ppus/<PCI>/information.
			// A node without PPUs lacks this proc path; the detector error is ignored by Init without affecting the whole.
			detectPpus,
		},
		checkingItems: []*specs.CheckingItem{},
		ticker:        NewTicker(3),
	}
}

func (m *Manager) register(s Stub) *Manager {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.stubs[s.Name()] = s
	m.logger.V(3).Info("successfully registered checker", "checker", s.Name())
	return m
}

func (m *Manager) AddCmdOptions(c *cobra.Command) {
	// Lock to ensure thread safety, as multiple goroutines may access the Manager's attributes concurrently.
	m.lock.Lock()
	defer m.lock.Unlock()

	// Iterate all subsystems (stubs), calling AddCmdOptions for each.
	// This allows each subsystem to add its specific command-line options to the cobra command.
	for _, stub := range m.stubs {
		stub.AddCmdOptions(c)
	}
	m.logger.V(4).Info("add all cmd options")
}

func (m *Manager) ValidateCmdOptions(checkerNames ...string) error {
	// Lock to ensure thread safety.
	m.lock.Lock()
	defer m.lock.Unlock()

	// Iterate all plugin stubs, validating command options for each specified plugin name.
	for name, stub := range m.stubs {
		for _, checkerName := range checkerNames {
			// If the current plugin name does not match the specified plugin name, skip the current plugin.
			if string(name) != checkerName {
				continue
			}
			// Call the plugin stub's ValidateCmdOptions method to validate command options.
			if err := stub.ValidateCmdOptions(); err != nil {
				// If validation fails, return an error containing the plugin name and validation error details.
				return fmt.Errorf("failed to validate cmd options for checker(%v): %v", name, err)
			}
		}
	}
	// If command option validation succeeds for all specified plugins, log and return nil.
	m.logger.V(4).Info("succeeded to validate cmd options")
	return nil
}

func (m *Manager) AddDeviceDetectors(detectors []func() (*specs.DeviceList, error)) *Manager {
	m.lock.Lock()
	defer m.lock.Unlock()
	for _, detector := range detectors {
		m.deviceDetectors = append(m.deviceDetectors, detector)
	}
	return m
}

func (m *Manager) AddCheckingItems(items []*specs.CheckingItem) *Manager {
	m.lock.Lock()
	defer m.lock.Unlock()
	for _, item := range items {
		m.checkingItems = append(m.checkingItems, item.Clone())
	}
	return m
}

func (m *Manager) GetCheckerNames() []string {
	m.lock.Lock()
	defer m.lock.Unlock()
	names := []string{}
	for name := range m.stubs {
		names = append(names, string(name))
	}
	return names
}

func (m *Manager) Init(config *Config, nodeLabels map[string]string, opts ...ManagerInitOption) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	var err error

	if err := config.Validate(); err != nil {
		return fmt.Errorf("failed to validate config: %v", err)
	}

	m.logger.Info("succeeded to validate manager cmd options")

	log.SetLogLevel(fmt.Sprintf("%v", config.LogLevel))

	hconfig, err := ReadConfig(*m.logger, config.ConfigPath, nodeLabels)
	if err != nil {
		return fmt.Errorf("failed to read config(%v): %v", config.ConfigPath, err)
	}

	m.logger.V(4).Info("succeeded to read node-problem-detector-for-sail config")

	if err := os.MkdirAll(path.Dir(config.SQLiteDBPath), 0755); err != nil {
		return fmt.Errorf("failed to create sqlite db dir(%v): %v", path.Dir(config.SQLiteDBPath), err)
	}

	db, err := db.Open(config.SQLiteDBPath)
	if err != nil {
		return fmt.Errorf("failed to open sqlite db(%v): %v", config.SQLiteDBPath, err)
	}

	m.logger.V(4).Info("succeeded to open sqlite db")

	deviceManager := NewDeviceManager(*m.logger, db, m.deviceDetectors)
	if err := deviceManager.Init(); err != nil {
		return fmt.Errorf("failed to init device manager: %v", err)
	}
	m.logger.V(4).Info("succeeded to init device manager")

	m.deviceManager = deviceManager

	devices, err := m.deviceManager.GetDevices()
	if err == nil {
		m.devices = devices
	} else {
		m.logger.Error(err, "failed to get devices from db")
	}

	m.handler = &Handler{
		Config:             config,
		Cache:              NewCache(),
		DB:                 db,
		DevicesDirty:       &m.devicesDirty,
		totalCheckingItems: checking.GetAllCheckingItems(),
		checkingItemConfig: hconfig.Items,
	}

	for _, opt := range opts {
		opt(m.handler)
	}

	m.logger.V(4).Info("succeeded to init handler")

	enabled := map[specs.CheckerName]bool{}

	for _, name := range config.CheckerNames {
		if name == "all" {
			for name := range m.stubs {
				enabled[name] = true
			}
			break
		} else {
			enabled[specs.CheckerName(name)] = true
		}
	}
	m.logger.V(4).Info("succeeded to get enabled checkers", "checkers", enabled)

	for name, stub := range m.stubs {
		var args string
		options := []Option{}
		if !enabled[name] {
			options = append(options, WithDisabled())
		}

		if err := stub.Init(m.handler, args, options...); err != nil {
			return fmt.Errorf("failed to init checker(%v): %v", stub.Name(), err)
		}
	}

	m.logger.V(3).Info("succeeded to init checkers")
	return nil
}

func (m *Manager) Serve(ctx context.Context, repChan chan *specs.Report) error {
	ticker := time.NewTicker(time.Duration(m.ticker.Internal * uint64(time.Second)))
	defer ticker.Stop()
	if _, err := os.Stat(LogLevelDir); os.IsNotExist(err) {
		os.MkdirAll(LogLevelDir, 0755)
	}
	watcher, err := NewFSWatcher(LogLevelDir)
	if err != nil {
		return fmt.Errorf("failed to create fs watcher: %v", err)
	}
	for {
		select {
		case <-ticker.C:
			if m.isChecking.CompareAndSwap(false, true) {
				go func() {
					defer m.isChecking.Store(false)
					report := &specs.Report{}
					if err := m.Check(report); err != nil {
						m.logger.Error(err, "failed to run checkers")
					}

					if len(report.CheckerResults) != 0 {
						repChan <- report
					}
				}()
			} else {
				m.logger.V(1).Info("skipping check: previous check is still running")
			}
		case event := <-watcher.Events:
			switch {
			case event.Name == path.Join(LogLevelDir, LogLevelFile):
				switch {
				case event.Has(fsnotify.Write) || event.Has(fsnotify.Create):
					if d, err := os.ReadFile(event.Name); err != nil {
						m.logger.Error(err, "failed to read log level file", "file", event.Name)
					} else {
						level := strings.Trim(string(d), "\n")
						log.SetLogLevel(level)
					}
				case event.Has(fsnotify.Remove):
					m.logger.Info("log level file is removed, reset to default level.")
					log.ResetLogLevel()
				}
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// refreshDevicesIfDirty only runs when the device cache is empty (first time) or dirtied (after hgml updates the index),
// Reload m.devices once from the device table and clear the dirty flag; otherwise keep using the cache without any IO.
// This implements "event-driven one-shot refresh"; unconditional per-cycle refresh is forbidden.
func (m *Manager) refreshDevicesIfDirty() error {
	if m.devices == nil || m.devicesDirty.CompareAndSwap(true, false) {
		devs, err := m.deviceManager.GetDevices()
		if err != nil {
			return err
		}
		m.devices = devs
	}
	return nil
}

func (m *Manager) Check(report *specs.Report) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	checkerNames := []specs.CheckerName{}
	for name, stub := range m.stubs {
		if !stub.Enabled() {
			continue
		}
		internal := stub.GetCheckInterval()
		if internal <= m.ticker.Internal || m.ticker.ShouldTick(name, internal) {
			checkerNames = append(checkerNames, name)
		}
	}

	m.ticker.Tick()

	// Event-driven one-shot refresh: m.devices is empty on first use, or the dirty flag is set after hgml updates the index,
	// Reload once from the device table; normally no per-cycle refresh, the cache is reused.
	if err := m.refreshDevicesIfDirty(); err != nil {
		return fmt.Errorf("failed to get devices from db: %v", err)
	}

	devices := m.devices

	if len(checkerNames) == 0 {
		return nil
	}

	results := map[specs.CheckerName]*specs.Result{}

	for {
		if len(results) == len(checkerNames) {
			break
		}
		m.CheckOnce(devices, checkerNames, results, report)
	}

	errMesg := []string{}

	for name, res := range results {
		if res.State == specs.Failed {
			errMsg := []string{}
			if res.Message != "" {
				errMsg = append(errMsg, res.Message)
			}
			if res.Error != nil {
				errMsg = append(errMsg, res.Error.Error())
			}
			errMesg = append(errMesg, fmt.Sprintf("checker: %v,error: %v", name, strings.Join(errMsg, ";")))
		}
	}

	report.CheckerResults = results

	if len(errMesg) > 0 {
		return fmt.Errorf("%v", strings.Join(errMesg, "\n"))
	}

	return nil
}

func (m *Manager) CheckOnce(devices map[specs.DeviceType]*specs.DeviceList, checkerNames []specs.CheckerName, results map[specs.CheckerName]*specs.Result, report *specs.Report) {
	m.logger.V(5).Info("-------------> start to run candidate checkers <--------------")
	defer func() {
		m.logger.V(5).Info("------------> end to run candidate checkers <------------")
	}()

	stubs := map[specs.CheckerName]Stub{}

	for _, name := range checkerNames {
		if stub, ok := m.stubs[name]; ok {
			stubs[name] = stub
		}
	}

	needToRunCheckers := map[specs.CheckerName]bool{}
	names := []specs.CheckerName{}
	for name, checker := range stubs {
		if results[name] != nil {
			continue
		}
		ready := true
		skipToRun := false
		for _, depName := range checker.RunAfters() {
			if results[depName] == nil {
				if stubs[depName] != nil {
					ready = false
				}
			} else {
				if results[depName].Effect != nil && results[depName].Effect.SkipDownstream {
					skipToRun = true
				}
			}
		}
		if skipToRun {
			results[name] = &specs.Result{
				State: specs.Skipped,
				Effect: &specs.Effect{
					SkipDownstream: true,
				},
				Message: "Some dependency checkers have failed; skipping execution of this checker.",
			}
		} else if ready {
			names = append(names, name)
			needToRunCheckers[name] = true
		}
	}

	m.logger.V(5).Info("get finished checker results", "results", results)

	if len(needToRunCheckers) == 0 {
		return
	}

	var wg sync.WaitGroup
	lock := new(sync.Mutex)
	for name := range needToRunCheckers {
		checker := stubs[name]
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := checker.Run(devices, func(normalizedItems []*specs.CheckingItem, acceptor *Acceptor) {
				lock.Lock()
				defer lock.Unlock()
				if report.CheckingItems == nil {
					report.CheckingItems = map[specs.CheckerName][]*specs.CheckingItem{}
				}
				if report.CheckingItems[name] == nil {
					report.CheckingItems[name] = []*specs.CheckingItem{}
				}

				validatedItems := []*specs.CheckingItem{}

				for _, item := range normalizedItems {
					if item.Id == "" || item.Status.State == "" {
						continue
					}
					validatedItems = append(validatedItems, item)
				}

				if len(normalizedItems) > 0 {
					report.CheckingItems[name] = append(report.CheckingItems[name], validatedItems...)
				}

				if acceptor.Data != nil {
					if report.Data == nil {
						report.Data = map[specs.CheckerName]any{}
					}
					report.Data[name] = acceptor.Data
				}
			})
			if r == nil {
				r = &specs.Result{
					State: specs.Succeeded,
				}
			}
			if r.State == "" {
				r.State = specs.Succeeded
			}
			lock.Lock()
			results[name] = r
			lock.Unlock()
		}()
	}
	wg.Wait()
}

func (m *Manager) Close() {
	m.lock.Lock()
	defer m.lock.Unlock()

	if len(m.stubs) != 0 {
		for _, stub := range m.stubs {
			stub.Close()
		}
	}

	m.stubs = nil

	if m.handler.DB != nil {
		m.handler.DB.Close()
		m.handler.DB = nil
	}
}

func ReadConfig(logger logr.Logger, filePath string, nodeLabels map[string]string) (*types.HealthMonitorConfig, error) {
	config := &types.HealthMonitorConfig{
		Items: []*types.CheckItemConfig{},
	}

	if filePath == "" {
		return config, nil
	}

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return config, err
	}

	b, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %v: %v", filePath, err)
	}

	logger.Info("read config file", "file", filePath)

	if err := yaml.Unmarshal(b, config); err != nil {
		return nil, fmt.Errorf("failed to parse config file %v: %v", filePath, err)
	}

	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config file %v: %v", filePath, err)
	}

	if len(nodeLabels) == 0 {
		nodeLabels = map[string]string{}
	}

	items := []*types.CheckItemConfig{}

	for _, item := range config.Items {
		if item.Match(nodeLabels) {
			items = append(items, item)
		}
	}
	config.Items = items
	return config, nil
}

func NewFSWatcher(files ...string) (*fsnotify.Watcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	for _, f := range files {
		err = watcher.Add(f)
		if err != nil {
			watcher.Close()
			return nil, err
		}
	}

	return watcher, nil
}

func saveReport(report *specs.Report, filePath string) error {
	dir := path.Dir(filePath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			return fmt.Errorf("failed to create directory %v: %v", dir, err)
		}
	}
	b, err := json.MarshalIndent(report, "    ", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal report: %v", err)
	}
	if err := os.WriteFile(filePath, b, 0644); err != nil {
		return fmt.Errorf("failed to write report to file %v: %v", filePath, err)
	}
	return nil
}
