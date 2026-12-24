// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
)

// setupPpuTestData creates fake /proc/driver/alixpu/ppus structure in tmpDir.
func setupPpuTestData(t *testing.T, tmpDir string, ppus map[string]string) {
	t.Helper()
	baseDir := filepath.Join(tmpDir, "alixpu-ppus")
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		t.Fatalf("Failed to create base dir: %v", err)
	}
	utils.AlixpuDriverProcPath = baseDir

	for pci, content := range ppus {
		dirPath := filepath.Join(baseDir, pci)
		if err := os.MkdirAll(dirPath, 0755); err != nil {
			t.Fatalf("Failed to create dir %s: %v", dirPath, err)
		}
		infoFile := filepath.Join(dirPath, "information")
		if err := os.WriteFile(infoFile, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write info file: %v", err)
		}
	}
}

func createTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "dev_manager_test_*.db")
	if err != nil {
		t.Fatalf("Failed to create temp db file: %v", err)
	}
	tmpFile.Close()

	db, err := sql.Open("sqlite3", tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("Failed to open sqlite3 db: %v", err)
	}
	cleanup := func() {
		db.Close()
		os.Remove(tmpFile.Name())
	}
	return db, cleanup
}

func TestDeviceManager_Init(t *testing.T) {
	logger := logr.Discard()

	detectors := []func() (*specs.DeviceList, error){
		func() (*specs.DeviceList, error) {
			return utils.ParsePpusFromProcFile(logger)
		},
	}

	testCases := []struct {
		name          string
		ppuTestData   map[string]string
		setupDB       func(db *sql.DB) error
		expectedCount int
		validate      func(t *testing.T, db *sql.DB)
	}{
		{
			name:          "NoGPUDetected",
			ppuTestData:   map[string]string{},
			expectedCount: 0,
		},
		{
			name: "SingleGPU",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nDevice Minor: 0\nBus Location: 0000:00:04.0\n",
			},
			expectedCount: 1,
			validate: func(t *testing.T, db *sql.DB) {
				var devUUID, pci string
				err := db.QueryRow("SELECT dev_uuid, pci FROM device_v3 WHERE dev_id = '0'").Scan(&devUUID, &pci)
				if err != nil {
					t.Fatalf("Failed to query device info: %v", err)
				}
				if devUUID != "PPU-00000000-0000-4000-8000-000000000010" {
					t.Errorf("Expected UUID 'PPU-00000000-0000-4000-8000-000000000010', got '%s'", devUUID)
				}
			},
		},
		{
			name: "MultipleGPUs",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nDevice Minor: 0\nBus Location: 0000:00:04.0\n",
				"0000:00:05.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000021\nDevice Minor: 1\nBus Location: 0000:00:05.0\n",
			},
			expectedCount: 2,
			validate: func(t *testing.T, db *sql.DB) {
				var count int
				err := db.QueryRow("SELECT COUNT(*) FROM device_v3 WHERE dev_skipped = 0").Scan(&count)
				if err != nil {
					t.Fatalf("Failed to count devices: %v", err)
				}
				if count != 2 {
					t.Errorf("Expected 2 active devices, got %d", count)
				}
			},
		},
		{
			name: "GPUUpdate_NameChanged",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nDevice Minor: 0\nBus Location: 0000:00:04.0\n",
			},
			setupDB: func(db *sql.DB) error {
				_, err := db.Exec(`INSERT INTO device_v3 (dev_type, dev_id, dev_uuid, dev_serial, dev_minor, pci, dev_skipped) 
                    VALUES ('ppu', '0', 'PPU-00000000-0000-4000-8000-000000000010', '', '0', '0000:00:04.0', 0)`)
				return err
			},
			expectedCount: 1, // name is ignored in Equals comparison, so no update
		},
		{
			name: "GPUUpdate_NoChange",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nDevice Minor: 0\nBus Location: 0000:00:04.0\n",
			},
			setupDB: func(db *sql.DB) error {
				_, err := db.Exec(`INSERT INTO device_v3 (dev_type, dev_id, dev_uuid, dev_serial, dev_minor, pci, dev_skipped) 
                    VALUES ('ppu', '0', 'PPU-00000000-0000-4000-8000-000000000010', '', '0', '0000:00:04.0', 0)`)
				return err
			},
			expectedCount: 1,
			validate: func(t *testing.T, db *sql.DB) {
				var count int
				err := db.QueryRow("SELECT COUNT(*) FROM device_v3").Scan(&count)
				if err != nil {
					t.Fatalf("Failed to count devices: %v", err)
				}
				if count != 1 {
					t.Errorf("Expected 1 device record (no change), got %d", count)
				}
			},
		},
		{
			name: "InvalidGPUInfo_MissingMinor",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nBus Location: 0000:00:04.0\n",
			},
			expectedCount: 0,
		},
		{
			name: "MixedValidAndInvalid",
			ppuTestData: map[string]string{
				"0000:00:04.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000010\nDevice Minor: 0\nBus Location: 0000:00:04.0\n",
				"0000:00:05.0": "Model: PPU-X\nPPU UUID: PPU-00000000-0000-4000-8000-000000000021\nBus Location: 0000:00:05.0\n",
			},
			expectedCount: 1, // the PPU parser skips invalid entries (without aborting): valid entries are recorded normally
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir, err := os.MkdirTemp("", "alixpu-ppus-test")
			if err != nil {
				t.Fatalf("Failed to create temp dir: %v", err)
			}
			defer os.RemoveAll(tmpDir)

			originalPath := utils.AlixpuDriverProcPath
			defer func() { utils.AlixpuDriverProcPath = originalPath }()

			setupPpuTestData(t, tmpDir, tc.ppuTestData)

			db, cleanup := createTestDB(t)
			defer cleanup()

			// Create device table first (DeviceManager.Init will call table.Create)
			devManager := NewDeviceManager(logger, db, detectors)

			// If setupDB is provided, create table and pre-populate
			if tc.setupDB != nil {
				if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS device_v3 (
					dev_type TEXT NOT NULL DEFAULT '',
					dev_id TEXT NOT NULL DEFAULT '',
					dev_uuid TEXT NOT NULL DEFAULT '',
					dev_serial TEXT NOT NULL DEFAULT '',
					dev_minor TEXT NOT NULL DEFAULT '',
					pci TEXT NOT NULL DEFAULT '',
					dev_skipped INTEGER DEFAULT 0,
					PRIMARY KEY (dev_type, dev_uuid)
				)`); err != nil {
					t.Fatalf("Failed to create device table: %v", err)
				}
				if err := tc.setupDB(db); err != nil {
					t.Fatalf("Failed to setup DB: %v", err)
				}
			}

			if err := devManager.Init(); err != nil {
				// For cases with empty ppuTestData dir, ParseGpusFromProcFile may error
				// but DeviceManager.Init should not propagate detector errors
				if tc.expectedCount > 0 {
					t.Fatalf("DeviceManager.Init failed: %v", err)
				}
			}

			devList, err := devManager.GetDevices()
			if err != nil {
				t.Fatalf("GetDevices failed: %v", err)
			}

			gpuList := devList[specs.DeviceTypePPU]
			count := 0
			if gpuList != nil {
				for _, d := range gpuList.Devices {
					if d.Skipped == 0 {
						count++
					}
				}
			}

			if count != tc.expectedCount {
				t.Errorf("Expected %d active devices, got %d", tc.expectedCount, count)
			}

			if tc.validate != nil {
				tc.validate(t, db)
			}
		})
	}
}

// TestDeviceManager_ReinitPreservesCorrectedIndex reproduces and verifies the restart scenario:
// device_v3 has already persisted the hgml-corrected dev_id(0); the detector outputs minor(1) as Id again.
// Expected: no duplicate rows / unique-constraint errors, dev_id keeps the corrected value 0, and dev_skipped resets to 0.
func TestDeviceManager_ReinitPreservesCorrectedIndex(t *testing.T) {
	logger := logr.Discard()
	db, cleanup := createTestDB(t)
	defer cleanup()

	detector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type: specs.DeviceTypePPU,
			Devices: []specs.Device{{
				Type:  specs.DeviceTypePPU,
				Id:    "1", // detector baseline=minor
				Minor: "1",
				UUID:  "PPU-X",
				PCI:   *specs.NewPCI("0000:6b:00.0"),
			}},
		}, nil
	}
	dm := NewDeviceManager(logger, db, []func() (*specs.DeviceList, error){detector})
	if err := dm.Init(); err != nil {
		t.Fatalf("the first Init failed: %v", err)
	}

	// Simulate hgml correction: dev_id 1->0, and simulate a historical mis-mark dev_skipped=1
	if _, err := db.Exec(`UPDATE device_v3 SET dev_id='0', dev_skipped=1 WHERE dev_uuid='PPU-X'`); err != nil {
		t.Fatalf("failed to simulate correction/mismarking: %v", err)
	}

	// Init again (simulating a restart): the detector still outputs minor Id=1; the UUID match should hit and update the single row in place
	if err := dm.Init(); err != nil {
		t.Fatalf("restart Init failed: %v", err)
	}

	// Verify: only 1 row, dev_id stays 0, dev_skipped resets to 0
	var cnt, skipped int
	var devID string
	if err := db.QueryRow(`SELECT count(*), dev_id, dev_skipped FROM device_v3 WHERE dev_uuid='PPU-X' GROUP BY dev_uuid`).Scan(&cnt, &devID, &skipped); err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if cnt != 1 {
		t.Errorf("the same UUID should have exactly 1 row, got %d", cnt)
	}
	if devID != "0" {
		t.Errorf("dev_id should keep the corrected value 0, got %s", devID)
	}
	if skipped != 0 {
		t.Errorf("present device's dev_skipped should reset to 0, got %d", skipped)
	}

	// The total row count should be 1 (no duplicates / no leftover skipped rows)
	var total int
	if err := db.QueryRow(`SELECT count(*) FROM device_v3`).Scan(&total); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if total != 1 {
		t.Errorf("device_v3 should have exactly 1 row, got %d", total)
	}
}

// TestManager_refreshDevicesIfDirty verifies the device cache's "event-driven one-shot refresh":
// First (nil) load; no refresh when not dirty (keep cache); refresh once after dirtying and clear the flag.
func TestManager_refreshDevicesIfDirty(t *testing.T) {
	logger := logr.Discard()
	db, cleanup := createTestDB(t)
	defer cleanup()

	// the detector returns one PPU card with Id/Minor="7" (simulated baseline)
	detector := func() (*specs.DeviceList, error) {
		return &specs.DeviceList{
			Type: specs.DeviceTypePPU,
			Devices: []specs.Device{{
				Type:  specs.DeviceTypePPU,
				Id:    "7",
				Minor: "7",
				UUID:  "PPU-X",
				PCI:   *specs.NewPCI("0000:6b:00.0"),
			}},
		}, nil
	}
	dm := NewDeviceManager(logger, db, []func() (*specs.DeviceList, error){detector})
	if err := dm.Init(); err != nil {
		t.Fatalf("DeviceManager.Init failed: %v", err)
	}

	m := &Manager{deviceManager: dm}

	getID := func() string {
		dl := m.devices[specs.DeviceTypePPU]
		if dl == nil || len(dl.Devices) != 1 {
			t.Fatalf("expected 1 PPU, got: %+v", m.devices)
		}
		return string(dl.Devices[0].Id)
	}

	// First time: m.devices is nil → load, Id=7
	if err := m.refreshDevicesIfDirty(); err != nil {
		t.Fatalf("the first refresh failed: %v", err)
	}
	if got := getID(); got != "7" {
		t.Fatalf("the first load should have Id 7, got %s", got)
	}

	// Simulate the hgml write-back: the device table dev_id changes to 0
	if _, err := db.Exec(`UPDATE device_v3 SET dev_id='0' WHERE dev_uuid='PPU-X'`); err != nil {
		t.Fatalf("failed to update the device table: %v", err)
	}

	// Not dirty: no refresh, still 7 (per-cycle refresh is forbidden)
	if err := m.refreshDevicesIfDirty(); err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if got := getID(); got != "7" {
		t.Errorf("no refresh expected when not dirty; Id should still be 7, got %s", got)
	}

	// Dirty: refresh once to 0 and clear the dirty flag
	m.devicesDirty.Store(true)
	if err := m.refreshDevicesIfDirty(); err != nil {
		t.Fatalf("refresh after dirtying failed: %v", err)
	}
	if got := getID(); got != "0" {
		t.Errorf("after dirtying it should refresh to 0, got %s", got)
	}
	if m.devicesDirty.Load() {
		t.Error("dirty should be cleared after refresh")
	}

	// Call again without re-dirtying: stays 0, no more DB reads
	if _, err := db.Exec(`UPDATE device_v3 SET dev_id='9' WHERE dev_uuid='PPU-X'`); err != nil {
		t.Fatalf("failed to update the device table: %v", err)
	}
	if err := m.refreshDevicesIfDirty(); err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if got := getID(); got != "0" {
		t.Errorf("when not dirty it should keep the cached value (0), got %s", got)
	}
}
