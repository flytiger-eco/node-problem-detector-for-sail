// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
)

func TestGetIcnLink_States(t *testing.T) {
	dev := &fakeDevice{
		icnStates: map[int]hgml.EnableState{
			0: hgml.FeatureEnabled,
			1: hgml.FeatureDisabled,
		},
		fieldValues: map[uint32]uint64{
			hgml.FiDevIcnLinkThroughputRawTx: 100,
			hgml.FiDevIcnLinkThroughputRawRx: 200,
		},
	}
	icn, err := GetIcnLink("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Len(t, icn.States, 2)
	assert.False(t, icn.States.AllEnabled())
	// two links, TX=100KiB/RX=200KiB each -> the totals double
	assert.Equal(t, uint64(2*100*1024), icn.States.TotalThroughputRawTxBytes())
	assert.Equal(t, uint64(2*200*1024), icn.States.TotalThroughputRawRxBytes())
}

func TestGetIcnLink_AllEnabled(t *testing.T) {
	dev := &fakeDevice{
		icnStates: map[int]hgml.EnableState{0: hgml.FeatureEnabled, 1: hgml.FeatureEnabled},
	}
	icn, err := GetIcnLink("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.True(t, icn.States.AllEnabled())
}

func TestGetIcnLink_NoneSupported(t *testing.T) {
	dev := &fakeDevice{icnStates: map[int]hgml.EnableState{}}
	icn, err := GetIcnLink("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Empty(t, icn.States)
}

func TestGetIcnLink_QueryErrorSkipped(t *testing.T) {
	// an unknown error for one link -> that link is skipped without aborting
	dev := &fakeDevice{icnRet: hgml.ErrorUnknown}
	icn, err := GetIcnLink("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Empty(t, icn.States)
}

func TestGetIcnLink_FieldValuesFail(t *testing.T) {
	// throughput field query failure -> link state still present, throughput is 0
	dev := &fakeDevice{
		icnStates: map[int]hgml.EnableState{0: hgml.FeatureEnabled},
		fieldsRet: hgml.ErrorUnknown,
	}
	icn, err := GetIcnLink("GPU-x", dev, logr.Discard())
	assert.NoError(t, err)
	assert.Len(t, icn.States, 1)
	assert.Zero(t, icn.States[0].ThroughputRawTxBytes)
}
