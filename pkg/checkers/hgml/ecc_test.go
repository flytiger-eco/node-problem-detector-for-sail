// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
)

func TestGetECCModeEnabled(t *testing.T) {
	dev := &fakeDevice{eccCur: hgml.FeatureEnabled, eccPend: hgml.FeatureEnabled}
	mode, err := GetECCModeEnabled("GPU-x", dev)
	assert.NoError(t, err)
	assert.True(t, mode.EnabledCurrent)
	assert.True(t, mode.EnabledPending)
}

func TestGetECCModeEnabled_Disabled(t *testing.T) {
	dev := &fakeDevice{eccCur: hgml.FeatureDisabled, eccPend: hgml.FeatureEnabled}
	mode, err := GetECCModeEnabled("GPU-x", dev)
	assert.NoError(t, err)
	assert.False(t, mode.EnabledCurrent)
	assert.True(t, mode.EnabledPending)
}

func TestGetECCModeEnabled_Error(t *testing.T) {
	dev := &fakeDevice{eccModeRet: hgml.ErrorUnknown}
	_, err := GetECCModeEnabled("GPU-x", dev)
	assert.Error(t, err)
}

func TestGetECCErrors(t *testing.T) {
	dev := &fakeDevice{
		totalEcc: map[[2]int]uint64{
			{int(hgml.MemoryErrorTypeUncorrected), int(hgml.VolatileEcc)}: 2,
		},
		retiredPend: hgml.FeatureEnabled,
	}
	errs, err := GetECCErrors("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.True(t, errs.FoundPendingRetiredPages)
	assert.Equal(t, uint64(2), errs.Volatile.Uncorrected)
	assert.Zero(t, errs.Aggregate.Uncorrected)

	// JSON/YAML serialization works
	_, err = errs.JSON()
	assert.NoError(t, err)
	_, err = errs.YAML()
	assert.NoError(t, err)
}

func TestGetECCErrors_RetiredNotSupported(t *testing.T) {
	dev := &fakeDevice{retiredRet: hgml.ErrorNotSupported}
	errs, err := GetECCErrors("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.False(t, errs.FoundPendingRetiredPages)
}

func TestGetECCErrors_RetiredError(t *testing.T) {
	dev := &fakeDevice{retiredRet: hgml.ErrorUnknown}
	_, err := GetECCErrors("GPU-x", dev, logr.Discard())
	assert.Error(t, err)
}

func TestGetECCErrors_TotalNotSupported(t *testing.T) {
	// totals Not Supported -> skipped, counts stay 0
	dev := &fakeDevice{totalEccRet: hgml.ErrorNotSupported}
	errs, err := GetECCErrors("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Zero(t, errs.Volatile.Uncorrected)
}

func TestGetECCErrors_TotalError(t *testing.T) {
	dev := &fakeDevice{totalEccRet: hgml.ErrorUnknown}
	_, err := GetECCErrors("GPU-x", dev, logr.Discard())
	assert.Error(t, err)
}

func TestRemappedRows(t *testing.T) {
	dev := &fakeDevice{remapCorr: 1, remapUnc: 2, remapPend: true, remapFail: false}
	rr, err := GetRemappedRows("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Equal(t, 1, rr.RemappedDueToCorrectableErrors)
	assert.Equal(t, 2, rr.RemappedDueToUncorrectableErrors)
	assert.True(t, rr.RequiresReset())
	assert.False(t, rr.QualifiesForRMA())
}

func TestRemappedRows_Error(t *testing.T) {
	dev := &fakeDevice{remapRet: hgml.ErrorUnknown}
	_, err := GetRemappedRows("GPU-x", dev, logr.Discard())
	assert.Error(t, err)
}

func TestRemappedRows_QualifiesForRMA(t *testing.T) {
	dev := &fakeDevice{remapFail: true, remapUnc: 3}
	rr, err := GetRemappedRows("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.True(t, rr.QualifiesForRMA())
}
