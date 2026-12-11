// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package k8snode

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var CheckerName specs.CheckerName = "k8snode"

const kubeletCheckpointPath = "/var/lib/kubelet/device-plugins/kubelet_internal_checkpoint"

// The default extended resource name to check: empty by default (no platform domain hardcoded),
// Configured by the deployer via --k8snode.ResourceName to the cluster's actual resource name; the check is skipped when empty.
const (
	defaultResourceName = ""
)

// resourceCheckDef defines a PPU resource check: which resource to look for in checkpoint/node capacity,
// which process must be running, and which checking item to report on failure.
// PPU resource mismatch detection scenarios and decision logic:
// Scenarios that need an event:
//
//	(1) We produce an isolate file to notify the device plugin to isolate → capacity=ppuCount, allocatable<capacity
//	(2) The device plugin isolates on its own health event watching → capacity=ppuCount, allocatable<capacity
//	(3) The device plugin loses its gRPC connection to kubelet → capacity may drop to 0 or an abnormal value
//	(4) The device plugin reports abnormal resources → capacity<ppuCount
//
// Scenarios that must not report an event:
//
//	(5) The device plugin restarts briefly → resources are transiently abnormal but recover quickly
//
// Decision condition: capacity < ppuDeviceCount || allocatable < capacity
// Debounce: after the first anomaly detection, wait 60s for a second confirmation; do not report if recovered (filters scenario 5)
type resourceCheckDef struct {
	resourceName   string   // e.g. "example.com/ppu" (configured by the deployer to the cluster's actual resource name)
	processNames   []string // any one running means device plugin is active
	checkingItemID string   // e.g. checking.PpuResourceMismatch
	// isMismatch decision function: takes allocatable, capacity, ppuCount; returns true for abnormal
	isMismatch func(allocatable, capacity int64, ppuCount int) bool
}

// Second-confirmation wait time, filtering transient anomalies from brief device plugin restarts
const recheckDelay = 60 * time.Second

// warmupDelay waits for the extended resource to finish registering in the api-server (avoiding false positives during the restart window).
// Implemented non-blockingly via a cache; never sleeps while holding the lock.
const warmupDelay = 10 * time.Second

// cache key prefix, used to persist first-detection/warm-up timestamps.
const (
	cacheKeyWarmupStart       = "k8snode:warmup_start"
	cacheKeyFirstDetectPrefix = "k8snode:first_detect:"
)

// kubeletCheckpoint represents the structure of kubelet_internal_checkpoint JSON
type kubeletCheckpoint struct {
	Data struct {
		RegisteredDevices map[string][]string `json:"RegisteredDevices"`
	} `json:"Data"`
}

type K8sNodeChecker struct {
	handler *framework.Handler
	logger  logr.Logger
	lock    *sync.Mutex
	// resourceName is the extended resource name to check, configurable via --k8snode.ResourceName.
	resourceName string
	// devicePluginProcesses is the list of PPU device plugin process names; any one running means the plugin is alive.
	devicePluginProcesses []string
}

func NewK8sNodeChecker() *K8sNodeChecker {
	return &K8sNodeChecker{
		lock:                  &sync.Mutex{},
		resourceName:          defaultResourceName,
		devicePluginProcesses: []string{"ppu-device-plugin"},
	}
}

func (k *K8sNodeChecker) AddCmdOptions(f *pflag.FlagSet) {
	f.StringVar(&k.resourceName, "resource-name", k.resourceName, "Specify the extended resource name to check on node capacity/allocatable")
	f.StringSliceVar(&k.devicePluginProcesses, "device-plugin-processes", k.devicePluginProcesses, "Specify the device plugin process names; any one running means device plugin is active")
}

func (k *K8sNodeChecker) Init(handler *framework.Handler, logger logr.Logger) error {
	k.logger = logger
	k.handler = handler
	return nil
}

// buildResourceCheck builds the resource check definition from the current configuration.
func (k *K8sNodeChecker) resourceCheck() resourceCheckDef {
	return resourceCheckDef{
		resourceName:   k.resourceName,
		processNames:   k.devicePluginProcesses,
		checkingItemID: checking.PpuResourceMismatch,
		isMismatch: func(allocatable, capacity int64, ppuCount int) bool {
			return capacity < int64(ppuCount) || allocatable < capacity
		},
	}
}

