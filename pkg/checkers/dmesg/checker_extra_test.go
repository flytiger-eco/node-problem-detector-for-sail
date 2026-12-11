// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"database/sql"
	"os"
	"testing"
	"time"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	_ "github.com/mattn/go-sqlite3"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

// ─────────────────────────────────────────────────────────────────────────────
// Test helper functions
// ─────────────────────────────────────────────────────────────────────────────

// createTempSQLiteDB creates a temporary SQLite database file, returning the connection and a cleanup function.
func createTempSQLiteDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "dmesg_checker_test_*.db")
	if err != nil {
		t.Fatalf("failed to create the temp database file: %v", err)
	}
	tmpFile.Close()

	sqlDB, err := dbpkg.Open(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("failed to open the temp database: %v", err)
	}

	cleanupFunc := func() {
		sqlDB.Close()
		os.Remove(tmpFile.Name())
	}
	return sqlDB, cleanupFunc
}

// createDmesgCheckerWithDB constructs a DmesgChecker bound to a real SQLite DB,
// And complete the DmesgTable table creation.
func createDmesgCheckerWithDB(t *testing.T, sqlDB *sql.DB) *DmesgChecker {
	t.Helper()
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()
	dmesgChecker.handler = &framework.Handler{DB: sqlDB}

	dmesgTable := dbpkg.NewDmesgTable(
		sqlDB,
		logr.Discard(),
		"dmesg",
		int64(1296000),
		1000,
	)
	if err := dmesgTable.Create(); err != nil {
		t.Fatalf("failed to create the dmesg table: %v", err)
	}
	dmesgChecker.table = dmesgTable

	return dmesgChecker
}

