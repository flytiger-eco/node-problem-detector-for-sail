// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package kernel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

var CheckerName specs.CheckerName = "kernel"

type KernelChecker struct {
	handler         *framework.Handler
	logger          logr.Logger
	lock            *sync.Mutex
	modulesBasePath string
}

func NewKernelChecker() *KernelChecker {
	return &KernelChecker{
		lock:            &sync.Mutex{},
		modulesBasePath: "/lib/modules",
	}
}

func (k *KernelChecker) AddCmdOptions(f *pflag.FlagSet) {
	f.StringVar(&k.modulesBasePath, "modules-base-path", k.modulesBasePath, "Base path for kernel modules directory")
}

func (k *KernelChecker) Init(handler *framework.Handler, logger logr.Logger) error {
	k.logger = logger
	k.handler = handler
	return nil
}

func (k *KernelChecker) Run(totalCheckingItems []*specs.CheckingItem, skippedCheckingItems []string, deviceList map[specs.DeviceType]*specs.DeviceList, acceptor *framework.Acceptor) *specs.Result {
	k.lock.Lock()
	defer k.lock.Unlock()

	k.logger.V(5).Info("run kernel checker")

	// Get current kernel version
	runningKernel, err := getCurrentKernel()
	if err != nil {
		return &specs.Result{
			State:   specs.Failed,
			Error:   err,
			Message: "failed to get current kernel version",
		}
	}

	k.logger.V(5).Info("current kernel version", "kernel", runningKernel)

	// Check whether the running kernel directory has the alixpu main module
	runningKernelDir := filepath.Join(k.modulesBasePath, runningKernel)
	alixpuInRunning := k.findModuleInDir(runningKernelDir, "alixpu.ko*", isAlixpuKo)

	k.logger.V(5).Info("modules in running kernel dir",
		"runningKernelDir", runningKernelDir,
		"alixpu.found", alixpuInRunning)

	// If the alixpu module already exists under the running kernel directory, there is no mismatch
	if alixpuInRunning {
		return nil
	}

	// Check other kernel directories for the alixpu module (meaning it is installed but does not match the current kernel)
	alixpuElsewhere := ""

	entries, err := os.ReadDir(k.modulesBasePath)
	if err != nil {
		k.logger.V(2).Info("cannot read modules base path", "path", k.modulesBasePath, "error", err)
		return nil
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		kernelVersion := entry.Name()
		if kernelVersion == runningKernel {
			continue // already checked
		}
		kernelDir := filepath.Join(k.modulesBasePath, kernelVersion)

		if k.findModuleInDir(kernelDir, "alixpu.ko*", isAlixpuKo) {
			alixpuElsewhere = kernelVersion
			break
		}
	}

	k.logger.V(5).Info("module mismatch check",
		"alixpu.inRunning", alixpuInRunning, "alixpu.elsewhere", alixpuElsewhere)

	// alixpu.ko is not in the current kernel directory but exists in another → mismatch (PPU driver unavailable after kernel upgrade)
	if alixpuElsewhere != "" && !framework.IsSkipped(checking.AlixpuKernelModuleMismatch, skippedCheckingItems) {
		k.reportFailed(totalCheckingItems, acceptor, checking.AlixpuKernelModuleMismatch, map[string]any{
			"currentKernel": runningKernel,
			"driverKernel":  alixpuElsewhere,
			"module":        "alixpu.ko",
			"message":       "alixpu.ko found but not matching current running kernel",
		})
	}

	return nil
}

// findModuleInDir looks for the module under the given directory
func (k *KernelChecker) findModuleInDir(dir string, desc string, matchFn func(string) bool) bool {
	found := false
	filepath.Walk(dir, func(filePath string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if matchFn(info.Name()) {
			found = true
			k.logger.V(5).Info("found module", "module", desc, "path", filePath)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func (k *KernelChecker) reportFailed(totalCheckingItems []*specs.CheckingItem, acceptor *framework.Acceptor, checkName string, data map[string]any) {
	for _, item := range totalCheckingItems {
		if item.Name == checkName {
			cpy := item.Clone()
			cpy.Status.State = specs.CheckingItemStateFailed
			cpy.Status.Data = data

			// Format the event/condition message in the standard format: CurrentKernel=X;DriverKernel=Y;Module=Z;MSG=...
			prefix := fmt.Sprintf("CurrentKernel=%v;DriverKernel=%v;Module=%v",
				data["currentKernel"], data["driverKernel"], data["module"])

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

// getCurrentKernel returns the running kernel release, read directly from
// /proc/sys/kernel/osrelease instead of shelling out to uname: the release
// image intentionally ships a minimal binary set that does not include
// coreutils. The content is identical to `uname -r`.
func getCurrentKernel() (string, error) {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return "", fmt.Errorf("read /proc/sys/kernel/osrelease: %w", err)
	}
	kernel := strings.TrimSpace(string(data))
	if kernel == "" {
		return "", fmt.Errorf("/proc/sys/kernel/osrelease is empty")
	}
	return kernel, nil
}

// isAlixpuKo checks if the filename matches the alixpu main module (alixpu.ko)
// with optional compression suffix (.xz/.zst/.gz).
// Only the main module matches: companion modules like alixpu_peermem.ko / alixpu-vgpu-vfio.ko are not used for the decision.
func isAlixpuKo(name string) bool {
	return name == "alixpu.ko" || name == "alixpu.ko.xz" || name == "alixpu.ko.zst" || name == "alixpu.ko.gz"
}