func (k *K8sNodeChecker) Run(totalCheckingItems []*specs.CheckingItem, skippedCheckingItems []string, deviceList map[specs.DeviceType]*specs.DeviceList, acceptor *framework.Acceptor) *specs.Result {
	k.lock.Lock()
	defer k.lock.Unlock()

	k.logger.V(5).Info("run k8snode checker")

	if k.resourceName == "" {
		k.logger.V(5).Info("resource name not configured, skip ppu resource check")
		return nil
	}

	// Get the total number of PPU devices in the deviceList
	ppuDeviceCount := 0
	if ppuList, ok := deviceList[specs.DeviceTypePPU]; ok && ppuList != nil {
		ppuDeviceCount = len(ppuList.Devices)
	}
	if ppuDeviceCount == 0 {
		k.logger.V(5).Info("no PPU devices in deviceList, skip ppu resource check")
		return nil
	}

	// Read the kubelet checkpoint
	checkpoint, err := k.readCheckpoint()
	if err != nil {
		k.logger.V(5).Info("cannot read kubelet checkpoint, skip resource checks", "error", err)
		return nil
	}

	// Pre-check: only count resources whose process is running and resource registered
	var activeChecks []resourceCheckDef
	rc := k.resourceCheck()
	switch {
	case framework.IsSkipped(rc.checkingItemID, skippedCheckingItems):
		k.logger.V(5).Info("checking item skipped by config", "item", rc.checkingItemID, "resource", rc.resourceName)
	case !k.isAnyProcessRunning(rc.processNames):
		k.logger.V(5).Info("none of the processes running, skip resource check", "processes", rc.processNames, "resource", rc.resourceName)
	default:
		if _, exists := checkpoint.Data.RegisteredDevices[rc.resourceName]; !exists {
			k.logger.V(5).Info("resource not registered in kubelet checkpoint, skip", "resource", rc.resourceName)
			break
		}
		activeChecks = append(activeChecks, rc)
	}
	if len(activeChecks) == 0 {
		// Clear the warm-up timestamp when there are no active checks; the warm-up process restarts when active checks reappear
		k.handler.Cache.Delete(cacheKeyWarmupStart)
		k.logger.V(5).Info("no active resource checks, skip")
		return nil
	}

	// Warm-up phase: use the cache to persist the time active checks were first seen,
	// Defer the warmupDelay check to the next scheduling cycle, avoiding a blocking sleep.
	if !k.warmupReady() {
		return nil
	}

	// Check resources one by one (checkResourceCapacity internally uses a cache for non-blocking double-confirmation)
	for _, rc := range activeChecks {
		k.checkResourceCapacity(rc, ppuDeviceCount, totalCheckingItems, acceptor)
	}

	return nil
}

// warmupReady implements non-blocking warm-up waiting via the cache. The first call records the start time and returns false,
// Subsequent calls check whether warmupDelay has elapsed. The whole process never sleeps while holding the lock.
func (k *K8sNodeChecker) warmupReady() bool {
	cached, ok := k.handler.Cache.Get(cacheKeyWarmupStart)
	if !ok {
		k.handler.Cache.Set(cacheKeyWarmupStart, time.Now())
		k.logger.V(5).Info("warmup started, will perform resource check on next cycle", "delay", warmupDelay)
		return false
	}
	startedAt, isTime := cached.(time.Time)
	if !isTime {
		// cache content is abnormal; reset and wait for the next cycle
		k.handler.Cache.Set(cacheKeyWarmupStart, time.Now())
		return false
	}
	if elapsed := time.Since(startedAt); elapsed < warmupDelay {
		k.logger.V(5).Info("warmup not yet complete, skip this cycle",
			"elapsed", elapsed, "delay", warmupDelay)
		return false
	}
	return true
}

// checkResourceCapacity checks whether Node resources meet expectations, using a cache for non-blocking double-confirmation debouncing
func (k *K8sNodeChecker) checkResourceCapacity(rc resourceCheckDef, ppuDeviceCount int, totalCheckingItems []*specs.CheckingItem, acceptor *framework.Acceptor) {
	allocatable, capacity, err := k.getNodeResourceValues(rc.resourceName)
	if err != nil {
		k.logger.V(3).Info("cannot get node resource values, skip check", "resource", rc.resourceName, "error", err)
		return
	}

	k.logger.V(5).Info("resource check",
		"resource", rc.resourceName,
		"allocatable", allocatable,
		"capacity", capacity,
		"ppuDeviceCount", ppuDeviceCount)

	cacheEntryID := cacheKeyFirstDetectPrefix + rc.checkingItemID

	if !rc.isMismatch(allocatable, capacity, ppuDeviceCount) {
		// Resource normal: clear any previously recorded first-detection timestamp (recovered or transient anomaly)
		k.handler.Cache.Delete(cacheEntryID)
		return
	}

	// Mismatch detected: persist the first-detection time via the cache, confirm again next cycle
	cached, ok := k.handler.Cache.Get(cacheEntryID)
	if !ok {
		k.handler.Cache.Set(cacheEntryID, time.Now())
		k.logger.V(3).Info("first detection of resource mismatch, will recheck on next cycle",
			"resource", rc.resourceName, "delay", recheckDelay)
		return
	}

	firstDetect, isTime := cached.(time.Time)
	if !isTime {
		// cache content is abnormal; reset and wait for the next cycle
		k.handler.Cache.Set(cacheEntryID, time.Now())
		return
	}

	if elapsed := time.Since(firstDetect); elapsed < recheckDelay {
		k.logger.V(5).Info("within recheck debounce window, waiting for next cycle",
			"resource", rc.resourceName, "elapsed", elapsed, "delay", recheckDelay)
		return
	}

	// Debounce period elapsed and it is still a mismatch — report and keep the cache (avoid repeatedly resetting the timestamp during a persistent anomaly)
	k.reportFailed(totalCheckingItems, acceptor, rc.checkingItemID, map[string]any{
		"nodeName":       utils.GetNodeName(),
		"resource":       rc.resourceName,
		"allocatable":    allocatable,
		"capacity":       capacity,
		"ppuDeviceCount": ppuDeviceCount,
		"message":        rc.resourceName + " resource mismatch",
	})
}

