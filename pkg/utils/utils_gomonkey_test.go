// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/shell"
	"github.com/go-logr/logr"
	ps "github.com/mitchellh/go-ps"
)

// rawRead reads the file with os.OpenFile (unaffected by os.ReadFile stubbing)
func rawRead(p string) ([]byte, error) {
	f, e := os.OpenFile(p, os.O_RDONLY, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := f.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	return buf, nil
}

// --- GetSystemBootTimestamp ---

func TestGetSystemBootTimestamp(t *testing.T) {
	t.Run("read-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return nil, fmt.Errorf("boom") })
		defer p.Reset()
		if _, err := GetSystemBootTimestamp(); err == nil {
			t.Fatal("want read error")
		}
	})
	t.Run("empty-format", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return []byte("   "), nil })
		defer p.Reset()
		if _, err := GetSystemBootTimestamp(); err == nil {
			t.Fatal("want format error")
		}
	})
	t.Run("parse-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return []byte("abc 1.0"), nil })
		defer p.Reset()
		if _, err := GetSystemBootTimestamp(); err == nil {
			t.Fatal("want parse error")
		}
	})
	t.Run("success", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return []byte("100.5 200.0"), nil })
		defer p.Reset()
		ts, err := GetSystemBootTimestamp()
		if err != nil || ts == 0 {
			t.Fatalf("ts=%d err=%v", ts, err)
		}
	})
	t.Run("negative-timestamp", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return []byte("99999999999999 0"), nil })
		defer p.Reset()
		if _, err := GetSystemBootTimestamp(); err == nil {
			t.Fatal("want negative error")
		}
	})
}

// --- GetBootId ---

func TestGetBootId(t *testing.T) {
	t.Run("read-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return nil, fmt.Errorf("boom") })
		defer p.Reset()
		if _, err := GetBootId(); err == nil {
			t.Fatal("want read error")
		}
	})
	t.Run("success-trim", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.ReadFile, func(string) ([]byte, error) { return []byte("boot-xyz\n"), nil })
		defer p.Reset()
		id, err := GetBootId()
		if err != nil || id != "boot-xyz" {
			t.Fatalf("id=%q err=%v", id, err)
		}
	})
}

// --- IsProcessRunning ---

