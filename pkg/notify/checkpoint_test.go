// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// TestCheckpoint_Update_SameFailures_NoChange
// Verify Update returns false (no update) when the input failure items are identical to the current cache
// ---------------------------------------------------------------------------

func TestCheckpoint_Update_SameFailures_NoChange(t *testing.T) {
	checkerName := specs.CheckerName("sameChecker")
	failedItemId := specs.CheckingItemId("item-same")

	cp := NewCheckpoint("boot-test")
	// preset the cache: one failed item
	cp.items[checkerName] = map[specs.CheckingItemId]*specs.CheckingItem{
		failedItemId: {
			Id: failedItemId,
			Status: specs.CheckingItemStatus{
				State: specs.CheckingItemStateFailed,
			},
		},
	}

	// Input the exact same failure item again
	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			checkerName: {State: specs.Succeeded},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			checkerName: {
				{
					Id: failedItemId,
					Status: specs.CheckingItemStatus{
						State: specs.CheckingItemStateFailed,
					},
				},
			},
		},
	}

	updated := cp.Update(report)
	assert.False(t, updated, "an identical failure item should not trigger an update; expected Update to return false")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Update_FailuresToMoreFailures
// Verify that growing from an existing failure item to more failure items returns true
// ---------------------------------------------------------------------------

func TestCheckpoint_Update_FailuresToMoreFailures(t *testing.T) {
	checkerName := specs.CheckerName("moreFailuresChecker")

	cp := NewCheckpoint("")
	// preset the cache: one failed item
	cp.items[checkerName] = map[specs.CheckingItemId]*specs.CheckingItem{
		"item-1": {
			Id:     "item-1",
			Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed},
		},
	}

	// The input contains two failure items
	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			checkerName: {State: specs.Succeeded},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			checkerName: {
				{Id: "item-1", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
				{Id: "item-2", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
			},
		},
	}

	updated := cp.Update(report)
	assert.True(t, updated, "growing from 1 to 2 failure items should trigger an update; expected Update to return true")

	// The cache should hold both failure items
	cp.lock.Lock()
	defer cp.lock.Unlock()
	assert.Len(t, cp.items[checkerName], 2, "the cache should hold 2 failure items")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Update_SameCount_DifferentItems
// Verify that failure items with the same count but different content return true
// ---------------------------------------------------------------------------

func TestCheckpoint_Update_SameCount_DifferentItems(t *testing.T) {
	checkerName := specs.CheckerName("diffItemsChecker")

	cp := NewCheckpoint("")
	// Preset: item-old failed
	cp.items[checkerName] = map[specs.CheckingItemId]*specs.CheckingItem{
		"item-old": {
			Id:     "item-old",
			Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed},
		},
	}

	// Input: item-new failed (same count, different ID)
	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			checkerName: {State: specs.Succeeded},
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			checkerName: {
				{Id: "item-new", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
			},
		},
	}

	updated := cp.Update(report)
	assert.True(t, updated, "failure items with the same count but different IDs should trigger an update")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Update_CheckerNilResultSkipped
// Verify processing is skipped when a checker's Result in CheckerResults is nil
// ---------------------------------------------------------------------------

func TestCheckpoint_Update_CheckerNilResultSkipped(t *testing.T) {
	checkerName := specs.CheckerName("nilResultChecker")

	cp := NewCheckpoint("")

	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{
			checkerName: nil, // nil result
		},
		CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
			checkerName: {
				{Id: "item-1", Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed}},
			},
		},
	}

	updated := cp.Update(report)
	assert.False(t, updated, "no update should be triggered when CheckerResult is nil")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_SetAndIsInitialized
// Verify SetInitialized and IsInitialized work correctly
// ---------------------------------------------------------------------------

