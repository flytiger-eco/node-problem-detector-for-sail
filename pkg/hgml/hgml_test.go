// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

func TestConstants(t *testing.T) {
	assert.Equal(t, Return(0), Success)
	assert.Equal(t, Return(3), ErrorNotSupported)
	assert.Equal(t, EnableState(1), FeatureEnabled)
	assert.Equal(t, uint32(140), FiDevIcnLinkThroughputRawTx)
	assert.Equal(t, uint32(141), FiDevIcnLinkThroughputRawRx)
	// fabric v3 version encoding = sizeof(GpuFabricInfoV) | (3<<24); the sizeof component is computed at runtime
	assert.Equal(t, uint32(unsafe.Sizeof(GpuFabricInfoV{}))|(3<<24), uint32(unsafe.Sizeof(GpuFabricInfoV{}))|gpuFabricInfoV3VersionPart)
}

func TestLoadError_NotLoaded(t *testing.T) {
	// When the library is not loaded: Init fails with ErrorUnknown and ErrorString has a fallback message
	if isLoadedForTest() {
		t.Skip("library already loaded by another test; skipping")
	}
	LibraryName = "/nonexistent/libhgml.so"
	ret := Init()
	assert.Equal(t, ErrorUnknown, ret)
	assert.NotEmpty(t, LoadError())
	assert.Equal(t, "hgml not loaded", ErrorString(Success))
}

func TestLoadError_DependencyMissing(t *testing.T) {
	// Crash guard: when a private dependency (e.g. libuki.so) cannot be loaded, Init must
	// fail cleanly with ErrorUnknown instead of letting libhgml.so SIGSEGV the process.
	if isLoadedForTest() {
		t.Skip("library already loaded by another test; skipping")
	}
	oldLib, oldDeps := LibraryName, DepLibraryNames
	LibraryName = "/nonexistent/libhgml.so"
	DepLibraryNames = []string{"libhgml-nonexistent-dep.so"}
	t.Cleanup(func() { LibraryName, DepLibraryNames = oldLib, oldDeps })

	ret := Init()
	assert.Equal(t, ErrorUnknown, ret)
	assert.Contains(t, LoadError(), "dependency libhgml-nonexistent-dep.so not loadable")
}

func TestShutdown_NotLoaded(t *testing.T) {
	if isLoadedForTest() {
		t.Skip("library already loaded")
	}
	assert.Equal(t, Success, Shutdown())
}

// isLoadedForTest probes whether the library is already loaded (indirectly, via Init behavior).
func isLoadedForTest() bool {
	// Once loaded, DeviceGetCount no longer triggers the load path; Shutdown side effects
	// are not observable, so we simply use global state: a successful Init means it is loaded.
	old := LibraryName
	LibraryName = "/nonexistent/libhgml.so"
	defer func() { LibraryName = old }()
	// If it was already loaded, load() short-circuits to success and Init returns the real result (not ErrorUnknown)
	return Init() != ErrorUnknown
}
