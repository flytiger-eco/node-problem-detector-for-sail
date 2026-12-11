// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// stubLibC is a fake libhgml.so in C: it implements every symbol with fixed, assertable return values.
const stubLibC = `
#include <string.h>
#include <stdio.h>
typedef int hgmlReturn_t;
typedef struct hgmlDevice_st* hgmlDevice_t;
struct hgmlDevice_st { unsigned int idx; };
static struct hgmlDevice_st devs[2] = {{0},{1}};

typedef struct {
	unsigned int fieldId; unsigned int scopeId; long long timestamp; long long latencyUsec;
	unsigned int valueType; unsigned int ret; unsigned char value[8];
} fv_t;
typedef struct {
	unsigned int version; unsigned char clusterUuid[16]; hgmlReturn_t status;
	unsigned int cliqueId; unsigned char state; unsigned int healthMask; unsigned char healthSummary;
} fabric_t;

hgmlReturn_t hgmlInit_v2(void) { return 0; }
hgmlReturn_t hgmlShutdown(void) { return 0; }
const char* hgmlErrorString(hgmlReturn_t r) { return r == 0 ? "SUCCESS" : "ERR"; }
hgmlReturn_t hgmlDeviceGetCount_v2(unsigned int* c) { *c = 2; return 0; }
hgmlReturn_t hgmlDeviceGetHandleByIndex_v2(unsigned int i, hgmlDevice_t* d) { if (i >= 2) return 6; *d = &devs[i]; return 0; }
hgmlReturn_t hgmlDeviceGetHandleByPciBusId(const char* p, hgmlDevice_t* d) { if (strcmp(p, "0000:00:00.1") == 0) { *d = &devs[1]; return 0; } return 6; }
hgmlReturn_t hgmlDeviceGetIndex(hgmlDevice_t d, unsigned int* i) { *i = d->idx; return 0; }
hgmlReturn_t hgmlDeviceGetUUID(hgmlDevice_t d, char* b, unsigned int n) { snprintf(b, n, "UUID-%u", d->idx); return 0; }
hgmlReturn_t hgmlDeviceGetName(hgmlDevice_t d, char* b, unsigned int n) { snprintf(b, n, "STUB-PPU"); return 0; }
hgmlReturn_t hgmlDeviceGetMaxMigDeviceCount(hgmlDevice_t d, unsigned int* c) { *c = 0; return 0; }
hgmlReturn_t hgmlDeviceGetMigDeviceHandleByIndex(hgmlDevice_t d, unsigned int i, hgmlDevice_t* m) { return 6; }
hgmlReturn_t hgmlDeviceGetGpuInstanceId(hgmlDevice_t d, unsigned int* i) { *i = 0; return 0; }
hgmlReturn_t hgmlDeviceGetComputeInstanceId(hgmlDevice_t d, unsigned int* i) { *i = 0; return 0; }
hgmlReturn_t hgmlDeviceGetTemperature(hgmlDevice_t d, int s, unsigned int* t) { *t = 42; return 0; }
hgmlReturn_t hgmlDeviceGetEccMode(hgmlDevice_t d, unsigned int* c, unsigned int* p) { *c = 1; *p = 1; return 0; }
hgmlReturn_t hgmlDeviceGetMemoryErrorCounter(hgmlDevice_t d, int t, int e, int l, unsigned long long* c) { if (l != 2) return 3; *c = 5; return 0; }
hgmlReturn_t hgmlDeviceGetTotalEccErrors(hgmlDevice_t d, int t, int e, unsigned long long* c) { *c = 7; return 0; }
hgmlReturn_t hgmlDeviceGetRetiredPagesPendingStatus(hgmlDevice_t d, unsigned int* p) { *p = 0; return 0; }
hgmlReturn_t hgmlDeviceGetRemappedRows(hgmlDevice_t d, int* c, int* u, unsigned int* p, unsigned int* f) { *c = 0; *u = 0; *p = 0; *f = 0; return 0; }
hgmlReturn_t hgmlDeviceGetCurrentClocksEventReasons(hgmlDevice_t d, unsigned long long* r) { *r = 0; return 0; }
hgmlReturn_t hgmlDeviceGetMaxPcieLinkWidth(hgmlDevice_t d, unsigned int* w) { *w = 16; return 0; }
hgmlReturn_t hgmlDeviceGetCurrPcieLinkWidth(hgmlDevice_t d, unsigned int* w) { *w = 16; return 0; }
hgmlReturn_t hgmlDeviceGetGpuFabricInfoV(hgmlDevice_t d, fabric_t* f) { f->state = 3; f->healthSummary = 1; f->cliqueId = 100; return 0; }
hgmlReturn_t hgmlDeviceGetIcnLinkState(hgmlDevice_t d, unsigned int l, unsigned int* s) { if (l >= 8) return 6; *s = 1; return 0; }
hgmlReturn_t hgmlDeviceGetFieldValues(hgmlDevice_t d, int n, fv_t* v) { for (int i = 0; i < n; i++) { v[i].ret = 0; unsigned long long x = 111; memcpy(v[i].value, &x, 8); } return 0; }
hgmlReturn_t hgmlSystemGetDriverVersion(char* b, unsigned int n) { snprintf(b, n, "stub-1.0"); return 0; }
hgmlReturn_t hgmlDeviceValidateInforom(hgmlDevice_t d) { return 0; }
`

