// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

// writeFakeHgmlLib creates an empty libhgml.so placeholder file in the given directory, returning its full path.
func writeFakeHgmlLib(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("failed to create the directory: %v", err)
	}
	p := filepath.Join(dir, "libhgml.so")
	if err := os.WriteFile(p, []byte{}, 0o644); err != nil {
		t.Fatalf("failed to write the placeholder library: %v", err)
	}
	return p
}

// TestCollectLibPaths verifies the ordering of collected library paths: primary paths in order first, the fallback directory always last.
func TestCollectLibPaths(t *testing.T) {
	base := t.TempDir()
	mainA := filepath.Join(base, "mainA")
	mainB := filepath.Join(base, "mainB")
	fallback := filepath.Join(base, "fallback")

	libA := writeFakeHgmlLib(t, mainA)
	libB := writeFakeHgmlLib(t, mainB)
	libFallback := writeFakeHgmlLib(t, fallback)

	t.Run("fallback always last", func(t *testing.T) {
		got := collectLibPaths([]string{mainA, mainB}, fallback, "libhgml.so")
		want := []string{libA, libB, libFallback}
		if len(got) != len(want) {
			t.Fatalf("count mismatch: got=%v want=%v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("order error at idx=%d: got=%s want=%s", i, got[i], want[i])
			}
		}
		if got[len(got)-1] != libFallback {
			t.Errorf("fallback must be last, actual last item: %s", got[len(got)-1])
		}
	})

	t.Run("only the fallback is returned when primary paths are empty", func(t *testing.T) {
		got := collectLibPaths(nil, fallback, "libhgml.so")
		if len(got) != 1 || got[0] != libFallback {
			t.Errorf("should return only the fallback library, got: %v", got)
		}
	})

	t.Run("returns empty when neither primary paths nor fallback have the library", func(t *testing.T) {
		empty1 := filepath.Join(base, "empty1")
		empty2 := filepath.Join(base, "empty2")
		if err := os.MkdirAll(empty1, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(empty2, 0o755); err != nil {
			t.Fatal(err)
		}
		got := collectLibPaths([]string{empty1}, empty2, "libhgml.so")
		if len(got) != 0 {
			t.Errorf("should return empty, got: %v", got)
		}
	})

	t.Run("non-existent paths are ignored without panic", func(t *testing.T) {
		got := collectLibPaths([]string{"/nonexistent/path/xyz"}, fallback, "libhgml.so")
		if len(got) != 1 || got[0] != libFallback {
			t.Errorf("non-existent primary paths should be ignored, returning only the fallback, got: %v", got)
		}
	})

	t.Run("multiple primary paths keep the input order", func(t *testing.T) {
		got := collectLibPaths([]string{mainB, mainA}, fallback, "libhgml.so")
		want := []string{libB, libA, libFallback}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("order error at idx=%d: got=%s want=%s", i, got[i], want[i])
			}
		}
	})
}

// samplePpuInfo is generic sample content of a PPU information file.
const samplePpuInfo = `Model: 		 PPU-X
IRQ:   		 285
PPU UUID: 	 GPU-11949309-84b0-0c14-0000-000000000000
Video BIOS: 	 N/A
Bus Type: 	 PCIe
DMA Size: 	 48 bits
DMA Mask: 	 0xffffffffffff
Bus Location: 	 0000:6b:00.0
Device Minor: 	 7
PPU Firmware: 	 1.1.0-rfc336041713
PPU Excluded:	 No
`