func TestCheckpoint_SetAndIsInitialized(t *testing.T) {
	cp := NewCheckpoint("test-boot-id")

	// The initial state should be uninitialized
	assert.False(t, cp.IsInitialized(), "a new Checkpoint should initially be uninitialized")

	// Should be initialized after calling SetInitialized
	cp.SetInitialized()
	assert.True(t, cp.IsInitialized(), "IsInitialized should return true after SetInitialized")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Build_SimpleReportFields
// Verify the Name, Version, BootId fields of the SimpleReport returned by Build
// ---------------------------------------------------------------------------

func TestCheckpoint_Build_SimpleReportFields(t *testing.T) {
	expectedBootId := "test-boot-id-12345"
	cp := NewCheckpoint(expectedBootId)

	simpleReport, _, _, _ := cp.Build()

	if simpleReport == nil {
		t.Fatal("Build() must not return a nil SimpleReport")
	}
	assert.Equal(t, "SailNpdReport", simpleReport.Name, "SimpleReport.Name mismatch")
	assert.Equal(t, specs.Version, simpleReport.Version, "SimpleReport.Version mismatch")
	assert.Equal(t, expectedBootId, simpleReport.BootId, "SimpleReport.BootId mismatch")
	assert.NotZero(t, simpleReport.Timestamp, "SimpleReport.Timestamp should be a non-zero timestamp")
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Build_SimpleReportItems
// Verify the SimpleReport returned by Build contains details of all failed checking items
// ---------------------------------------------------------------------------

func TestCheckpoint_Build_SimpleReportItems(t *testing.T) {
	cp := NewCheckpoint("boot-abc")

	affectedDevice := specs.AffectedDevice{ID: "device-0", Type: specs.DeviceTypePPU}
	failedItem := &specs.CheckingItem{
		Id:   "item-failed-1",
		Name: "TestFailedItem",
		Type: "GPU",
		Status: specs.CheckingItemStatus{
			State:           specs.CheckingItemStateFailed,
			Message:         "GPU error detected",
			AffectedDevices: []specs.AffectedDevice{affectedDevice},
		},
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{Enabled: false},
		},
	}

	cp.items["testChecker"] = map[specs.CheckingItemId]*specs.CheckingItem{
		"item-failed-1": failedItem,
	}

	simpleReport, _, _, _ := cp.Build()

	if simpleReport == nil {
		t.Fatal("Build() must not return a nil SimpleReport")
	}
	if len(simpleReport.Items) != 1 {
		t.Fatalf("SimpleReport.Items should contain 1 entry, got %d", len(simpleReport.Items))
	}

	item := simpleReport.Items[0]
	assert.Equal(t, failedItem.Name, item.Name, "SimpleReport.Items[0].Name mismatch")
	assert.Equal(t, failedItem.Type, item.Type, "SimpleReport.Items[0].Type mismatch")
	assert.Equal(t, specs.CheckingItemStateFailed, item.State, "SimpleReport.Items[0].State should be Failed")
	assert.Equal(t, failedItem.Status.Message, item.Message, "SimpleReport.Items[0].Message mismatch")
}

// ---------------------------------------------------------------------------
// TestBuildSimpleReport_WritesFileCorrectly
// Verify buildSimpleReport creates and writes the JSON file correctly
// ---------------------------------------------------------------------------

func TestBuildSimpleReport_WritesFileCorrectly(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "build-simple-report-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	reportFilePath := filepath.Join(tmpDir, "subdir", "report.json")

	simpleReport := &specs.SimpleReport{
		Name:      "SailNpdReport",
		Version:   specs.Version,
		BootId:    "test-boot-id",
		Timestamp: 1700000000,
		Items:     []*specs.SimpleCheckingItem{},
	}

	if err := buildSimpleReport(reportFilePath, simpleReport); err != nil {
		t.Fatalf("buildSimpleReport should not return an error, got: %v", err)
	}

	// Verify the file exists
	if _, statErr := os.Stat(reportFilePath); os.IsNotExist(statErr) {
		t.Fatalf("the report file should exist at %q, but was not found", reportFilePath)
	}

	// Verify the file content can be parsed correctly
	rawContent, readErr := os.ReadFile(reportFilePath)
	if readErr != nil {
		t.Fatalf("failed to read the report file: %v", readErr)
	}

	var parsed specs.SimpleReport
	if parseErr := json.Unmarshal(rawContent, &parsed); parseErr != nil {
		t.Fatalf("the report file content should be valid JSON, got error: %v", parseErr)
	}
	assert.Equal(t, simpleReport.Name, parsed.Name, "parsed Name mismatch")
	assert.Equal(t, simpleReport.BootId, parsed.BootId, "parsed BootId mismatch")
}

// ---------------------------------------------------------------------------
// TestNotifierConfig_AddCmdOptions_RegistersFlags
// Verify NotifierConfig.AddCmdOptions registers flags to cobra.Command correctly
// ---------------------------------------------------------------------------

func TestNotifierConfig_AddCmdOptions_RegistersFlags(t *testing.T) {
	config := &NotifierConfig{}
	cmd := &cobra.Command{
		Use: "test",
		Run: func(cmd *cobra.Command, args []string) {},
	}

	config.AddCmdOptions(cmd)

	// Verify each flag has been registered
	kubeconfigFlag := cmd.Flags().Lookup("Kubeconfig")
	assert.NotNil(t, kubeconfigFlag, "the Kubeconfig flag should be registered")

	reportFileFlag := cmd.Flags().Lookup("ReportFile")
	assert.NotNil(t, reportFileFlag, "the ReportFile flag should be registered")

}

// ---------------------------------------------------------------------------
// TestNotifierConfig_AddCmdOptions_ParseArgs
// Verify parsing arguments via cobra.Command writes NotifierConfig correctly
// ---------------------------------------------------------------------------

func TestNotifierConfig_AddCmdOptions_ParseArgs(t *testing.T) {
	config := &NotifierConfig{}
	cmd := &cobra.Command{
		Use: "test",
		Run: func(cmd *cobra.Command, args []string) {},
	}
	config.AddCmdOptions(cmd)

	// Parse arguments
	err := cmd.ParseFlags([]string{
		"--Kubeconfig=/tmp/test.kubeconfig",
		"--ReportFile=/tmp/test-report.json",
	})
	if err != nil {
		t.Fatalf("ParseFlags should not return an error, got: %v", err)
	}

	assert.Equal(t, "/tmp/test.kubeconfig", config.KubeFile, "KubeFile should match the parsed argument")
	assert.Equal(t, "/tmp/test-report.json", config.ReportFile, "ReportFile should match the parsed argument")
}

// ---------------------------------------------------------------------------
// TestNewCheckpoint_BootIdPreserved
// Verify NewCheckpoint stores the bootId field correctly
// ---------------------------------------------------------------------------

func TestNewCheckpoint_BootIdPreserved(t *testing.T) {
	testCases := []struct {
		name           string
		inputBootId    string
		expectedBootId string
	}{
		{name: "normal bootId", inputBootId: "abc-1234-def", expectedBootId: "abc-1234-def"},
		{name: "empty bootId", inputBootId: "", expectedBootId: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cp := NewCheckpoint(tc.inputBootId)
			if cp == nil {
				t.Fatal("NewCheckpoint should not return nil")
			}

			// Indirectly verify via Build that bootId was stored correctly
			simpleReport, _, _, _ := cp.Build()
			assert.Equal(t, tc.expectedBootId, simpleReport.BootId, "BootId should match the constructor argument")
		})
	}
}