// getNodeResourceValues gets the allocatable and capacity values of the specified resource on the Node
func (k *K8sNodeChecker) getNodeResourceValues(resourceName string) (allocatable, capacity int64, err error) {
	node, err := k.getNode()
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get node: %w", err)
	}
	if qty, exists := node.Status.Allocatable[corev1.ResourceName(resourceName)]; exists {
		allocatable = qty.Value()
	}
	if qty, exists := node.Status.Capacity[corev1.ResourceName(resourceName)]; exists {
		capacity = qty.Value()
	}
	return allocatable, capacity, nil
}

// isAnyProcessRunning checks whether any process in the list is running
func (k *K8sNodeChecker) isAnyProcessRunning(processNames []string) bool {
	for _, proc := range processNames {
		isRunning, err := utils.IsProcessRunning(proc)
		if err != nil {
			k.logger.Error(err, "failed to check process", "process", proc)
			continue
		}
		if isRunning {
			return true
		}
	}
	return false
}

// readCheckpoint reads and parses the kubelet checkpoint file
func (k *K8sNodeChecker) readCheckpoint() (*kubeletCheckpoint, error) {
	data, err := os.ReadFile(getDevicePluginCheckpointFile())
	if err != nil {
		return nil, err
	}

	var checkpoint kubeletCheckpoint
	if err := json.Unmarshal(data, &checkpoint); err != nil {
		return nil, err
	}

	k.logger.V(5).Info("kubelet checkpoint loaded",
		"registeredResources", len(checkpoint.Data.RegisteredDevices))
	return &checkpoint, nil
}

// getNode fetches the current Node object via the k8s client, retrying up to 3 times
func (k *K8sNodeChecker) getNode() (*corev1.Node, error) {
	cli := k.handler.Client
	if cli == nil {
		return nil, fmt.Errorf("kubernetes client not available")
	}

	nodeName := utils.GetNodeName()
	if nodeName == "" {
		return nil, fmt.Errorf("node name not available")
	}

	var lastErr error
	for i := 0; i < 3; i++ {
		node := &corev1.Node{}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := cli.Get(ctx, client.ObjectKey{Name: nodeName}, node, &client.GetOptions{
			Raw: &metav1.GetOptions{ResourceVersion: "0"},
		})
		cancel()
		if err == nil {
			return node, nil
		}
		lastErr = err
		k.logger.V(5).Info("failed to get node, retrying", "attempt", i+1, "error", err)
		time.Sleep(3 * time.Second)
	}
	return nil, fmt.Errorf("failed to get node %s after 3 retries: %v", nodeName, lastErr)
}

func (k *K8sNodeChecker) reportFailed(totalCheckingItems []*specs.CheckingItem, acceptor *framework.Acceptor, checkName string, data map[string]any) {
	for _, item := range totalCheckingItems {
		if item.Name == checkName {
			cpy := item.Clone()
			cpy.Status.State = specs.CheckingItemStateFailed
			cpy.Status.Data = data

			// Format the event/condition message in the standard format: Allocatable=X;Capacity=Y;PpuDeviceCount=Z;MSG=...
			prefix := fmt.Sprintf("Allocatable=%v;Capacity=%v;PpuDeviceCount=%v",
				data["allocatable"], data["capacity"], data["ppuDeviceCount"])

			for i, rule := range cpy.SuggestedActions.Notification.Events.Rules {
				cpy.SuggestedActions.Notification.Events.Rules[i].Message = fmt.Sprintf("%s;MSG=%s", prefix, rule.Message)
			}
			for i, rule := range cpy.SuggestedActions.Notification.Conditions.Rules {
				cpy.SuggestedActions.Notification.Conditions.Rules[i].Message = fmt.Sprintf("%s;MSG=%s", prefix, rule.Message)
			}

			acceptor.CheckingItems.Failed = append(acceptor.CheckingItems.Failed, cpy)
			break
		}
	}
}

func getDevicePluginCheckpointFile() string {
	v := os.Getenv("DEVICE_PLUGIN_CHECKPOINT_FILE")
	if v != "" {
		return v
	}
	return kubeletCheckpointPath
}
