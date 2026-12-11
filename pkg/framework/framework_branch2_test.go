// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// TestReadConfig_InvalidContent covers the config.Validate failure branch (571) in ReadConfig.
func TestReadConfig_InvalidContent(t *testing.T) {
	// item missing name → Validate fails
	p := filepath.Join(t.TempDir(), "cfg.yaml")
	if err := os.WriteFile(p, []byte("items:\n  - enabled: true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(logr.Discard(), p, nil); err == nil {
		t.Fatal("an illegal config should return an error")
	}
}

// TestReadConfig_NotExist covers the file-not-exist branch (561) in ReadConfig.
func TestReadConfig_NotExist(t *testing.T) {
	if _, err := ReadConfig(logr.Discard(), "/nonexistent/cfg.yaml", nil); err == nil {
		t.Fatal("a non-existent file should return an error")
	}
}

// TestManagerInit_DeviceManagerInitError covers the deviceManager.Init failure branch (239) in Manager.Init.
func TestManagerInit_DeviceManagerInitError(t *testing.T) {
	p := gomonkey.ApplyMethod(reflect.TypeOf(&DeviceManager{}), "Init",
		func(*DeviceManager) error { return errors.New("dm init boom") })
	defer p.Reset()

	m := newInitTestManager(map[specs.CheckerName]Stub{})
	cfg := &Config{SQLiteDBPath: filepath.Join(t.TempDir(), "m.db"), CheckerNames: []string{"all"}}
	if err := m.Init(cfg, nil); err == nil {
		t.Fatal("a deviceManager.Init failure should make Manager.Init error")
	}
}

// TestDeviceManager_Init_AddOrUpdateError covers the error-logging branch (103) for addOrUpdate failure in Init.
func TestDeviceManager_Init_AddOrUpdateError(t *testing.T) {
	sqlDB := openTempDB(t)
	det := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{
			{Type: specs.DeviceTypePPU, Id: "0", UUID: "u0"},
		}}, nil
	}
	dm := NewDeviceManager(logr.Discard(), sqlDB, []func() (*specs.DeviceList, error){det})

	p := gomonkey.ApplyPrivateMethod(reflect.TypeOf(dm), "addOrUpdate",
		func(_ *DeviceManager, _ *sql.Tx, _ specs.Device, _ map[specs.DeviceType]*specs.DeviceList) error {
			return errors.New("addOrUpdate boom")
		})
	defer p.Reset()

	// addOrUpdate errors are logged and skipped with continue; Init still succeeds in the end
	if err := dm.Init(); err != nil {
		t.Fatalf("Init should succeed (errors are skipped): %v", err)
	}
}

// TestStub_Normalize_NilAcceptorItems covers the acceptor.CheckingItems==nil branch (432) in normalize.
func TestStub_Normalize_NilAcceptorItems(t *testing.T) {
	s := newStubWithCheckerImpl("norm-checker", &mockCheckerRun{
		runFn: func([]*specs.CheckingItem, []string, map[specs.DeviceType]*specs.DeviceList, *Acceptor) *specs.Result {
			return &specs.Result{State: specs.Succeeded}
		},
	})
	s.handler = newTestHandlerWithItems(nil, nil, nil)
	item := &specs.CheckingItem{Name: "a", Id: "a", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateSucceeded}}
	// acceptor.CheckingItems is nil → covers the 432 initialization branch; skipped contains a → covers the 504 continue
	out := s.normalize([]*specs.CheckingItem{item}, []string{"a"}, &Acceptor{})
	_ = out
}