func TestIsProcessRunning(t *testing.T) {
	t.Run("open-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(os.Open, func(string) (*os.File, error) { return nil, fmt.Errorf("no dir") })
		defer p.Reset()
		if _, err := IsProcessRunning("x"); err == nil {
			t.Fatal("want open error")
		}
	})

	// Construct a temporary proc structure
	tmp := t.TempDir()
	mustMkdir := func(d string) {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustMkdir(filepath.Join(tmp, "123"))
	mustMkdir(filepath.Join(tmp, "999"))
	mustMkdir(filepath.Join(tmp, "abc")) // non-numeric, skipped
	os.WriteFile(filepath.Join(tmp, "123", "cmdline"), []byte("/usr/bin/target\x00-flag"), 0o644)
	os.WriteFile(filepath.Join(tmp, "999", "cmdline"), []byte("basetool\x00-x"), 0o644)

	patchProc := func() *gomonkey.Patches {
		p := gomonkey.ApplyFunc(os.Open, func(name string) (*os.File, error) {
			if name == "/host/proc" {
				return os.OpenFile(tmp, os.O_RDONLY, 0)
			}
			return os.OpenFile(name, os.O_RDONLY, 0)
		})
		p.ApplyFunc(os.ReadFile, func(name string) ([]byte, error) {
			if strings.HasPrefix(name, "/host/proc/") {
				return rawRead(tmp + strings.TrimPrefix(name, "/host/proc"))
			}
			return rawRead(name)
		})
		return p
	}

	t.Run("match-fullpath", func(t *testing.T) {
		p := patchProc()
		defer p.Reset()
		ok, err := IsProcessRunning("/usr/bin/target")
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("match-basename", func(t *testing.T) {
		p := patchProc()
		defer p.Reset()
		ok, err := IsProcessRunning("/opt/bin/basetool")
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("no-match", func(t *testing.T) {
		p := patchProc()
		defer p.Reset()
		ok, err := IsProcessRunning("nonexist")
		if err != nil || ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
}

func patchShellRun(ret *shell.Return) *gomonkey.Patches {
	return gomonkey.ApplyMethodFunc(reflect.TypeOf(shell.New()), "Run", func() *shell.Return {
		return ret
	})
}

// --- IsBinaryRunning ---

type fakeProc struct{ pid int }

func (f fakeProc) Pid() int           { return f.pid }
func (f fakeProc) PPid() int          { return 0 }
func (f fakeProc) Executable() string { return "x" }

func TestIsBinaryRunning(t *testing.T) {
	t.Run("processes-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(ps.Processes, func() ([]ps.Process, error) { return nil, fmt.Errorf("boom") })
		defer p.Reset()
		if _, err := IsBinaryRunning("x"); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run("match", func(t *testing.T) {
		p := gomonkey.ApplyFunc(ps.Processes, func() ([]ps.Process, error) {
			return []ps.Process{fakeProc{pid: 123}}, nil
		})
		defer p.Reset()
		p.ApplyFunc(os.Readlink, func(string) (string, error) { return "/usr/bin/mybin", nil })
		ok, err := IsBinaryRunning("mybin")
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("readlink-error-skip", func(t *testing.T) {
		p := gomonkey.ApplyFunc(ps.Processes, func() ([]ps.Process, error) {
			return []ps.Process{fakeProc{pid: 1}}, nil
		})
		defer p.Reset()
		p.ApplyFunc(os.Readlink, func(string) (string, error) { return "", fmt.Errorf("no link") })
		ok, err := IsBinaryRunning("mybin")
		if err != nil || ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
}

// --- copyFile ---

func TestCopyFile_Mock(t *testing.T) {
	dir := t.TempDir()
	t.Run("success", func(t *testing.T) {
		src := filepath.Join(dir, "src")
		dst := filepath.Join(dir, "dst")
		os.WriteFile(src, []byte("hello"), 0o644)
		if err := copyFile(src, dst); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(dst)
		if string(b) != "hello" {
			t.Fatalf("content=%q", string(b))
		}
	})
	t.Run("src-missing", func(t *testing.T) {
		if err := copyFile(filepath.Join(dir, "nope"), filepath.Join(dir, "d2")); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run("dst-dir-missing", func(t *testing.T) {
		src := filepath.Join(dir, "src2")
		os.WriteFile(src, []byte("x"), 0o644)
		if err := copyFile(src, "/nonexistent-dir-xyz/dst"); err == nil {
			t.Fatal("want error")
		}
	})
}

// --- collectLibPaths ---

func TestCollectLibPaths_Mock(t *testing.T) {
	root := t.TempDir()
	fb := t.TempDir()
	// Put a libhgml.so in the primary path
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a", "libhgml.so"), []byte("x"), 0o644)
	// put one in fallback
	os.WriteFile(filepath.Join(fb, "libhgml.so"), []byte("x"), 0o644)

	libs := collectLibPaths([]string{root}, fb, "libhgml.so")
	if len(libs) != 2 {
		t.Fatalf("want 2 libs, got %d: %v", len(libs), libs)
	}
	// the fallback must be ordered last
	if filepath.Dir(libs[len(libs)-1]) != filepath.Clean(fb) {
		t.Fatalf("the fallback should be ordered last, got %v", libs)
	}
}

// --- InitHgmlLibs ---

// resetHgmlInited clears the process-level hgml initialization flag, avoiding cross-test pollution.
func resetHgmlInited() {
	hgmlInstanceMu.Lock()
	hgmlInited = false
	hgmlInstanceMu.Unlock()
}

// stubHgmlInitProbe stubs hgmlInitAndProbeFn and preferNodeHgmlDeps.
func stubHgmlInitProbe(initErr error) *gomonkey.Patches {
	p := gomonkey.ApplyFunc(preferNodeHgmlDeps, func(logr.Logger, []string) {})
	p.ApplyFuncVar(&hgmlInitAndProbeFn, func(logger logr.Logger, libPath string) error {
		return initErr
	})
	return p
}

func TestInitHgmlLibs_Mock(t *testing.T) {
	lg := logr.Discard()

	t.Run("no-lib-found", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(nil)
		defer p.Reset()
		empty := t.TempDir()
		if err := InitHgmlLibs(lg, []string{empty}); err == nil {
			t.Fatal("no library should return an error")
		}
	})

	t.Run("success-node-source", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(nil)
		defer p.Reset()
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0o644)
		if err := InitHgmlLibs(lg, []string{root}); err != nil {
			t.Fatalf("should succeed, err=%v", err)
		}
		// After a successful probe, the process-level flag is set (reused for the runtime, never dlclose)
		if !HgmlInited() {
			t.Fatal("HgmlInited() should be true after a successful probe")
		}
	})

	t.Run("singleton-early-return", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(nil)
		defer p.Reset()
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0o644)
		if err := InitHgmlLibs(lg, []string{root}); err != nil {
			t.Fatalf("should succeed, err=%v", err)
		}
		// Singleton already ready: short-circuits to success even with an empty directory, no second probe
		empty := t.TempDir()
		if err := InitHgmlLibs(lg, []string{empty}); err != nil {
			t.Fatalf("should short-circuit to success once the singleton is ready, err=%v", err)
		}
	})

	t.Run("all-init-failed", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(fmt.Errorf("boom"))
		defer p.Reset()
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0o644)
		if err := InitHgmlLibs(lg, []string{root}); err == nil {
			t.Fatal("all-init-failure should return an error")
		}
		if HgmlInited() {
			t.Fatal("the flag should not be set when init fails")
		}
	})

	t.Run("hgml-lib-path-env-success", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(nil)
		defer p.Reset()
		t.Setenv("HGML_LIB_PATH", "/some/libhgml.so")
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0o644)
		if err := InitHgmlLibs(lg, []string{root}); err != nil {
			t.Fatalf("should succeed, err=%v", err)
		}
	})

	t.Run("device-count-error", func(t *testing.T) {
		t.Cleanup(resetHgmlInited)
		p := stubHgmlInitProbe(fmt.Errorf("count failed"))
		defer p.Reset()
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "libhgml.so"), []byte("x"), 0o644)
		if err := InitHgmlLibs(lg, []string{root}); err == nil {
			t.Fatal("a device count failure should return an error")
		}
		if HgmlInited() {
			t.Fatal("the flag should not be set when the probe fails")
		}
	})
}

// TestAlixpuProcPath_Override: ALIXPU_DRIVER_PROC_PATH overrides the default path.
func TestAlixpuProcPath_Override(t *testing.T) {
	t.Setenv("ALIXPU_DRIVER_PROC_PATH", "/custom/alixpu")
	if got := AlixpuProcPath(); got != "/custom/alixpu" {
		t.Fatalf("should return /custom/alixpu, got %s", got)
	}
}

// TestAlixpuProcPath_Default returns the default path when no env var is set.
func TestAlixpuProcPath_Default(t *testing.T) {
	t.Setenv("ALIXPU_DRIVER_PROC_PATH", "")
	if got := AlixpuProcPath(); got != "/proc/driver/alixpu/ppus" {
		t.Fatalf("the default path should be /proc/driver/alixpu/ppus, got %s", got)
	}
}