// TestStubLibEndToEnd compiles the fake libhgml.so and verifies the binding end to end.
func TestStubLibEndToEnd(t *testing.T) {
	if isLoadedForTest() {
		t.Skip("library already loaded (test-order sensitive); skipping")
	}
	cc := findCC(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "stub.c")
	dst := filepath.Join(dir, "libhgml.so")
	if !assert.NoError(t, os.WriteFile(src, []byte(stubLibC), 0o644)) {
		return
	}
	out, err := exec.Command(cc, "-shared", "-fPIC", "-o", dst, src).CombinedOutput()
	if !assert.NoError(t, err, string(out)) {
		return
	}

	LibraryName = dst
	t.Cleanup(func() { LibraryName = "libhgml.so" })

	// The stub library has no private dependencies; skip the dependency pre-load guard.
	oldDeps := DepLibraryNames
	DepLibraryNames = nil
	t.Cleanup(func() { DepLibraryNames = oldDeps })

	assert.Equal(t, Success, Init())
	assert.Empty(t, LoadError())

	count, ret := DeviceGetCount()
	assert.Equal(t, Success, ret)
	assert.Equal(t, 2, count)

	ver, ret := SystemGetDriverVersion()
	assert.Equal(t, Success, ret)
	assert.Equal(t, "stub-1.0", ver)

	dev, ret := DeviceGetHandleByIndex(1)
	assert.Equal(t, Success, ret)
	assert.True(t, dev.Valid())

	idx, ret := dev.GetIndex()
	assert.Equal(t, Success, ret)
	assert.Equal(t, 1, idx)

	uuid, ret := dev.GetUUID()
	assert.Equal(t, Success, ret)
	assert.Equal(t, "UUID-1", uuid)

	name, ret := dev.GetName()
	assert.Equal(t, Success, ret)
	assert.Equal(t, "STUB-PPU", name)

	_, ret = DeviceGetHandleByIndex(5)
	assert.Equal(t, ErrorNotFound, ret)

	dev2, ret := DeviceGetHandleByPciBusId("0000:00:00.1")
	assert.Equal(t, Success, ret)
	uuid2, _ := dev2.GetUUID()
	assert.Equal(t, "UUID-1", uuid2)

	temp, ret := dev.GetTemperature(TemperatureGpu)
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint32(42), temp)

	cur, pend, ret := dev.GetEccMode()
	assert.Equal(t, Success, ret)
	assert.Equal(t, FeatureEnabled, cur)
	assert.Equal(t, FeatureEnabled, pend)

	// DRAM is supported, L1 is not
	c, ret := dev.GetMemoryErrorCounter(MemoryErrorTypeCorrected, AggregateEcc, MemoryLocationDram)
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint64(5), c)
	_, ret = dev.GetMemoryErrorCounter(MemoryErrorTypeCorrected, AggregateEcc, MemoryLocationL1Cache)
	assert.Equal(t, ErrorNotSupported, ret)

	total, ret := dev.GetTotalEccErrors(MemoryErrorTypeUncorrected, VolatileEcc)
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint64(7), total)

	pending, ret := dev.GetRetiredPagesPendingStatus()
	assert.Equal(t, Success, ret)
	assert.Equal(t, FeatureDisabled, pending)

	corr, unc, rp, rf, ret := dev.GetRemappedRows()
	assert.Equal(t, Success, ret)
	assert.Zero(t, corr)
	assert.Zero(t, unc)
	assert.False(t, rp)
	assert.False(t, rf)

	reasons, ret := dev.GetCurrentClocksEventReasons()
	assert.Equal(t, Success, ret)
	assert.Zero(t, reasons)

	mw, ret := dev.GetMaxPcieLinkWidth()
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint32(16), mw)
	cw, ret := dev.GetCurrPcieLinkWidth()
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint32(16), cw)

	fab, ret := dev.GetGpuFabricInfoV()
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint8(3), fab.State)
	assert.Equal(t, uint8(1), fab.HealthSummary)
	assert.Equal(t, uint32(100), fab.CliqueId)

	st, ret := dev.GetIcnLinkState(0)
	assert.Equal(t, Success, ret)
	assert.Equal(t, FeatureEnabled, st)
	_, ret = dev.GetIcnLinkState(20)
	assert.Equal(t, ErrorNotFound, ret)

	vals := []FieldValue{{FieldId: FiDevIcnLinkThroughputRawTx}}
	ret = dev.GetFieldValues(vals)
	assert.Equal(t, Success, ret)
	assert.Equal(t, uint32(0), vals[0].Ret)

	maxMig, ret := dev.GetMaxMigDeviceCount()
	assert.Equal(t, Success, ret)
	assert.Zero(t, maxMig)

	assert.Equal(t, Success, dev.ValidateInforom())
	assert.Equal(t, "SUCCESS", ErrorString(Success))
}

// findCC returns a usable C compiler (skips the test when none is available).
func findCC(t *testing.T) string {
	t.Helper()
	for _, cc := range []string{"cc", "gcc", "clang", os.Getenv("CC")} {
		if cc == "" {
			continue
		}
		if _, err := exec.LookPath(cc); err == nil {
			return cc
		}
	}
	t.Skip("no C compiler available")
	return ""
}