// TestParsePpuFromProcFile covers boundary conditions of parsing a single PPU information file.
func TestParsePpuFromProcFile(t *testing.T) {
	lineRegex := regexp.MustCompile(`^([^:]+):\s*(.+?)\s*$`)

	t.Run("full parse of a complete sample", func(t *testing.T) {
		ppu, err := parsePpuFromProcFile(lineRegex, strings.NewReader(samplePpuInfo), "0000:6b:00.0")
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if ppu.Name != "PPU-X" {
			t.Errorf("Name should be PPU-X, got: %s", ppu.Name)
		}
		if ppu.UUID != "GPU-11949309-84b0-0c14-0000-000000000000" {
			t.Errorf("UUID mismatch, got: %s", ppu.UUID)
		}
		if ppu.Id != "7" {
			t.Errorf("Id should be 7, got: %s", ppu.Id)
		}
		if ppu.Minor != "7" {
			t.Errorf("Minor should be 7 (the Id baseline), got: %s", ppu.Minor)
		}
		if !ppu.PCI.PciIsMatched("0000:6b:00.0") {
			t.Errorf("PCI mismatch, got: %s", ppu.PCI.ToString())
		}
		if ppu.Type != specs.DeviceTypePPU {
			t.Errorf("Type should be ppu, got: %s", ppu.Type)
		}
		if ppu.Skipped != 0 {
			t.Errorf("Skipped should be 0 when PPU Excluded=No, got: %d", ppu.Skipped)
		}
	})

	t.Run("PPU Excluded=Yes is marked Skipped", func(t *testing.T) {
		content := "Model: X\nPPU UUID: U\nBus Location: 0000:95:00.0\nDevice Minor: 3\nPPU Excluded: Yes\n"
		ppu, err := parsePpuFromProcFile(lineRegex, strings.NewReader(content), "0000:95:00.0")
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if ppu.Skipped != 1 {
			t.Errorf("Skipped should be 1 when PPU Excluded=Yes, got: %d", ppu.Skipped)
		}
	})

	t.Run("fall back to the directory name when Bus Location is missing", func(t *testing.T) {
		content := "Model: X\nPPU UUID: U\nDevice Minor: 5\n"
		ppu, err := parsePpuFromProcFile(lineRegex, strings.NewReader(content), "0001:87:00.0")
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if !ppu.PCI.PciIsMatched("0001:87:00.0") {
			t.Errorf("should fall back to the directory-name PCI, got: %s", ppu.PCI.ToString())
		}
	})

	t.Run("missing Device Minor errors", func(t *testing.T) {
		content := "Model: X\nPPU UUID: U\nBus Location: 0000:6b:00.0\n"
		_, err := parsePpuFromProcFile(lineRegex, strings.NewReader(content), "0000:6b:00.0")
		if err == nil {
			t.Error("a missing Device Minor should error")
		}
	})

	t.Run("a non-numeric Device Minor errors", func(t *testing.T) {
		content := "Model: X\nDevice Minor: abc\nBus Location: 0000:6b:00.0\n"
		_, err := parsePpuFromProcFile(lineRegex, strings.NewReader(content), "0000:6b:00.0")
		if err == nil {
			t.Error("a non-numeric Device Minor should error")
		}
	})

	t.Run("a fully missing PCI (illegal directory name too) errors", func(t *testing.T) {
		content := "Model: X\nDevice Minor: 1\n"
		_, err := parsePpuFromProcFile(lineRegex, strings.NewReader(content), "not-a-pci")
		if err == nil {
			t.Error("a fully missing PCI should error")
		}
	})
}

