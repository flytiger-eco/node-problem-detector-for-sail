// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-logr/logr"
)

// TestCopyFile_Branches covers copyFile success and src-missing error branches.
func TestCopyFile_Branches(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.so")
	if err := os.WriteFile(src, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "dst.so")
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile should succeed: %v", err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hello" {
		t.Fatal("target content is inconsistent")
	}
	// src does not exist → open fails
	if err := copyFile(filepath.Join(dir, "nope.so"), dst); err == nil {
		t.Fatal("a non-existent src should error")
	}
}

// TestResolveUsableLib_Branches covers the branches of resolveUsableLib.
func TestResolveUsableLib_Branches(t *testing.T) {
	dir := t.TempDir()
	// 1) Does not exist → false
	if _, ok := resolveUsableLib(filepath.Join(dir, "missing")); ok {
		t.Fatal("non-existence should be false")
	}
	// 2) An empty file → false
	empty := filepath.Join(dir, "empty.so")
	_ = os.WriteFile(empty, nil, 0644)
	if _, ok := resolveUsableLib(empty); ok {
		t.Fatal("an empty file should be false")
	}
	// 3) A directory → not a regular file, false
	if _, ok := resolveUsableLib(dir); ok {
		t.Fatal("a directory should be false")
	}
	// 4) A normal file → true
	good := filepath.Join(dir, "good.so")
	_ = os.WriteFile(good, []byte("x"), 0644)
	if real, ok := resolveUsableLib(good); !ok || real == "" {
		t.Fatal("a normal file should be true")
	}
}

// TestFindFirstFile_Branches covers the found and not-found branches of findFirstFile.
func TestFindFirstFile_Branches(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a")
	_ = os.MkdirAll(sub, 0755)
	_ = os.WriteFile(filepath.Join(sub, "libhgml.so"), []byte("x"), 0644)

	if got := findFirstFile([]string{dir}, "libhgml.so"); got == "" {
		t.Fatal("should find libhgml.so")
	}
	if got := findFirstFile([]string{dir}, "not-exist.so"); got != "" {
		t.Fatal("should not find a non-existent library")
	}
}

// TestPreferNodeHgmlDeps_CopiesAndSkips covers preferNodeHgmlDeps copy-success and not-found skip branches.
func TestPreferNodeHgmlDeps_CopiesAndSkips(t *testing.T) {
	nodeDir := t.TempDir()
	// Provide whitelisted libuki.so → takes the copy branch; non-whitelisted libraries missing → skipped
	_ = os.WriteFile(filepath.Join(nodeDir, "libuki.so"), []byte("real-lib"), 0644)
	_ = os.WriteFile(filepath.Join(nodeDir, "other.so"), []byte("x"), 0644)

	oldDeps := hgmlDepsDir
	hgmlDepsDir = filepath.Join(t.TempDir(), "deps")
	defer func() { hgmlDepsDir = oldDeps }()

	preferNodeHgmlDeps(logr.Discard(), []string{nodeDir})

	// libuki.so should be copied into hgmlDepsDir
	if b, err := os.ReadFile(filepath.Join(hgmlDepsDir, "libuki.so")); err != nil || string(b) != "real-lib" {
		t.Fatalf("libuki.so should be copied, err=%v", err)
	}
	// The non-whitelisted other.so must not be copied
	if _, err := os.Stat(filepath.Join(hgmlDepsDir, "other.so")); !os.IsNotExist(err) {
		t.Fatal("non-whitelisted libraries must not be copied")
	}
}

// TestCollectLibPaths_Branches covers collectLibPaths collecting libraries from primary paths and the fallback directory.
func TestCollectLibPaths_Branches(t *testing.T) {
	root := t.TempDir()
	fallback := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0644)
	_ = os.WriteFile(filepath.Join(fallback, "libhgml.so"), []byte("x"), 0644)

	libs := collectLibPaths([]string{root}, fallback, "libhgml.so")
	if len(libs) != 2 {
		t.Fatalf("should collect 2 libraries (primary+fallback), got %d", len(libs))
	}
	// the fallback library should be ordered last
	if filepath.Dir(libs[len(libs)-1]) != fallback {
		t.Fatal("the fallback library should be ordered last")
	}
}

// TestParsePpusFromProcFile_ViaTempDir covers the ReadDir/directory traversal branches via a temporary proc directory.
func TestParsePpusFromProcFile_ViaTempDir(t *testing.T) {
	base := t.TempDir()
	// A regular file (not a directory) → covers the !entry.IsDir() continue
	_ = os.WriteFile(filepath.Join(base, "a-file"), []byte("x"), 0644)
	// A PCI directory containing an information file
	pciDir := filepath.Join(base, "0000:0b:00.0")
	_ = os.MkdirAll(pciDir, 0755)
	info := "Model: alixpu\nPPU UUID: PPU-abc\nDevice Minor: 0\nBus Location: 0000:0b:00.0\n"
	_ = os.WriteFile(filepath.Join(pciDir, "information"), []byte(info), 0644)

	old := AlixpuDriverProcPath
	AlixpuDriverProcPath = base
	defer func() { AlixpuDriverProcPath = old }()

	// AlixpuDriverProcExist relies on the path existing; call the parser directly
	dl, err := ParsePpusFromProcFile(logr.Discard())
	if err != nil {
		t.Fatalf("parsing should succeed: %v", err)
	}
	_ = dl
}
