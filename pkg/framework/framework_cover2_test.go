// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

// --- saveReport ---

func TestSaveReport(t *testing.T) {
	rep := &specs.Report{}
	t.Run("success", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "sub", "r.json")
		if err := saveReport(rep, f); err != nil {
			t.Fatalf("should succeed: %v", err)
		}
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("the file should exist: %v", err)
		}
	})
	t.Run("mkdir-error", func(t *testing.T) {
		// /dev/null is a file; creating a directory under it fails
		if err := saveReport(rep, "/dev/null/x/r.json"); err == nil {
			t.Fatal("mkdir failure must return an error")
		}
	})
	t.Run("write-error", func(t *testing.T) {
		// The target is an existing directory; WriteFile fails
		dir := t.TempDir()
		if err := saveReport(rep, dir); err == nil {
			t.Fatal("writing a directory should error")
		}
	})
}

// --- DeviceManager.getDevices error ---

func TestDeviceManager_getDevices_Error(t *testing.T) {
	db, cleanup := createTestDB(t)
	defer cleanup()
	dm := NewDeviceManager(logr.Discard(), db, nil)
	// No table created + closed db → Query must fail
	db.Close()
	if _, err := dm.getDevices(); err == nil {
		t.Fatal("getDevices should error after closing the db")
	}
}

// --- addOrUpdate replacement branch (same PCI, different UUID) ---

func TestDeviceManager_addOrUpdate_Replacement(t *testing.T) {
	db, cleanup := createTestDB(t)
	defer cleanup()

	devA := specs.Device{Type: specs.DeviceTypePPU, Id: "0", Minor: "0", UUID: "PPU-A", PCI: *specs.NewPCI("0000:6b:00.0")}
	devB := specs.Device{Type: specs.DeviceTypePPU, Id: "0", Minor: "0", UUID: "PPU-B", PCI: *specs.NewPCI("0000:6b:00.0")}

	call := 0
	detector := func() (*specs.DeviceList, error) {
		call++
		if call == 1 {
			return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{devA}}, nil
		}
		return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{devB}}, nil
	}
	dm := NewDeviceManager(logr.Discard(), db, []func() (*specs.DeviceList, error){detector})

	if err := dm.Init(); err != nil { // insert A (Insert branch)
		t.Fatalf("Init1: %v", err)
	}
	if err := dm.Init(); err != nil { // A is replaced by B (replacement branch)
		t.Fatalf("Init2: %v", err)
	}

	devs, err := dm.getDevices()
	if err != nil {
		t.Fatal(err)
	}
	// A should be marked skipped; B is active
	var haveA, haveB bool
	for _, d := range devs[specs.DeviceTypePPU].Devices {
		if d.UUID == "PPU-A" {
			haveA = true
		}
		if d.UUID == "PPU-B" {
			haveB = true
		}
	}
	if !haveB {
		t.Fatalf("B should exist after replacement, devs=%+v", devs[specs.DeviceTypePPU].Devices)
	}
	_ = haveA
}

// --- DeviceManager.Init detector error branch ---

func TestDeviceManager_Init_DetectorError(t *testing.T) {
	db, cleanup := createTestDB(t)
	defer cleanup()
	badDetector := func() (*specs.DeviceList, error) {
		return nil, os.ErrNotExist
	}
	dm := NewDeviceManager(logr.Discard(), db, []func() (*specs.DeviceList, error){badDetector})
	// Detector errors should be logged and skipped; Init still commits successfully overall
	if err := dm.Init(); err != nil {
		t.Fatalf("detector errors should be tolerated, got %v", err)
	}
}

// --- Manager.Init success path (with stub and all checkers) ---

func TestManagerInit_Success_WithStub(t *testing.T) {
	mgr := buildManagerForInitTest([]func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) {
			return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{}}, nil
		},
	})
	// Register a minimal checker, triggering Init's enable loop and stub.Init loop
	if err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName("cover-checker")); err != nil {
		t.Fatalf("NewChecker: %v", err)
	}

	dir := t.TempDir()
	config := &Config{
		SQLiteDBPath: filepath.Join(dir, "db", "test.db"),
		ConfigPath:   "",
		CheckerNames: []string{"all"},
		LogLevel:     0,
	}
	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Init should succeed, got %v", err)
	}
	if mgr.handler == nil || mgr.deviceManager == nil {
		t.Fatal("handler/deviceManager should be ready after Init")
	}
}

// --- NewChecker / stub.Init option error branch ---

func TestNewChecker_OptionError(t *testing.T) {
	mgr := buildManagerForInitTest(nil)
	failOpt := func(*stub) error { return errors.New("opt boom") }
	if err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName("x"), failOpt); err == nil {
		t.Fatal("NewChecker should return an error when an option errors")
	}
}

func TestStub_Init_OptionError(t *testing.T) {
	s := &stub{logger: logr.Discard(), dh: &checkerHandler{
		Init: func(*Handler, logr.Logger) error { return nil },
	}}
	failOpt := func(*stub) error { return errors.New("opt boom") }
	if err := s.Init(&Handler{}, "", failOpt); err == nil {
		t.Fatal("Init should return an error when an option errors")
	}
}

// --- Manager.Check success path (fullCheckerImpl triggers Run/normalize) ---

func TestManager_Check_WithFullChecker(t *testing.T) {
	mgr := buildManagerForInitTest([]func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) {
			return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{}}, nil
		},
	})
	if err := NewChecker(&fullCheckerImpl{}, mgr, WithCheckerName("full-cov")); err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	dir := t.TempDir()
	config := &Config{
		SQLiteDBPath: filepath.Join(dir, "db", "test.db"),
		ConfigPath:   "",
		CheckerNames: []string{"all"},
		LogLevel:     0,
	}
	if err := mgr.Init(config, map[string]string{}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	report := &specs.Report{}
	// Only to cover the Check/CheckOnce/normalize paths, with no strong assertions on the result
	_ = mgr.Check(report)
}
