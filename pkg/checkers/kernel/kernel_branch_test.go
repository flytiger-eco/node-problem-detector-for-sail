// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package kernel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
)

// TestKernelChecker_Run_ReadDirEntries_Branches covers in checker.go:
//   - entry is not a directory → continue(89)
//   - entry name == runningKernel → continue(93)
//
// Triggered by placing a regular file and a directory named the same as runningKernel under modulesBasePath.
func TestKernelChecker_Run_ReadDirEntries_Branches(t *testing.T) {
	base := t.TempDir()
	// 1) A regular file (not a directory) → triggers the !entry.IsDir() continue
	if err := os.WriteFile(filepath.Join(base, "a-regular-file"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	// 2) A directory named the same as runningKernel → triggers the kernelVersion==runningKernel continue
	if err := os.MkdirAll(filepath.Join(base, "6.6.0"), 0755); err != nil {
		t.Fatal(err)
	}
	// 3) Other kernel version directories (no alixpu module) → findModuleInDir traversal returns false
	if err := os.MkdirAll(filepath.Join(base, "5.10.0"), 0755); err != nil {
		t.Fatal(err)
	}

	// No module under the current kernel 6.6.0 directory → alixpuInRunning is false, enter the ReadDir loop
	p := gomonkey.ApplyFunc(getCurrentKernel, func() (string, error) { return "6.6.0", nil })
	defer p.Reset()

	k := newKChecker(base)
	acceptor := &framework.Acceptor{}
	// No panic and the traversal completes (both continue branches covered)
	_ = k.Run(checking.GetAllCheckingItems(), nil, nil, acceptor)
}
