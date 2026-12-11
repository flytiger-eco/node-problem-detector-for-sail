// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"path/filepath"
	"sync"
	"testing"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

func openTempDB(t *testing.T) *sql.DB {
	t.Helper()
	p := filepath.Join(t.TempDir(), "dm.db")
	d, err := dbpkg.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

type errBoom struct{}

func (errBoom) Error() string { return "boom" }

// TestDeviceManager_GetDevices_NilDB covers the db-uninitialized branch.
func TestDeviceManager_GetDevices_NilDB(t *testing.T) {
	dm := &DeviceManager{logger: logr.Discard(), lock: &sync.Mutex{}}
	if _, err := dm.GetDevices(); err == nil {
		t.Fatal("a nil db should error")
	}
}

// TestDeviceManager_GetDevices_NoTable covers the Query failure branch (table does not exist).
func TestDeviceManager_GetDevices_NoTable(t *testing.T) {
	sqlDB := openTempDB(t)
	dm := NewDeviceManager(logr.Discard(), sqlDB, nil)
	if _, err := dm.GetDevices(); err == nil {
		t.Fatal("Query should error when the table does not exist")
	}
}

// TestDeviceManager_GetDevices_BeginError covers the Begin failure branch (DB closed).
func TestDeviceManager_GetDevices_BeginError(t *testing.T) {
	sqlDB := openTempDB(t)
	_ = sqlDB.Close()
	dm := NewDeviceManager(logr.Discard(), sqlDB, nil)
	if _, err := dm.GetDevices(); err == nil {
		t.Fatal("Begin should error when the DB is closed")
	}
}

// TestDeviceManager_Init_CreateError covers the Create failure branch (DB closed).
func TestDeviceManager_Init_CreateError(t *testing.T) {
	sqlDB := openTempDB(t)
	_ = sqlDB.Close()
	dm := NewDeviceManager(logr.Discard(), sqlDB, nil)
	if err := dm.Init(); err == nil {
		t.Fatal("Create should error when the DB is closed")
	}
}

// TestDeviceManager_Init_DetectorError covers the continue branch when the detector errors.
func TestDeviceManager_Init_DetectorError_Branch(t *testing.T) {
	sqlDB := openTempDB(t)
	errDetector := func() (*specs.DeviceList, error) { return nil, errBoom{} }
	dm := NewDeviceManager(logr.Discard(), sqlDB, []func() (*specs.DeviceList, error){errDetector})
	if err := dm.Init(); err != nil {
		t.Fatalf("a detector error should be skipped, not abort Init, got %v", err)
	}
}

// TestDeviceManager_Init_ReplacementPath covers the addOrUpdate device-change (!equals) → old row Skipped=1 + insert new row branch.
func TestDeviceManager_Init_ReplacementPath(t *testing.T) {
	sqlDB := openTempDB(t)

	// First time: a device with id=0/uuid=u0 is detected
	det1 := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{
			{Type: specs.DeviceTypePPU, Id: "0", UUID: "u0", Minor: "0"},
		}}, nil
	}
	dm1 := NewDeviceManager(logr.Discard(), sqlDB, []func() (*specs.DeviceList, error){det1})
	if err := dm1.Init(); err != nil {
		t.Fatalf("the first Init failed: %v", err)
	}

	// Second time: same Id/PCI but no UUID and the serial number changed → !equals → mark the old row skipped + insert a new row
	det2 := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{Type: specs.DeviceTypePPU, Devices: []specs.Device{
			{Type: specs.DeviceTypePPU, Id: "0", UUID: "", SerialNumber: "SN-CHANGED"},
		}}, nil
	}
	dm2 := NewDeviceManager(logr.Discard(), sqlDB, []func() (*specs.DeviceList, error){det2})
	if err := dm2.Init(); err != nil {
		t.Fatalf("the second Init failed: %v", err)
	}
}

func TestDeviceManager_Init_Insert(t *testing.T) {
	sqlDB := openTempDB(t)
	detector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type: specs.DeviceTypePPU,
			Devices: []specs.Device{
				{Type: specs.DeviceTypePPU, Id: "0", UUID: "u0"},
			},
		}, nil
	}
	dm := NewDeviceManager(logr.Discard(), sqlDB, []func() (*specs.DeviceList, error){detector})
	if err := dm.Init(); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
	devs, err := dm.GetDevices()
	if err != nil || devs[specs.DeviceTypePPU] == nil || len(devs[specs.DeviceTypePPU].Devices) != 1 {
		t.Fatalf("should insert 1 GPU, got %+v err=%v", devs, err)
	}
}
