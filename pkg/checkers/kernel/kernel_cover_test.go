// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package kernel

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/shell"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

func newKChecker(base string) *KernelChecker {
	return &KernelChecker{lock: &sync.Mutex{}, logger: logr.Discard(), modulesBasePath: base}
}

func mkModule(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestKernelChecker_AddCmdOptions_Init(t *testing.T) {
	k := NewKernelChecker()
	fs := pflag.NewFlagSet("k", pflag.ContinueOnError)
	k.AddCmdOptions(fs)
	if err := k.Init(&framework.Handler{}, logr.Discard()); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
}

func TestKernelChecker_Run_NoMismatch(t *testing.T) {
	base := t.TempDir()
	mkModule(t, filepath.Join(base, "6.6.0"), "alixpu.ko")
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "6.6.0", nil })
	defer p.Reset()

	k := newKChecker(base)
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	if res := k.Run(checking.GetAllCheckingItems(), nil, nil, acceptor); res != nil {
		t.Fatalf("the alixpu module is in the current kernel; no mismatch expected: %+v", res)
	}
	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Fatal("there should be no failure items")
	}
}

func TestKernelChecker_Run_Mismatch(t *testing.T) {
	base := t.TempDir()
	// The current kernel directory exists but has no module
	if err := os.MkdirAll(filepath.Join(base, "6.6.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Another kernel directory has the module -> mismatch
	mkModule(t, filepath.Join(base, "5.0.0"), "alixpu.ko")
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "6.6.0", nil })
	defer p.Reset()

	k := newKChecker(base)
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	if res := k.Run(checking.GetAllCheckingItems(), nil, nil, acceptor); res != nil {
		t.Fatalf("Run should return nil, got %+v", res)
	}
	if len(acceptor.CheckingItems.Failed) == 0 {
		t.Fatal("the kernel module mismatch should be reported")
	}
	item := acceptor.CheckingItems.Failed[0]
	if item.Name != checking.AlixpuKernelModuleMismatch {
		t.Fatalf("the failure item should be %q, got %q", checking.AlixpuKernelModuleMismatch, item.Name)
	}
}

func TestKernelChecker_Run_Skipped(t *testing.T) {
	base := t.TempDir()
	os.MkdirAll(filepath.Join(base, "6.6.0"), 0o755)
	mkModule(t, filepath.Join(base, "5.0.0"), "alixpu.ko")
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "6.6.0", nil })
	defer p.Reset()

	k := newKChecker(base)
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	skipped := []string{checking.AlixpuKernelModuleMismatch}
	k.Run(checking.GetAllCheckingItems(), skipped, nil, acceptor)
	if len(acceptor.CheckingItems.Failed) != 0 {
		t.Fatal("no report expected when skipped")
	}
}

func TestKernelChecker_Run_GetKernelError(t *testing.T) {
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "", errors.New("boom") })
	defer p.Reset()
	k := newKChecker(t.TempDir())
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	res := k.Run(checking.GetAllCheckingItems(), nil, nil, acceptor)
	if res == nil || res.State != specs.Failed {
		t.Fatalf("a kernel version fetch failure should return Failed, got %+v", res)
	}
}

func TestKernelChecker_Run_ReadDirError(t *testing.T) {
	// modulesBasePath does not exist -> no module for the current kernel + ReadDir fails -> return nil
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "6.6.0", nil })
	defer p.Reset()
	k := newKChecker("/nonexistent-modules-base-xyz")
	acceptor := &framework.Acceptor{CheckingItems: &framework.CheckSummary{}}
	if res := k.Run(checking.GetAllCheckingItems(), nil, nil, acceptor); res != nil {
		t.Fatalf("a ReadDir failure should return nil, got %+v", res)
	}
}

func TestGetCurrentKernel(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		p := patchShellRun(shell.NewReturn().SetupMockStdout("6.6.0\n").SetupMockExitCode(0))
		defer p.Reset()
		k, err := getCurrentKernel()
		if err != nil || k != "6.6.0" {
			t.Fatalf("got k=%q err=%v", k, err)
		}
	})
	t.Run("empty", func(t *testing.T) {
		p := patchShellRun(shell.NewReturn().SetupMockStdout("").SetupMockExitCode(0))
		defer p.Reset()
		if _, err := getCurrentKernel(); err == nil {
			t.Fatal("empty output should error")
		}
	})
	t.Run("nonzero-exit", func(t *testing.T) {
		p := patchShellRun(shell.NewReturn().SetupMockExitCode(1).SetupMockExitErr("boom"))
		defer p.Reset()
		if _, err := getCurrentKernel(); err == nil {
			t.Fatal("a non-zero exit should error")
		}
	})
}

// patchShellRun stubs shell.New().Run() to return the specified Return
func patchShellRun(ret *shell.Return) *gomonkey.Patches {
	return gomonkey.ApplyMethodFunc(reflect.TypeOf(shell.New()), "Run", func() *shell.Return { return ret })
}