// ---------------------------------------------------------------------------
// TestCheckpoint_Update_MultipleCallsSameChecker
// Verify idempotency of multiple Update calls for the same checker
// ---------------------------------------------------------------------------

func TestCheckpoint_Update_MultipleCallsSameChecker(t *testing.T) {
	checkerName := specs.CheckerName("repeatChecker")

	buildReport := func(itemIds ...specs.CheckingItemId) *specs.Report {
		items := make([]*specs.CheckingItem, 0, len(itemIds))
		for _, itemId := range itemIds {
			items = append(items, &specs.CheckingItem{
				Id:     itemId,
				Status: specs.CheckingItemStatus{State: specs.CheckingItemStateFailed},
			})
		}
		return &specs.Report{
			CheckerResults: map[specs.CheckerName]*specs.Result{
				checkerName: {State: specs.Succeeded},
			},
			CheckingItems: map[specs.CheckerName][]*specs.CheckingItem{
				checkerName: items,
			},
		}
	}

	cp := NewCheckpoint("")

	// 1st time: no failure → has failure, expect updated=true
	updated1 := cp.Update(buildReport("item-a"))
	assert.True(t, updated1, "the 1st change from nothing to something should return true")

	// 2nd time: same failure, expect updated=false
	updated2 := cp.Update(buildReport("item-a"))
	assert.False(t, updated2, "the 2nd identical failure should return false")

	// 3rd time: add a failure item, expect updated=true
	updated3 := cp.Update(buildReport("item-a", "item-b"))
	assert.True(t, updated3, "the 3rd change adding a failure item should return true")

	// 4th time: reduce to one failure item, expect updated=true
	updated4 := cp.Update(buildReport("item-a"))
	assert.True(t, updated4, "the 4th change removing a failure item should return true")
}

// ---------------------------------------------------------------------------
// TestBuildSimpleReport_InvalidDirectory
// Verify buildSimpleReport returns an error when the directory path contains invalid characters
// ---------------------------------------------------------------------------

func TestBuildSimpleReport_InvalidDirectory(t *testing.T) {
	// Use a path containing a null byte (invalid on Unix)
	invalidPath := "/tmp/\x00invalid/report.json"
	simpleReport := &specs.SimpleReport{
		Name:  "Test",
		Items: []*specs.SimpleCheckingItem{},
	}

	err := buildSimpleReport(invalidPath, simpleReport)
	assert.Error(t, err, "an invalid path should return an error")
}