// TestParsePpusFromProcFile covers boundary conditions at the directory traversal layer.
func TestParsePpusFromProcFile(t *testing.T) {
	originalPath := AlixpuDriverProcPath
	defer func() { AlixpuDriverProcPath = originalPath }()

	logger := *log.GetLogger()

	t.Run("a missing directory returns an empty list, not an error", func(t *testing.T) {
		AlixpuDriverProcPath = "/nonexistent/alixpu/path/xyz"
		list, err := ParsePpusFromProcFile(logger)
		if err != nil {
			t.Errorf("a missing directory should not error (a node without PPUs is normal), got: %v", err)
		}
		if list == nil || list.Type != specs.DeviceTypePPU || len(list.Devices) != 0 {
			t.Errorf("a missing directory should return an empty ppu device list, got: %+v", list)
		}
	})

	t.Run("parse multiple PPU directories skipping corrupted entries", func(t *testing.T) {
		tmpDir := t.TempDir()
		AlixpuDriverProcPath = tmpDir

		// Two normal PPUs
		writePpuInfo := func(pci, content string) {
			dir := filepath.Join(tmpDir, pci)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "information"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		writePpuInfo("0000:6b:00.0", samplePpuInfo)
		writePpuInfo("0000:95:00.0", "Model: X\nPPU UUID: U\nBus Location: 0000:95:00.0\nDevice Minor: 3\n")
		// A corrupted entry (missing Device Minor) should be skipped without error
		writePpuInfo("0000:d7:00.0", "Model: broken\n")

		list, err := ParsePpusFromProcFile(logger)
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if list.Type != specs.DeviceTypePPU {
			t.Errorf("Type should be ppu, got: %s", list.Type)
		}
		if len(list.Devices) != 2 {
			t.Errorf("should parse 2 valid PPUs (skipping 1 corrupted entry), got: %d", len(list.Devices))
		}
	})

	t.Run("an empty directory returns an empty list", func(t *testing.T) {
		tmpDir := t.TempDir()
		AlixpuDriverProcPath = tmpDir
		list, err := ParsePpusFromProcFile(logger)
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if len(list.Devices) != 0 {
			t.Errorf("an empty directory should return an empty list, got: %d", len(list.Devices))
		}
	})
}

// TestFindFirstFile covers boundary conditions of finding files in rootDirs order.
func TestFindFirstFile(t *testing.T) {
	base := t.TempDir()
	dirA := filepath.Join(base, "a")
	dirB := filepath.Join(base, "b")
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Both directories have libhgml.so; dirA comes first and should win
	fileA := filepath.Join(dirA, "libhgml.so")
	fileB := filepath.Join(dirB, "libhgml.so")
	if err := os.WriteFile(fileA, []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("returns the first match in rootDirs order", func(t *testing.T) {
		got := findFirstFile([]string{dirA, dirB}, "libhgml.so")
		if got != fileA {
			t.Errorf("should return dirA's file %s, got %s", fileA, got)
		}
		got = findFirstFile([]string{dirB, dirA}, "libhgml.so")
		if got != fileB {
			t.Errorf("should return dirB's file %s, got %s", fileB, got)
		}
	})

	t.Run("returns empty when not found", func(t *testing.T) {
		if got := findFirstFile([]string{dirA, dirB}, "libnotexist.so"); got != "" {
			t.Errorf("should return empty, got %s", got)
		}
	})

	t.Run("non-existent paths are ignored", func(t *testing.T) {
		if got := findFirstFile([]string{"/nonexistent/xyz", dirA}, "libhgml.so"); got != fileA {
			t.Errorf("non-existent path should be skipped, returning %s, got %s", fileA, got)
		}
	})
}

// TestCopyFile verifies file copying correctness.
func TestCopyFile(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src.so")
	dst := filepath.Join(base, "sub", "dst.so")
	content := []byte("hello-ppu-lib")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile failed: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("content mismatch: expected %q got %q", content, got)
	}
	// Overwrite: when dst already exists it should be overwritten with the new content
	newContent := []byte("updated")
	src2 := filepath.Join(base, "src2.so")
	if err := os.WriteFile(src2, newContent, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src2, dst); err != nil {
		t.Fatalf("overwrite copyFile failed: %v", err)
	}
	got, _ = os.ReadFile(dst)
	if string(got) != string(newContent) {
		t.Errorf("content mismatch after overwrite: expected %q got %q", newContent, got)
	}

	t.Run("a non-existent source file returns an error", func(t *testing.T) {
		if err := copyFile(filepath.Join(base, "nope.so"), dst); err == nil {
			t.Error("a non-existent source file should return an error")
		}
	})
}

// TestPreferNodeHgmlDeps verifies node dependency libraries take precedence into hgmlDepsDir, and only whitelisted files are copied.
func TestPreferNodeHgmlDeps(t *testing.T) {
	logger := *log.GetLogger()

	originalDepsDir := hgmlDepsDir
	defer func() { hgmlDepsDir = originalDepsDir }()

	t.Run("copies and overrides the image-bundled one when the node has the dependency library", func(t *testing.T) {
		base := t.TempDir()
		nodeDir := filepath.Join(base, "host", "usr", "lib64")
		depsDir := filepath.Join(base, "opt", "ppu", "deps")
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(depsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hgmlDepsDir = depsDir

		// The image-bundled old version
		if err := os.WriteFile(filepath.Join(depsDir, "libuki.so"), []byte("image-old"), 0o755); err != nil {
			t.Fatal(err)
		}
		// The node's newer version + libc (non-whitelisted, must not be copied)
		if err := os.WriteFile(filepath.Join(nodeDir, "libuki.so"), []byte("node-new"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nodeDir, "libc.so.6"), []byte("node-libc"), 0o755); err != nil {
			t.Fatal(err)
		}

		preferNodeHgmlDeps(logger, []string{nodeDir})

		// libuki is overridden by the node version
		got, _ := os.ReadFile(filepath.Join(depsDir, "libuki.so"))
		if string(got) != "node-new" {
			t.Errorf("libuki.so should be overridden by the node version, got %q", got)
		}
		// libc is never copied (outside the whitelist)
		if _, err := os.Stat(filepath.Join(depsDir, "libc.so.6")); !os.IsNotExist(err) {
			t.Error("libc.so.6 is outside the whitelist and must never be copied into the deps directory")
		}
	})

	t.Run("no changes when the node has no dependency library", func(t *testing.T) {
		base := t.TempDir()
		nodeDir := filepath.Join(base, "host", "usr", "lib64")
		depsDir := filepath.Join(base, "opt", "ppu", "deps")
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(depsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hgmlDepsDir = depsDir

		// The image-bundled fallback version
		if err := os.WriteFile(filepath.Join(depsDir, "libuki.so"), []byte("image-fallback"), 0o755); err != nil {
			t.Fatal(err)
		}
		// The node only has non-whitelisted libraries
		if err := os.WriteFile(filepath.Join(nodeDir, "other.so"), []byte("other"), 0o755); err != nil {
			t.Fatal(err)
		}

		preferNodeHgmlDeps(logger, []string{nodeDir})

		// The image fallback version stays unchanged
		got, _ := os.ReadFile(filepath.Join(depsDir, "libuki.so"))
		if string(got) != "image-fallback" {
			t.Errorf("the image fallback should stay unchanged when the node has no whitelisted dependency, got %q", got)
		}
	})

	t.Run("copies the real content instead of the link when the node library is a symlink", func(t *testing.T) {
		base := t.TempDir()
		nodeDir := filepath.Join(base, "host", "usr", "lib64")
		depsDir := filepath.Join(base, "opt", "ppu", "deps")
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(depsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hgmlDepsDir = depsDir

		// A real version file + symlink libuki.so -> libuki.so.1.1.0 (same directory, simulating the standard .so layout)
		realFile := filepath.Join(nodeDir, "libuki.so.1.1.0")
		if err := os.WriteFile(realFile, []byte("real-node-uki"), 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(nodeDir, "libuki.so")
		if err := os.Symlink("libuki.so.1.1.0", link); err != nil {
			t.Fatal(err)
		}

		preferNodeHgmlDeps(logger, []string{nodeDir})

		// dst must be a real file (with real content), not a symlink
		dst := filepath.Join(depsDir, "libuki.so")
		fi, err := os.Lstat(dst)
		if err != nil {
			t.Fatalf("dst does not exist: %v", err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			t.Error("dst should not be a symlink; it should be the dereferenced real file")
		}
		got, _ := os.ReadFile(dst)
		if string(got) != "real-node-uki" {
			t.Errorf("should copy the real content the symlink points to, got %q", got)
		}
	})

	t.Run("skips and keeps the image fallback when the node library is a dangling link", func(t *testing.T) {
		base := t.TempDir()
		nodeDir := filepath.Join(base, "host", "usr", "lib64")
		depsDir := filepath.Join(base, "opt", "ppu", "deps")
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(depsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hgmlDepsDir = depsDir

		// Image fallback
		if err := os.WriteFile(filepath.Join(depsDir, "libuki.so"), []byte("image-fallback"), 0o755); err != nil {
			t.Fatal(err)
		}
		// Dangling link: points to a non-existent target
		link := filepath.Join(nodeDir, "libuki.so")
		if err := os.Symlink("libuki.so.nonexist", link); err != nil {
			t.Fatal(err)
		}

		preferNodeHgmlDeps(logger, []string{nodeDir})

		// A dangling link is unusable; the image fallback must stay unchanged
		got, _ := os.ReadFile(filepath.Join(depsDir, "libuki.so"))
		if string(got) != "image-fallback" {
			t.Errorf("a dangling link should be skipped, keeping the image fallback, got %q", got)
		}
	})

	t.Run("skips when the node library is an empty file", func(t *testing.T) {
		base := t.TempDir()
		nodeDir := filepath.Join(base, "host", "usr", "lib64")
		depsDir := filepath.Join(base, "opt", "ppu", "deps")
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(depsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hgmlDepsDir = depsDir

		if err := os.WriteFile(filepath.Join(depsDir, "libuki.so"), []byte("image-fallback"), 0o755); err != nil {
			t.Fatal(err)
		}
		// An empty file is treated as unusable
		if err := os.WriteFile(filepath.Join(nodeDir, "libuki.so"), []byte{}, 0o755); err != nil {
			t.Fatal(err)
		}

		preferNodeHgmlDeps(logger, []string{nodeDir})

		got, _ := os.ReadFile(filepath.Join(depsDir, "libuki.so"))
		if string(got) != "image-fallback" {
			t.Errorf("an empty file should be skipped, keeping the image fallback, got %q", got)
		}
	})
}