// insertTestDmesgRow inserts one test row in a transaction and commits.
func insertTestDmesgRow(t *testing.T, sqlDB *sql.DB, dmesgTable *dbpkg.DmesgTable, testRow *dbpkg.DmesgTableRow) {
	t.Helper()
	dbTx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("failed to begin tx: %v", err)
	}
	if err := dmesgTable.Insert(dbTx, testRow); err != nil {
		dbTx.Rollback()
		t.Fatalf("failed to insert the test row: %v", err)
	}
	if err := dbTx.Commit(); err != nil {
		t.Fatalf("failed to commit tx: %v", err)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgChecker.Close()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgChecker_Close_NoPanic verifies calling Close() on a new DmesgChecker does not panic.
// The internal DmesgWatcher.watcher is nil; Close() should return early.
func TestDmesgChecker_Close_NoPanic(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	assert.NotPanics(t, func() {
		dmesgChecker.Close()
	}, "Close() on a new DmesgChecker must not panic")
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgChecker.AddCmdOptions()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgChecker_AddCmdOptions_FlagsRegistered verifies all expected flags are registered after the call.
func TestDmesgChecker_AddCmdOptions_FlagsRegistered(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	dmesgChecker.AddCmdOptions(flagSet)

	// The checker's own flags
	assert.NotNil(t, flagSet.Lookup("log-expired-seconds"), "the log-expired-seconds flag should be registered")
	assert.NotNil(t, flagSet.Lookup("table-max-rows"), "the table-max-rows flag should be registered")
	assert.NotNil(t, flagSet.Lookup("reset-log-by-system-reboot"), "the reset-log-by-system-reboot flag should be registered")

	// Flags registered on behalf of DmesgWatcher
	assert.NotNil(t, flagSet.Lookup("log-watcher-name"), "the log-watcher-name flag should be registered")
	assert.NotNil(t, flagSet.Lookup("log-watcher-path"), "the log-watcher-path flag should be registered")
	assert.NotNil(t, flagSet.Lookup("log-watcher-args"), "the log-watcher-args flag should be registered")
}

// TestDmesgChecker_AddCmdOptions_DefaultValues verifies each flag's default value meets expectations.
func TestDmesgChecker_AddCmdOptions_DefaultValues(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	dmesgChecker.AddCmdOptions(flagSet)

	// Pass no arguments so the flags use their defaults
	if err := flagSet.Parse([]string{}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	expiredSeconds, err := flagSet.GetUint64("log-expired-seconds")
	if err != nil {
		t.Fatalf("GetUint64 log-expired-seconds failed: %v", err)
	}
	assert.Equal(t, uint64(1296000), expiredSeconds, "log-expired-seconds default should be 1296000")

	tableMaxRows, err := flagSet.GetUint64("table-max-rows")
	if err != nil {
		t.Fatalf("GetUint64 table-max-rows failed: %v", err)
	}
	assert.Equal(t, uint64(1000), tableMaxRows, "table-max-rows default should be 1000")

	resetLogByReboot, err := flagSet.GetBool("reset-log-by-system-reboot")
	if err != nil {
		t.Fatalf("GetBool reset-log-by-system-reboot failed: %v", err)
	}
	assert.True(t, resetLogByReboot, "reset-log-by-system-reboot default should be true")

	watcherPluginName, err := flagSet.GetString("log-watcher-name")
	if err != nil {
		t.Fatalf("GetString log-watcher-name failed: %v", err)
	}
	assert.Equal(t, "kmsg", watcherPluginName, "log-watcher-name default should be 'kmsg'")

	watcherLogPath, err := flagSet.GetString("log-watcher-path")
	if err != nil {
		t.Fatalf("GetString log-watcher-path failed: %v", err)
	}
	assert.Equal(t, "/dev/kmsg", watcherLogPath, "log-watcher-path default should be '/dev/kmsg'")
}

// TestDmesgChecker_AddCmdOptions_CustomValues verifies command-line arguments can override the defaults,
// And these values are correctly bound to the DmesgCheckerArgs fields.
func TestDmesgChecker_AddCmdOptions_CustomValues(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	dmesgChecker.AddCmdOptions(flagSet)

	if err := flagSet.Parse([]string{
		"--log-expired-seconds=600",
		"--table-max-rows=500",
		"--reset-log-by-system-reboot=false",
		"--log-watcher-name=journald",
	}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	expiredSeconds, err := flagSet.GetUint64("log-expired-seconds")
	if err != nil {
		t.Fatalf("GetUint64 log-expired-seconds failed: %v", err)
	}
	assert.Equal(t, uint64(600), expiredSeconds, "log-expired-seconds should be set to 600")

	tableMaxRows, err := flagSet.GetUint64("table-max-rows")
	if err != nil {
		t.Fatalf("GetUint64 table-max-rows failed: %v", err)
	}
	assert.Equal(t, uint64(500), tableMaxRows, "table-max-rows should be set to 500")

	resetLogByReboot, err := flagSet.GetBool("reset-log-by-system-reboot")
	if err != nil {
		t.Fatalf("GetBool reset-log-by-system-reboot failed: %v", err)
	}
	assert.False(t, resetLogByReboot, "reset-log-by-system-reboot should be set to false")

	watcherPluginName, err := flagSet.GetString("log-watcher-name")
	if err != nil {
		t.Fatalf("GetString log-watcher-name failed: %v", err)
	}
	assert.Equal(t, "journald", watcherPluginName, "log-watcher-name should be set to 'journald'")

	// Verify the flag values are bound to the checker's args field
	assert.Equal(t, uint64(600), dmesgChecker.args.dmesgRowExpiredSeconds)
	assert.Equal(t, uint64(500), dmesgChecker.args.dmesgTableMaxRows)
	assert.False(t, dmesgChecker.args.resetLogBySystemReboot)
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgWatcher.AddCmdOptions()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgWatcher_AddCmdOptions_FlagsRegistered verifies DmesgWatcher registers the three expected flags.
func TestDmesgWatcher_AddCmdOptions_FlagsRegistered(t *testing.T) {
	dmesgWatcher := NewDmesgWatcher()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	dmesgWatcher.AddCmdOptions(flagSet)

	assert.NotNil(t, flagSet.Lookup("log-watcher-name"), "the log-watcher-name flag should be registered")
	assert.NotNil(t, flagSet.Lookup("log-watcher-path"), "the log-watcher-path flag should be registered")
	assert.NotNil(t, flagSet.Lookup("log-watcher-args"), "the log-watcher-args flag should be registered")
}

// TestDmesgWatcher_AddCmdOptions_ArgsBinding verifies StringSliceVar binds to the config and watcherArgs fields.
func TestDmesgWatcher_AddCmdOptions_ArgsBinding(t *testing.T) {
	dmesgWatcher := NewDmesgWatcher()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	dmesgWatcher.AddCmdOptions(flagSet)

	if err := flagSet.Parse([]string{
		"--log-watcher-name=filelog",
		"--log-watcher-path=/var/log/messages",
		"--log-watcher-args=startPos=beginning",
	}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	assert.Equal(t, "filelog", dmesgWatcher.config.Plugin, "Plugin should be bound as filelog")
	assert.Equal(t, "/var/log/messages", dmesgWatcher.config.LogPath, "LogPath should be bound")
	assert.NotEmpty(t, dmesgWatcher.watcherArgs, "log-watcher-args should be bound to watcherArgs")
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgWatcher.Close()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgWatcher_Close_NilWatcher verifies calling Close() with a nil internal watcher does not panic.
func TestDmesgWatcher_Close_NilWatcher(t *testing.T) {
	dmesgWatcher := NewDmesgWatcher()
	// After NewDmesgWatcher initialization the watcher field is nil; Close should return early
	assert.NotPanics(t, func() {
		dmesgWatcher.Close()
	}, "Close() must not panic when watcher is nil")
}

// ─────────────────────────────────────────────────────────────────────────────
// parseArgs()
// ─────────────────────────────────────────────────────────────────────────────

// TestParseArgs performs comprehensive argument-parsing tests of the package-level parseArgs function.
func TestParseArgs(t *testing.T) {
	testCases := []struct {
		name        string
		inputArgs   []string
		expectedMap map[string]string
	}{
		{
			name:        "empty input returns an empty map",
			inputArgs:   []string{},
			expectedMap: map[string]string{},
		},
		{
			name:        "a single standard key-value pair",
			inputArgs:   []string{"key=value"},
			expectedMap: map[string]string{"key": "value"},
		},
		{
			name:        "multiple key-value pairs",
			inputArgs:   []string{"key1=value1", "key2=value2", "key3=value3"},
			expectedMap: map[string]string{"key1": "value1", "key2": "value2", "key3": "value3"},
		},
		{
			name:        "split only on the first equals sign when the value contains equals signs",
			inputArgs:   []string{"key=val=ue=more"},
			expectedMap: map[string]string{"key": "val=ue=more"},
		},
		{
			name:        "a key without a value yields an empty string value",
			inputArgs:   []string{"keyonly"},
			expectedMap: map[string]string{"keyonly": ""},
		},
		{
			name:        "keys with leading spaces should be TrimSpace'd",
			inputArgs:   []string{"  spacedKey=value"},
			expectedMap: map[string]string{"spacedKey": "value"},
		},
		{
			name:        "keys with trailing spaces should be TrimSpace'd",
			inputArgs:   []string{"trailingKey  =value"},
			expectedMap: map[string]string{"trailingKey": "value"},
		},
		{
			name:        "empty value (key= form)",
			inputArgs:   []string{"emptyVal="},
			expectedMap: map[string]string{"emptyVal": ""},
		},
		{
			name:        "a mix of args with and without values",
			inputArgs:   []string{"withValue=hello", "noValue"},
			expectedMap: map[string]string{"withValue": "hello", "noValue": ""},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			resultMap := parseArgs(testCase.inputArgs)
			assert.Equal(t, testCase.expectedMap, resultMap)
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgChecker.GetTableRows() / getTableRows()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgChecker_GetTableRows_EmptyTable verifies an empty table returns an empty slice without error.
func TestDmesgChecker_GetTableRows_EmptyTable(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)

	// rows is nil; force=false should trigger one DB query and return an empty slice
	retrievedRows, err := dmesgChecker.GetTableRows(false)
	if err != nil {
		t.Fatalf("querying an empty table should not return an error, got: %v", err)
	}
	assert.Empty(t, retrievedRows, "an empty table should return an empty slice")
}

// TestDmesgChecker_GetTableRows_WithInsertedRows verifies data is read correctly after insertion.
func TestDmesgChecker_GetTableRows_WithInsertedRows(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)

	testRow := &dbpkg.DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		Status:    dbpkg.TableRowStatusUnfixed,
		DevType:   specs.DeviceTypePPU,
		ErrorCode: "2703",
		DevPciId:  "0001:0b:00",
		Message:   "engine fault",
	}
	insertTestDmesgRow(t, sqlDB, dmesgChecker.table, testRow)

	// force=true forces reading from the DB
	retrievedRows, err := dmesgChecker.GetTableRows(true)
	if err != nil {
		t.Fatalf("reading the inserted data should not return an error, got: %v", err)
	}
	if len(retrievedRows) != 1 {
		t.Fatalf("should read 1 row, got %d rows", len(retrievedRows))
	}
	assert.Equal(t, "2703", retrievedRows[0].ErrorCode, "ErrorCode should be 2703")
	assert.Equal(t, "0001:0b:00", retrievedRows[0].DevPciId, "DevPciId should match")
	assert.Equal(t, dbpkg.TableRowStatusUnfixed, retrievedRows[0].Status, "Status should be UnFixed")
}

// TestDmesgChecker_GetTableRows_CacheHit verifies that with force=false and a non-nil cache, the cached data is returned directly without querying the DB.
func TestDmesgChecker_GetTableRows_CacheHit(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)

	// Manually prefill the cache (no such data in the DB)
	cachedRow := &dbpkg.DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		ErrorCode: "896",
		DevPciId:  "0000:d7:00",
	}
	dmesgChecker.rows = []*dbpkg.DmesgTableRow{cachedRow}

	// force=false should hit the cache
	retrievedRows, err := dmesgChecker.GetTableRows(false)
	if err != nil {
		t.Fatalf("reading from the cache should not return an error, got: %v", err)
	}
	if len(retrievedRows) != 1 {
		t.Fatalf("1 row in cache, expected 1 row returned, got %d rows", len(retrievedRows))
	}
	assert.Equal(t, "896", retrievedRows[0].ErrorCode, "should return the ErrorCode from the cache")
}

// TestDmesgChecker_GetTableRows_ForceRefresh verifies force=true ignores the cache and re-reads from the DB.
func TestDmesgChecker_GetTableRows_ForceRefresh(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)

	// Put an "old" ErrorCode in the cache and different new data in the DB
	dmesgChecker.rows = []*dbpkg.DmesgTableRow{
		{ErrorCode: "old-cached-code"},
	}

	freshRow := &dbpkg.DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		Status:    dbpkg.TableRowStatusUnfixed,
		DevType:   specs.DeviceTypePPU,
		ErrorCode: "16257",
		DevPciId:  "0001:03:00",
		Message:   "fresh db row",
	}
	insertTestDmesgRow(t, sqlDB, dmesgChecker.table, freshRow)

	// force=true should skip the cache and return the DB data
	retrievedRows, err := dmesgChecker.GetTableRows(true)
	if err != nil {
		t.Fatalf("force refresh should not return an error, got: %v", err)
	}
	if len(retrievedRows) != 1 {
		t.Fatalf("should read 1 row from the DB, got %d rows", len(retrievedRows))
	}
	assert.Equal(t, "16257", retrievedRows[0].ErrorCode, "should return the ErrorCode from the DB, not the old value from the cache")
}

// TestDmesgChecker_GetTableRows_NilCacheTriggersDB verifies a nil cache (non-force) also triggers a DB query.
func TestDmesgChecker_GetTableRows_NilCacheTriggersDB(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)
	dmesgChecker.rows = nil // explicitly set to nil

	retrievedRows, err := dmesgChecker.GetTableRows(false)
	if err != nil {
		t.Fatalf("a nil cache triggering a DB query should not error, got: %v", err)
	}
	assert.Empty(t, retrievedRows, "an empty DB should return an empty slice")
}

// TestDmesgChecker_GetTableRows_MultipleRows verifies all inserted rows can be read back.
func TestDmesgChecker_GetTableRows_MultipleRows(t *testing.T) {
	sqlDB, cleanupFunc := createTempSQLiteDB(t)
	defer cleanupFunc()

	dmesgChecker := createDmesgCheckerWithDB(t, sqlDB)

	baseTimestamp := time.Now().Unix()
	testRowsToInsert := []*dbpkg.DmesgTableRow{
		{
			Timestamp: baseTimestamp,
			Type:      dbpkg.DmesgTableRowTypePpuXid,
			Status:    dbpkg.TableRowStatusUnfixed,
			DevType:   specs.DeviceTypePPU,
			ErrorCode: "2703",
			DevPciId:  "0001:0b:00",
			Message:   "engine fault",
		},
		{
			Timestamp: baseTimestamp - 10,
			Type:      dbpkg.DmesgTableRowTypePpuXid,
			Status:    dbpkg.TableRowStatusUnfixed,
			DevType:   specs.DeviceTypePPU,
			ErrorCode: "4997",
			DevPciId:  "0000:d7:00",
			Message:   "PS0 2-bit uncorrected ECC error detected",
		},
	}

	for _, rowToInsert := range testRowsToInsert {
		insertTestDmesgRow(t, sqlDB, dmesgChecker.table, rowToInsert)
	}

	retrievedRows, err := dmesgChecker.GetTableRows(true)
	if err != nil {
		t.Fatalf("multi-row query should not error, got: %v", err)
	}
	assert.Len(t, retrievedRows, 2, "should read 2 rows")
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgChecker.getMatchedDevice()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgChecker_getMatchedDevice_UUIDMatch verifies a device is matched correctly via its UUID.
func TestDmesgChecker_getMatchedDevice_UUIDMatch(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	ppuDevice := specs.Device{
		Id:   specs.DeviceId("0"),
		Type: specs.DeviceTypePPU,
		UUID: "PPU-abc123def456",
	}
	deviceListMap := map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{ppuDevice},
		},
	}

	tableRow := &dbpkg.DmesgTableRow{
		DevType:  specs.DeviceTypePPU,
		DevId:    specs.DeviceId("PPU-abc123def456"),
		DevPciId: "0000:00:00",
	}

	matchedDevice := dmesgChecker.getMatchedDevice(tableRow, deviceListMap)
	if matchedDevice == nil {
		t.Fatal("a UUID match should return a non-nil device")
	}
	assert.Equal(t, specs.DeviceId("0"), matchedDevice.Id, "the matched device Id should be 0")
	assert.Equal(t, specs.DeviceTypePPU, matchedDevice.Type)
}

// TestDmesgChecker_getMatchedDevice_PCIMatch verifies a device is matched correctly via its PCI address.
func TestDmesgChecker_getMatchedDevice_PCIMatch(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	pciAddr := specs.NewPCI("0001:0b:00")
	ppuDevice := specs.Device{
		Id:   specs.DeviceId("1"),
		Type: specs.DeviceTypePPU,
		UUID: "PPU-xxxxxxxx",
		PCI:  *pciAddr,
	}
	deviceListMap := map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{ppuDevice},
		},
	}

	tableRow := &dbpkg.DmesgTableRow{
		DevType:  specs.DeviceTypePPU,
		DevId:    "PPU-yyyyyyyy", // UUID does not match; matched via PCI
		DevPciId: "0001:0b:00",
	}

	matchedDevice := dmesgChecker.getMatchedDevice(tableRow, deviceListMap)
	if matchedDevice == nil {
		t.Fatal("a PCI match should return a non-nil device")
	}
	assert.Equal(t, specs.DeviceId("1"), matchedDevice.Id, "the matched device Id should be 1")
}

