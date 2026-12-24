// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checking"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

func TestHgmlChecker_AddCmdOptions(t *testing.T) {
	c := NewHgmlChecker()
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	c.AddCmdOptions(fs)

	assert.NotNil(t, fs.Lookup("lib-path"))
	assert.NotNil(t, fs.Lookup("initial-delay-seconds"))

	assert.NoError(t, fs.Parse([]string{}))
	assert.Equal(t, []string{"/usr/lib64", "/usr/lib"}, c.libPaths)

	assert.NoError(t, fs.Parse([]string{"--lib-path=/custom/lib", "--initial-delay-seconds=30"}))
	assert.Equal(t, []string{"/custom/lib"}, c.libPaths)
	assert.Equal(t, uint64(30), c.initialDelay)
}

func TestHgmlChecker_InitClose(t *testing.T) {
	c := NewHgmlChecker()
	assert.NoError(t, c.Init(&framework.Handler{}, logr.Discard()))
	assert.NotPanics(t, func() { c.Close() })
}

func TestHgmlChecker_NormalizeCheckingItem(t *testing.T) {
	c := NewHgmlChecker()
	c.logger = logr.Discard()

	item := findItem(checking.PpuTempIsHigh).Clone()
	item.Status.State = specs.CheckingItemStateFailed
	item.Status.DetectedAt = 1700000000
	item.Status.AffectedDevices = []specs.AffectedDevice{{ID: "1", Type: specs.DeviceTypePPU}, {ID: "0", Type: specs.DeviceTypePPU}}
	item.Status.Data = map[string]any{"info": map[string]string{"Threshold": "100"}}

	out := c.NormalizeCheckingItem([]*specs.CheckingItem{item})
	assert.Len(t, out, 1)
	msg := out[0].SuggestedActions.Notification.Events.Rules[0].Message
	// PpuIds sorted as 0,1; includes TS and data details
	assert.Contains(t, msg, "PpuIds=0,1")
	assert.Contains(t, msg, "TS=1700000000")
	assert.Contains(t, msg, "Threshold=100")

	// non-Failed items pass through unchanged
	ok := findItem(checking.PpuTempIsHigh).Clone()
	ok.Status.State = specs.CheckingItemStateSucceeded
	out = c.NormalizeCheckingItem([]*specs.CheckingItem{ok})
	assert.Len(t, out, 1)
	assert.Equal(t, specs.CheckingItemStateSucceeded, out[0].Status.State)
}

func TestHgmlChecker_ResolveDeviceIndex(t *testing.T) {
	// no DB in handler -> skip directly
	c := NewHgmlChecker()
	c.logger = logr.Discard()
	c.inst = newTestInstance(&fakeLib{count: 1, countRet: hgml.Success})
	c.resolveDeviceIndex(ppuDeviceList(1))
	assert.False(t, c.indexResolved, "must not be set without a DB")
}

func TestHgmlChecker_ResolveDeviceIndex_Success(t *testing.T) {
	c := NewHgmlChecker()
	c.logger = logr.Discard()
	c.handler = &framework.Handler{DB: newTestDB(t), DevicesDirty: nil}

	dev := &fakeDevice{valid: true, uuid: "PPU-test-uuid", index: 0}
	lib := &fakeLib{count: 1, countRet: hgml.Success, dev: dev, devRet: hgml.Success}
	c.inst = newTestInstance(lib)
	c.inst.devices[0] = &DeviceInfo{Index: 7, UUID: "PPU-test-uuid", logger: logr.Discard(), lib: lib}

	dl := ppuDeviceList(1)
	dl[specs.DeviceTypePPU].Devices[0].UUID = "PPU-test-uuid"
	c.resolveDeviceIndex(dl)
	assert.True(t, c.indexResolved)
	// the in-memory instance index is corrected to the hgml enumeration index
	assert.Equal(t, 0, c.inst.devices[0].Index)
}
