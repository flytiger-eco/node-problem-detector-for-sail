// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package k8snode

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func fakeClientWithNode(name string, cap, alloc int64) client.Client {
	return fakeClientWithNodeResource(name, "example.com/ppu", cap, alloc)
}

func fakeClientWithNodeResource(name, resourceName string, cap, alloc int64) client.Client {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: corev1.NodeStatus{
			Capacity:    corev1.ResourceList{corev1.ResourceName(resourceName): *resource.NewQuantity(cap, resource.DecimalSI)},
			Allocatable: corev1.ResourceList{corev1.ResourceName(resourceName): *resource.NewQuantity(alloc, resource.DecimalSI)},
		},
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build()
}

func newK8sChecker(cli client.Client) *K8sNodeChecker {
	k := NewK8sNodeChecker()
	// The test sets the resource name explicitly (the production default is neutralized to empty, configured by the deployer)
	k.resourceName = "example.com/ppu"
	k.logger = logr.Discard()
	k.handler = &framework.Handler{Cache: framework.NewCache(), Client: cli}
	k.lock = &sync.Mutex{}
	return k
}

func ppuList(n int) map[specs.DeviceType]*specs.DeviceList {
	devs := make([]specs.Device, n)
	for i := range devs {
		devs[i] = specs.Device{Type: specs.DeviceTypePPU}
	}
	return map[specs.DeviceType]*specs.DeviceList{
		specs.DeviceTypePPU: {Type: specs.DeviceTypePPU, Devices: devs},
	}
}

// ---------------------------------------------------------------------------
// Test AddCmdOptions (resource name is configurable)
// ---------------------------------------------------------------------------