// TestDmesgChecker_getMatchedDevice_NoMatch verifies nil is returned when neither UUID nor PCI matches.
func TestDmesgChecker_getMatchedDevice_NoMatch(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	ppuDevice := specs.Device{
		Id:   specs.DeviceId("0"),
		Type: specs.DeviceTypePPU,
		UUID: "PPU-known-uuid",
	}
	deviceListMap := map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{ppuDevice},
		},
	}

	tableRow := &dbpkg.DmesgTableRow{
		DevType:  specs.DeviceTypePPU,
		DevId:    "PPU-unknown-uuid",
		DevPciId: "ffff:ff:ff",
	}

	matchedDevice := dmesgChecker.getMatchedDevice(tableRow, deviceListMap)
	assert.Nil(t, matchedDevice, "should return nil when neither UUID nor PCI matches")
}

// TestDmesgChecker_getMatchedDevice_WrongDeviceType verifies nil is returned when the device type does not match.
func TestDmesgChecker_getMatchedDevice_WrongDeviceType(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	ppuDevice := specs.Device{
		Id:   specs.DeviceId("0"),
		Type: specs.DeviceTypePPU,
		UUID: "PPU-abc123",
	}
	// The device list contains only PPU type
	deviceListMap := map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {
			Type:    specs.DeviceTypePPU,
			Devices: []specs.Device{ppuDevice},
		},
	}

	// The row's DevType is inconsistent with the PPU type in the list
	tableRow := &dbpkg.DmesgTableRow{
		DevType: specs.DeviceType("nic"),
		DevId:   "PPU-abc123",
	}

	matchedDevice := dmesgChecker.getMatchedDevice(tableRow, deviceListMap)
	assert.Nil(t, matchedDevice, "should return nil when the device type does not match")
}

