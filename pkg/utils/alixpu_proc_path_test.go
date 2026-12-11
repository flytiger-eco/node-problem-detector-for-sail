// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-logr/logr"
)

// TestAlixpuProcPath verifies the ALIXPU_DRIVER_PROC_PATH env var override semantics:
// Returns the default path when unset; the override takes precedence when set.
func TestAlixpuProcPath(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv("ALIXPU_DRIVER_PROC_PATH", "")
		if got := AlixpuProcPath(); got != AlixpuDriverProcPath {
			t.Fatalf("without env it should return the default path, got %s", got)
		}
	})
	t.Run("override", func(t *testing.T) {
		t.Setenv("ALIXPU_DRIVER_PROC_PATH", "/tmp/mock-ppus")
		if got := AlixpuProcPath(); got != "/tmp/mock-ppus" {
			t.Fatalf("the env override should take effect, got %s", got)
		}
	})
}

// TestParsePpusFromProcFile_EnvOverride verifies a fake PPU topology can be parsed via the env-overridden directory
// (the link foundation for e2e simulating PPU devices on GPU nodes).
func TestParsePpusFromProcFile_EnvOverride(t *testing.T) {
	base := t.TempDir()
	ppuDir := filepath.Join(base, "0001:0b:00.0")
	if err := os.MkdirAll(ppuDir, 0o755); err != nil {
		t.Fatal(err)
	}
	info := "Model: PPU-Mock\nPPU UUID: PPU-e2e-mock-30\nDevice Minor: 30\nBus Location: 0001:0b:00.0\n"
	if err := os.WriteFile(filepath.Join(ppuDir, "information"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ALIXPU_DRIVER_PROC_PATH", base)

	dl, err := ParsePpusFromProcFile(logr.Discard())
	if err != nil {
		t.Fatalf("parsing should succeed: %v", err)
	}
	if len(dl.Devices) != 1 {
		t.Fatalf("should parse 1 PPU, got %+v", dl.Devices)
	}
	d := dl.Devices[0]
	if string(d.Id) != "30" || d.UUID != "PPU-e2e-mock-30" {
		t.Fatalf("Minor/UUID parse error: %+v", d)
	}
	if d.PCI.ToString() == "" {
		t.Fatalf("PCI should be non-empty: %+v", d)
	}
}

// TestParsePpusFromProcFile_EnvOverrideMissingDir covers the case where the env points to a non-existent directory
// Return an empty PPU list (same semantics as a missing default path; not an error).
func TestParsePpusFromProcFile_EnvOverrideMissingDir(t *testing.T) {
	t.Setenv("ALIXPU_DRIVER_PROC_PATH", filepath.Join(t.TempDir(), "not-exist"))

	dl, err := ParsePpusFromProcFile(logr.Discard())
	if err != nil {
		t.Fatalf("a missing directory should not error: %v", err)
	}
	if len(dl.Devices) != 0 {
		t.Fatalf("should return an empty list, got %+v", dl.Devices)
	}
}
