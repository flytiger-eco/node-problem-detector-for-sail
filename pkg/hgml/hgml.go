// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

/*
#cgo LDFLAGS: -ldl
#include "hgmlc.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// Buffer sizes (96 bytes each for UUID/name/driver version, with headroom).
const (
	uuidBufferSize   = 96
	nameBufferSize   = 96
	driverBufferSize = 96
)

// LibraryName is the dlopen target library path; callers or tests may override it before Init.
var LibraryName = "libhgml.so"

// DepLibraryNames lists the private dependency libraries (by bare soname) that
// libhgml.so loads internally at init time. They are pre-loaded before
// libhgml.so as a crash guard: libhgml.so does not fail cleanly when a
// dependency is missing (null-pointer call -> SIGSEGV taking down the whole
// process), so we verify loadability first and report a clean error instead.
// Tests may set this to nil when using a stub library without dependencies.
var DepLibraryNames = []string{"libuki.so"}

var loadErr string

func load() error {
	if C.hgml_loaded() != 0 {
		return nil
	}
	for _, dep := range DepLibraryNames {
		cdep := C.CString(dep)
		ok := C.hgml_dep_load(cdep)
		C.free(unsafe.Pointer(cdep))
		if ok == 0 {
			loadErr = fmt.Sprintf("dependency %s not loadable: %s", dep, C.GoString(C.hgml_dlerror()))
			return fmt.Errorf("%s", loadErr)
		}
	}
	cpath := C.CString(LibraryName)
	defer C.free(unsafe.Pointer(cpath))
	if C.hgml_load(cpath) == 0 {
		missing := int(C.hgml_missing_count())
		if missing > 0 {
			loadErr = fmt.Sprintf("%s: %d symbols missing", LibraryName, missing)
		} else {
			loadErr = fmt.Sprintf("failed to load %s: %s", LibraryName, C.GoString(C.hgml_dlerror()))
		}
		return fmt.Errorf("%s", loadErr)
	}
	loadErr = ""
	return nil
}

// Init loads libhgml.so and initializes the management library.
func Init() Return {
	if err := load(); err != nil {
		traceErr("hgmlInit_v2", err)
		return ErrorUnknown
	}
	ret := Return(C.w_init())
	trace("hgmlInit_v2", ret)
	return ret
}

// Shutdown shuts down the management library (a no-op when not loaded).
func Shutdown() Return {
	if C.hgml_loaded() == 0 {
		return Success
	}
	ret := Return(C.w_shutdown())
	trace("hgmlShutdown", ret)
	return ret
}

// DeviceGetCount returns the number of whole-card devices.
func DeviceGetCount() (int, Return) {
	var count C.uint
	ret := Return(C.w_get_count(&count))
	trace("hgmlDeviceGetCount_v2", ret, "count", int(count))
	return int(count), ret
}

// DeviceGetHandleByIndex returns a whole-card device handle by index.
func DeviceGetHandleByIndex(index int) (Device, Return) {
	var h C.hgmlDevice_t
	ret := Return(C.w_get_handle(C.uint(index), &h))
	trace("hgmlDeviceGetHandleByIndex_v2", ret, "index", index)
	return Device{handle: h}, ret
}

// DeviceGetHandleByPciBusId returns a device handle by PCI bus id.
func DeviceGetHandleByPciBusId(pci string) (Device, Return) {
	cpci := C.CString(pci)
	defer C.free(unsafe.Pointer(cpci))
	var h C.hgmlDevice_t
	ret := Return(C.w_get_handle_pci(cpci, &h))
	trace("hgmlDeviceGetHandleByPciBusId", ret, "pci", pci)
	return Device{handle: h}, ret
}

// SystemGetDriverVersion returns the driver version string.
func SystemGetDriverVersion() (string, Return) {
	buf := make([]C.char, driverBufferSize)
	ret := Return(C.w_get_drv_ver(&buf[0], C.uint(len(buf))))
	trace("hgmlSystemGetDriverVersion", ret, "version", C.GoString(&buf[0]))
	return C.GoString(&buf[0]), ret
}

// ErrorString returns the description of a return code.
func ErrorString(r Return) string {
	return C.GoString(C.w_error_string(C.hgmlReturn_t(r)))
}

// LoadError returns the most recent dlopen failure description (for diagnostics).
func LoadError() string {
	return loadErr
}

// trace emits a V(8) call-trace log (function name, return code, key-value details).
func trace(fn string, ret Return, kv ...any) {
	args := append([]any{"ret", int(ret)}, kv...)
	logger().V(8).Info("hgml call", append([]any{"fn", fn}, args...)...)
}

// traceErr emits a V(8) error log (load/init failures).
func traceErr(fn string, err error) {
	logger().V(8).Info("hgml call failed", "fn", fn, "error", err)
}
