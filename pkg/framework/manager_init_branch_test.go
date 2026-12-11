// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/cobra"
)

// initErrStub is a Stub whose Init returns an error, covering the stub.Init failure branch in Manager.Init.
type initErrStub struct{ name specs.CheckerName }

func (s *initErrStub) Name() specs.CheckerName                { return s.name }
func (s *initErrStub) Enabled() bool                          { return true }
func (s *initErrStub) GetCheckInterval() uint64               { return 0 }
func (s *initErrStub) RunAfters() []specs.CheckerName         { return nil }
func (s *initErrStub) Init(*Handler, string, ...Option) error { return errBoom{} }
func (s *initErrStub) AddCmdOptions(*cobra.Command)           {}
func (s *initErrStub) ValidateCmdOptions() error              { return nil }
func (s *initErrStub) Run(map[specs.DeviceType]*specs.DeviceList, func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
	return &specs.Result{State: specs.Succeeded}
}
func (s *initErrStub) Close() {}

func newInitTestManager(stubs map[specs.CheckerName]Stub) *Manager {
	l := logr.Discard()
	return &Manager{
		stubs:  stubs,
		logger: &l,
		lock:   &sync.Mutex{},
		ticker: NewTicker(1),
	}
}

// TestManagerInit_AllCheckersEnabled covers the all-enabled branch when config.CheckerNames="all".
func TestManagerInit_AllCheckersEnabled(t *testing.T) {
	stubs := map[specs.CheckerName]Stub{
		"a": &mockStub{name: "a", enabled: true},
		"b": &mockStub{name: "b", enabled: true},
	}
	m := newInitTestManager(stubs)
	cfg := &Config{
		SQLiteDBPath: filepath.Join(t.TempDir(), "m.db"),
		CheckerNames: []string{"all"},
	}
	// Passing opt covers the opts application branch
	if err := m.Init(cfg, nil, WithClient(nil)); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
}

// TestManagerInit_DisabledChecker covers the WithDisabled branch when a checker is not enabled.
func TestManagerInit_DisabledChecker(t *testing.T) {
	stubs := map[specs.CheckerName]Stub{
		"a": &mockStub{name: "a", enabled: true},
		"b": &mockStub{name: "b", enabled: true}, // not in CheckerNames → disabled branch
	}
	m := newInitTestManager(stubs)
	cfg := &Config{
		SQLiteDBPath: filepath.Join(t.TempDir(), "m.db"),
		CheckerNames: []string{"a"},
	}
	if err := m.Init(cfg, map[string]string{}); err != nil {
		t.Fatalf("Init should succeed: %v", err)
	}
}

// TestManagerInit_ConfigValidateError covers the config.Validate failure branch.
func TestManagerInit_ConfigValidateError(t *testing.T) {
	m := newInitTestManager(map[specs.CheckerName]Stub{})
	// An empty SQLiteDBPath → Validate fails
	if err := m.Init(&Config{SQLiteDBPath: "", CheckerNames: []string{"all"}}, nil); err == nil {
		t.Fatal("an illegal config should make Init return an error")
	}
}

// TestManagerInit_ReadConfigError covers the ReadConfig failure branch (ConfigPath points to a non-existent file).
func TestManagerInit_ReadConfigError(t *testing.T) {
	m := newInitTestManager(map[specs.CheckerName]Stub{})
	cfg := &Config{
		SQLiteDBPath: filepath.Join(t.TempDir(), "m.db"),
		CheckerNames: []string{"all"},
		ConfigPath:   "/nonexistent/health-config.yaml",
	}
	if err := m.Init(cfg, nil); err == nil {
		t.Fatal("a ReadConfig failure should make Init return an error")
	}
}

// TestManagerInit_MkdirError covers the SQLiteDBPath directory creation failure branch (parent path is a file).
func TestManagerInit_MkdirError(t *testing.T) {
	tmp := t.TempDir()
	badParent := filepath.Join(tmp, "afile")
	if err := os.WriteFile(badParent, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	m := newInitTestManager(map[specs.CheckerName]Stub{})
	cfg := &Config{
		// The parent directory is a file → MkdirAll fails
		SQLiteDBPath: filepath.Join(badParent, "sub", "m.db"),
		CheckerNames: []string{"all"},
	}
	if err := m.Init(cfg, nil); err == nil {
		t.Fatal("a MkdirAll failure should make Init return an error")
	}
}

func TestManagerInit_StubInitError(t *testing.T) {
	stubs := map[specs.CheckerName]Stub{
		"boom": &initErrStub{name: "boom"},
	}
	m := newInitTestManager(stubs)
	cfg := &Config{
		SQLiteDBPath: filepath.Join(t.TempDir(), "m.db"),
		CheckerNames: []string{"all"},
	}
	if err := m.Init(cfg, nil); err == nil {
		t.Fatal("a stub.Init failure should make Manager.Init return an error")
	}
}