// TestDmesgChecker_getMatchedDevice_EmptyDeviceList verifies nil is returned for an empty device list.
func TestDmesgChecker_getMatchedDevice_EmptyDeviceList(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	tableRow := &dbpkg.DmesgTableRow{
		DevType:  specs.DeviceTypePPU,
		DevId:    "PPU-abc123",
		DevPciId: "0001:0b:00",
	}

	matchedDevice := dmesgChecker.getMatchedDevice(tableRow, map[specs.DeviceType]*specs.DeviceList{})
	assert.Nil(t, matchedDevice, "should return nil for an empty device list")
}

// ─────────────────────────────────────────────────────────────────────────────
// DmesgChecker.buildCheckingItem()
// ─────────────────────────────────────────────────────────────────────────────

// TestDmesgChecker_buildCheckingItem_FixedStatusReturnsNil verifies a row with Fixed status returns nil directly.
func TestDmesgChecker_buildCheckingItem_FixedStatusReturnsNil(t *testing.T) {
	dmesgChecker := NewDmesgChecker()
	dmesgChecker.logger = logr.Discard()

	fixedRow := &dbpkg.DmesgTableRow{
		Timestamp: time.Now().Unix(),
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		Status:    dbpkg.TableRowStatusFixed, // already fixed; should be skipped
		ErrorCode: "2703",
		DevPciId:  "0001:0b:00",
	}

	resultItem := dmesgChecker.buildCheckingItem(
		fixedRow,
		[]*specs.CheckingItem{},
		[]string{},
		map[specs.DeviceType]*specs.DeviceList{},
	)
	assert.Nil(t, resultItem, "a Fixed row should return nil")
}