func TestK8sNodeChecker_AddCmdOptions_Defaults(t *testing.T) {
	k := NewK8sNodeChecker()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	k.AddCmdOptions(flagSet)

	assert.NotNil(t, flagSet.Lookup("resource-name"))
	assert.NotNil(t, flagSet.Lookup("device-plugin-processes"))

	if err := flagSet.Parse([]string{}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	assert.Equal(t, "", k.resourceName)
	assert.Equal(t, []string{"ppu-device-plugin"}, k.devicePluginProcesses)
}

func TestK8sNodeChecker_AddCmdOptions_CustomResourceName(t *testing.T) {
	k := NewK8sNodeChecker()
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	k.AddCmdOptions(flagSet)

	if err := flagSet.Parse([]string{"--resource-name=example.com/ppu", "--device-plugin-processes=a,b"}); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	assert.Equal(t, "example.com/ppu", k.resourceName)
	assert.Equal(t, []string{"a", "b"}, k.devicePluginProcesses)

	rc := k.resourceCheck()
	assert.Equal(t, "example.com/ppu", rc.resourceName)
	assert.Equal(t, []string{"a", "b"}, rc.processNames)
	assert.Equal(t, checking.PpuResourceMismatch, rc.checkingItemID)
}

// ---------------------------------------------------------------------------
// Test isSkipped
// ---------------------------------------------------------------------------

func TestIsSkipped(t *testing.T) {
	tests := []struct {
		name     string
		itemName string
		skipped  []string
		want     bool
	}{
		{"not skipped - empty list", "PpuResourceMismatch", nil, false},
		{"not skipped - other items", "PpuResourceMismatch", []string{"Other"}, false},
		{"skipped - exact match", "PpuResourceMismatch", []string{"PpuResourceMismatch"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := framework.IsSkipped(tt.itemName, tt.skipped)
			if got != tt.want {
				t.Errorf("framework.IsSkipped(%q, %v) = %v, want %v", tt.itemName, tt.skipped, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Test getDevicePluginCheckpointFile / readCheckpoint
// ---------------------------------------------------------------------------

func TestGetDevicePluginCheckpointFile_Default(t *testing.T) {
	os.Unsetenv("DEVICE_PLUGIN_CHECKPOINT_FILE")
	if got := getDevicePluginCheckpointFile(); got != kubeletCheckpointPath {
		t.Errorf("default path = %q, want %q", got, kubeletCheckpointPath)
	}
}

func TestGetDevicePluginCheckpointFile_EnvOverride(t *testing.T) {
	t.Setenv("DEVICE_PLUGIN_CHECKPOINT_FILE", "/tmp/custom-checkpoint")
	if got := getDevicePluginCheckpointFile(); got != "/tmp/custom-checkpoint" {
		t.Errorf("env override path = %q", got)
	}
}

func TestReadCheckpoint_ValidJSON(t *testing.T) {
	cp := kubeletCheckpoint{}
	cp.Data.RegisteredDevices = map[string][]string{
		"example.com/ppu": {"0", "1", "2", "3", "4", "5", "6", "7"},
	}
	data, _ := json.Marshal(cp)

	tmpFile := filepath.Join(t.TempDir(), "checkpoint")
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVICE_PLUGIN_CHECKPOINT_FILE", tmpFile)

	checker := NewK8sNodeChecker()
	checker.logger = logr.Discard()

	result, err := checker.readCheckpoint()
	if err != nil {
		t.Fatalf("readCheckpoint() error = %v", err)
	}
	if len(result.Data.RegisteredDevices["example.com/ppu"]) != 8 {
		t.Errorf("example.com/ppu devices = %d, want 8", len(result.Data.RegisteredDevices["example.com/ppu"]))
	}
}

func TestReadCheckpoint_InvalidJSON(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "checkpoint")
	if err := os.WriteFile(tmpFile, []byte("not json"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVICE_PLUGIN_CHECKPOINT_FILE", tmpFile)

	checker := NewK8sNodeChecker()
	checker.logger = logr.Discard()

	if _, err := checker.readCheckpoint(); err == nil {
		t.Error("readCheckpoint() expected error for invalid JSON, got nil")
	}
}

func TestReadCheckpoint_FileNotExist(t *testing.T) {
	t.Setenv("DEVICE_PLUGIN_CHECKPOINT_FILE", "/nonexistent/path/checkpoint")

	checker := NewK8sNodeChecker()
	checker.logger = logr.Discard()

	if _, err := checker.readCheckpoint(); err == nil {
		t.Error("readCheckpoint() expected error for missing file, got nil")
	}
}

// ---------------------------------------------------------------------------
// Test isMismatch logic
// ---------------------------------------------------------------------------

func TestPpuResourceIsMismatch(t *testing.T) {
	isMismatch := NewK8sNodeChecker().resourceCheck().isMismatch
	tests := []struct {
		name        string
		allocatable int64
		capacity    int64
		ppuCount    int
		want        bool
	}{
		{"all normal", 8, 8, 8, false},
		{"capacity < ppuCount", 4, 4, 8, true},
		{"allocatable < capacity", 6, 8, 8, true},
		{"capacity=0 ppuCount>0", 0, 0, 8, true},
		{"single PPU normal", 1, 1, 1, false},
		{"allocatable=0 capacity=1", 0, 1, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isMismatch(tt.allocatable, tt.capacity, tt.ppuCount)
			if got != tt.want {
				t.Errorf("ppu isMismatch(%d, %d, %d) = %v, want %v",
					tt.allocatable, tt.capacity, tt.ppuCount, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Test reportFailed
// ---------------------------------------------------------------------------

func TestReportFailed_FormatsMessage(t *testing.T) {
	checker := NewK8sNodeChecker()
	checker.logger = logr.Discard()

	totalCheckingItems := []*specs.CheckingItem{
		checking.PpuResourceMismatchItem.Clone(),
	}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	data := map[string]any{
		"nodeName":       "test-node",
		"resource":       "example.com/ppu",
		"allocatable":    int64(0),
		"capacity":       int64(0),
		"ppuDeviceCount": 8,
		"message":        "example.com/ppu resource mismatch",
	}

	checker.reportFailed(totalCheckingItems, acceptor, checking.PpuResourceMismatch, data)

	if len(acceptor.CheckingItems.Failed) != 1 {
		t.Fatalf("expected 1 failed item, got %d", len(acceptor.CheckingItems.Failed))
	}

	item := acceptor.CheckingItems.Failed[0]
	if item.Status.State != specs.CheckingItemStateFailed {
		t.Errorf("state = %v, want Failed", item.Status.State)
	}

	// verify the Event message format
	if len(item.SuggestedActions.Notification.Events.Rules) > 0 {
		msg := item.SuggestedActions.Notification.Events.Rules[0].Message
		// Should contain Allocatable=0;Capacity=0;PpuDeviceCount=8;MSG=...
		expected := "Allocatable=0;Capacity=0;PpuDeviceCount=8;MSG="
		if len(msg) < len(expected) || msg[:len(expected)] != expected {
			t.Errorf("event message = %q, want prefix %q", msg, expected)
		}
	}
}

func TestReportFailed_ItemNotFound(t *testing.T) {
	checker := NewK8sNodeChecker()
	checker.logger = logr.Discard()

	totalCheckingItems := []*specs.CheckingItem{}
	acceptor := &framework.Acceptor{
		CheckingItems: &framework.CheckSummary{},
	}

	data := map[string]any{
		"allocatable":    int64(0),
		"capacity":       int64(0),
		"ppuDeviceCount": 8,
	}

	// must not panic
	checker.reportFailed(totalCheckingItems, acceptor, checking.PpuResourceMismatch, data)

	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Errorf("expected 0 failed items when item not found, got %d", len(acceptor.CheckingItems.Failed))
	}
}

// ---------------------------------------------------------------------------
// Test resourceCheck definition
// ---------------------------------------------------------------------------

func TestResourceCheckDefinition(t *testing.T) {
	// The default resource name is empty (neutralized); it takes effect once explicitly configured
	k := NewK8sNodeChecker()
	k.resourceName = "example.com/ppu"
	rc := k.resourceCheck()
	if rc.resourceName != "example.com/ppu" {
		t.Errorf("resourceName = %q", rc.resourceName)
	}
	if rc.checkingItemID != checking.PpuResourceMismatch {
		t.Errorf("checkingItemID = %q", rc.checkingItemID)
	}
	if len(rc.processNames) != 1 || rc.processNames[0] != "ppu-device-plugin" {
		t.Errorf("processNames = %v", rc.processNames)
	}
}

// ---------------------------------------------------------------------------
// Test Init / getNode / getNodeResourceValues / isAnyProcessRunning / warmupReady
// ---------------------------------------------------------------------------

func TestK8sChecker_Init(t *testing.T) {
	k := NewK8sNodeChecker()
	if err := k.Init(&framework.Handler{}, logr.Discard()); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
}

func TestK8sChecker_getNode(t *testing.T) {
	t.Run("nil-client", func(t *testing.T) {
		k := newK8sChecker(nil)
		if _, err := k.getNode(); err == nil {
			t.Fatal("a nil client should error")
		}
	})
	t.Run("success", func(t *testing.T) {
		t.Setenv("NODE_NAME", "test-node")
		k := newK8sChecker(fakeClientWithNode("test-node", 8, 8))
		node, err := k.getNode()
		if err != nil || node == nil {
			t.Fatalf("getNode should succeed: %v", err)
		}
		if node.Name != "test-node" {
			t.Fatalf("node name = %q", node.Name)
		}
	})
}

func TestK8sChecker_getNodeResourceValues(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	k := newK8sChecker(fakeClientWithNode("test-node", 8, 4))
	alloc, cap, err := k.getNodeResourceValues("example.com/ppu")
	if err != nil || cap != 8 || alloc != 4 {
		t.Fatalf("got alloc=%d cap=%d err=%v", alloc, cap, err)
	}
}

func TestK8sChecker_getNodeResourceValues_CustomResource(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	// The node only has a custom resource name → the default resource name finds nothing (0/0), the custom one is found
	k := newK8sChecker(fakeClientWithNodeResource("test-node", "example.com/ppu", 8, 8))
	alloc, cap, err := k.getNodeResourceValues("example.com/ppu")
	if err != nil || cap != 8 || alloc != 8 {
		t.Fatalf("got alloc=%d cap=%d err=%v", alloc, cap, err)
	}
}

func TestK8sChecker_isAnyProcessRunning(t *testing.T) {
	k := newK8sChecker(nil)
	t.Run("running", func(t *testing.T) {
		p := gomonkey.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return true, nil })
		defer p.Reset()
		if !k.isAnyProcessRunning([]string{"a"}) {
			t.Fatal("expected true")
		}
	})
	t.Run("not-running", func(t *testing.T) {
		p := gomonkey.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return false, nil })
		defer p.Reset()
		if k.isAnyProcessRunning([]string{"a"}) {
			t.Fatal("expected false")
		}
	})
	t.Run("error-continue", func(t *testing.T) {
		p := gomonkey.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return false, errors.New("boom") })
		defer p.Reset()
		if k.isAnyProcessRunning([]string{"a"}) {
			t.Fatal("errors should continue and return false")
		}
	})
}

func TestK8sChecker_warmupReady(t *testing.T) {
	k := newK8sChecker(nil)
	// First time -> false
	if k.warmupReady() {
		t.Fatal("the first call should return false")
	}
	// Preset a past time -> true
	k.handler.Cache.Set(cacheKeyWarmupStart, time.Now().Add(-time.Hour))
	if !k.warmupReady() {
		t.Fatal("past warm-up should return true")
	}
	// Preset a future time -> false (not yet due)
	k.handler.Cache.Set(cacheKeyWarmupStart, time.Now().Add(time.Hour))
	if k.warmupReady() {
		t.Fatal("within warm-up should return false")
	}
	// Abnormal type -> false
	k.handler.Cache.Set(cacheKeyWarmupStart, "not-a-time")
	if k.warmupReady() {
		t.Fatal("an abnormal cache type should return false")
	}
}

// ---------------------------------------------------------------------------
// Test checkResourceCapacity
// ---------------------------------------------------------------------------

func TestK8sChecker_checkResourceCapacity_Report(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	// capacity=1 < ppuCount=2 -> mismatch
	k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
	rc := k.resourceCheck()
	// Preset the first-detection time in the past, skipping debounce to report directly
	k.handler.Cache.Set(cacheKeyFirstDetectPrefix+rc.checkingItemID, time.Now().Add(-time.Hour))
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	k.checkResourceCapacity(rc, 2, checking.GetAllCheckingItems(), acceptor)
	if len(acceptor.CheckingItems.Failed) == 0 {
		t.Fatal("a mismatch past the debounce period should be reported")
	}
}

func TestK8sChecker_checkResourceCapacity_NoMismatch(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	// capacity=8 >= ppuCount=2 and allocatable==capacity -> normal
	k := newK8sChecker(fakeClientWithNode("test-node", 8, 8))
	rc := k.resourceCheck()
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	k.checkResourceCapacity(rc, 2, checking.GetAllCheckingItems(), acceptor)
	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Fatal("normal resources should not be reported")
	}
}

func TestK8sChecker_checkResourceCapacity_Branches(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	total := checking.GetAllCheckingItems()
	rc := NewK8sNodeChecker().resourceCheck()

	t.Run("first-detect-no-report", func(t *testing.T) {
		// capacity=1 < ppuCount=2 -> mismatch, but the first detection only records a timestamp
		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		k.checkResourceCapacity(rc, 2, total, acceptor)
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("the first detection should not be reported")
		}
	})
	t.Run("within-debounce", func(t *testing.T) {
		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		k.handler.Cache.Set(cacheKeyFirstDetectPrefix+rc.checkingItemID, time.Now()) // just detected
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		k.checkResourceCapacity(rc, 2, total, acceptor)
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("no report expected within the debounce window")
		}
	})
	t.Run("bad-cache-type", func(t *testing.T) {
		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		k.handler.Cache.Set(cacheKeyFirstDetectPrefix+rc.checkingItemID, "not-a-time")
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		k.checkResourceCapacity(rc, 2, total, acceptor)
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("an abnormal cache type should be reset and not reported")
		}
	})
}

// ---------------------------------------------------------------------------
// Test Run
// ---------------------------------------------------------------------------

func TestK8sChecker_Run(t *testing.T) {
	t.Setenv("NODE_NAME", "test-node")
	checkpointJSON := `{"Data":{"RegisteredDevices":{"example.com/ppu":["dev0"]}}}`

	t.Run("no-ppu", func(t *testing.T) {
		k := newK8sChecker(nil)
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		if res := k.Run(nil, nil, map[specs.DeviceType]*specs.DeviceList{}, acceptor); res != nil {
			t.Fatalf("no PPUs should return nil, got %+v", res)
		}
	})

	t.Run("checkpoint-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return nil, errors.New("no file") })
		defer p.Reset()
		k := newK8sChecker(nil)
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		if res := k.Run(nil, nil, ppuList(2), acceptor); res != nil {
			t.Fatalf("a checkpoint read failure should return nil, got %+v", res)
		}
	})

	t.Run("full-mismatch-report", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(path string) ([]byte, error) {
			if strings.Contains(path, "checkpoint") {
				return []byte(checkpointJSON), nil
			}
			return nil, errors.New("other")
		})
		defer p.Reset()
		p.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return true, nil })

		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1)) // capacity=1 < 2 -> mismatch
		// Preset warm-up and first-detection times in the past, going straight to reporting
		k.handler.Cache.Set(cacheKeyWarmupStart, time.Now().Add(-time.Hour))
		k.handler.Cache.Set(cacheKeyFirstDetectPrefix+checking.PpuResourceMismatch, time.Now().Add(-time.Hour))
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		if res := k.Run(checking.GetAllCheckingItems(), nil, ppuList(2), acceptor); res != nil {
			t.Fatalf("Run should return nil, got %+v", res)
		}
		if len(acceptor.CheckingItems.Failed) == 0 {
			t.Fatal("the resource mismatch should be reported")
		}
	})

	t.Run("warmup-not-ready", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(path string) ([]byte, error) {
			if strings.Contains(path, "checkpoint") {
				return []byte(checkpointJSON), nil
			}
			return nil, errors.New("other")
		})
		defer p.Reset()
		p.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return true, nil })
		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		// Without preset warm-up -> warmupReady returns false on the first call, Run returns early
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		k.Run(checking.GetAllCheckingItems(), nil, ppuList(2), acceptor)
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("no report expected before warm-up completes")
		}
	})

	t.Run("skipped-item-no-report", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(path string) ([]byte, error) {
			if strings.Contains(path, "checkpoint") {
				return []byte(checkpointJSON), nil
			}
			return nil, errors.New("other")
		})
		defer p.Reset()
		p.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return true, nil })

		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		// The checking item is disabled → activeChecks is empty, return early
		skipped := []string{checking.PpuResourceMismatch}
		if res := k.Run(checking.GetAllCheckingItems(), skipped, ppuList(2), acceptor); res != nil {
			t.Fatalf("an empty activeChecks should return nil, got %+v", res)
		}
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("a disabled checking item should not be reported")
		}
	})

	t.Run("process-not-running-no-report", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(path string) ([]byte, error) {
			if strings.Contains(path, "checkpoint") {
				return []byte(checkpointJSON), nil
			}
			return nil, errors.New("other")
		})
		defer p.Reset()
		p.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return false, nil })

		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		if res := k.Run(checking.GetAllCheckingItems(), nil, ppuList(2), acceptor); res != nil {
			t.Fatalf("a non-running process should return nil, got %+v", res)
		}
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("no report expected when the device plugin process is not running")
		}
	})

	t.Run("resource-not-registered-no-report", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(path string) ([]byte, error) {
			if strings.Contains(path, "checkpoint") {
				return []byte(`{"Data":{"RegisteredDevices":{"rdma/hca":["0"]}}}`), nil
			}
			return nil, errors.New("other")
		})
		defer p.Reset()
		p.ApplyFunc(utils.IsProcessRunning, func(string) (bool, error) { return true, nil })

		k := newK8sChecker(fakeClientWithNode("test-node", 1, 1))
		acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
		if res := k.Run(checking.GetAllCheckingItems(), nil, ppuList(2), acceptor); res != nil {
			t.Fatalf("an unregistered resource should return nil, got %+v", res)
		}
		if len(acceptor.CheckingItems.Failed) != 0 {
			t.Fatal("a resource not registered in the checkpoint should not be reported")
		}
	})
}
