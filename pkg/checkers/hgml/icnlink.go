// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"encoding/binary"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/go-logr/logr"
)

// icnLinkMaxLinks is the ICN link enumeration ceiling. Eight links are usable on a
// real PPU node; we enumerate up to 24 by convention, and links returning
// Not Supported/Not Found are skipped.
const icnLinkMaxLinks = 24

type IcnLink struct {
	// Device UUID.
	UUID string `json:"uuid"`

	// States is the list of ICN link states.
	States IcnLinkStates `json:"states"`
}

type IcnLinkStates []IcnLinkState

// AllEnabled reports whether every supported link is in the enabled state.
func (s IcnLinkStates) AllEnabled() bool {
	for _, state := range s {
		if !state.FeatureEnabled {
			return false
		}
	}
	return true
}

// TotalThroughputRawTxBytes sums the TX throughput of all links (bytes).
func (s IcnLinkStates) TotalThroughputRawTxBytes() uint64 {
	var total uint64
	for _, state := range s {
		total += state.ThroughputRawTxBytes
	}
	return total
}

// TotalThroughputRawRxBytes sums the RX throughput of all links (bytes).
func (s IcnLinkStates) TotalThroughputRawRxBytes() uint64 {
	var total uint64
	for _, state := range s {
		total += state.ThroughputRawRxBytes
	}
	return total
}

type IcnLinkState struct {
	// Link is the ICN link number.
	Link int `json:"link"`

	Supported bool `json:"supported"`

	// FeatureEnabled is true when the link is enabled.
	FeatureEnabled bool `json:"feature_enabled"`

	// ThroughputRawTxBytes is the ICN link TX throughput (incl. protocol overhead) in bytes.
	ThroughputRawTxBytes uint64 `json:"throughput_raw_tx_bytes"`
	// ThroughputRawRxBytes is the ICN link RX throughput (incl. protocol overhead) in bytes.
	ThroughputRawRxBytes uint64 `json:"throughput_raw_rx_bytes"`
}

// GetIcnLink collects the device ICN link info.
// Verified on a real PPU node: hgmlDeviceGetIcnLinkState works; IcnLinkErrorCounter and
// IcnLinkUtilizationCounter are Not Supported on PPU, so error counters are not collected
// and throughput is read via FieldValues(FiDevIcnLinkThroughputRawTx/Rx).
func GetIcnLink(uuid string, dev deviceApi, logger logr.Logger) (IcnLink, error) {
	icn := IcnLink{
		UUID: uuid,
	}

	for link := 0; link < icnLinkMaxLinks; link++ {
		state, ret := dev.GetIcnLinkState(link)
		if ret != hgml.Success {
			if ret == hgml.ErrorNotSupported || ret == hgml.ErrorNotFound || ret == hgml.ErrorInvalidArgument {
				continue
			}
			logger.V(3).Info("failed get icn link state -- skipping", "link", link, "error", hgml.ErrorString(ret))
			continue
		}

		linkState := IcnLinkState{
			Link:           link,
			Supported:      true,
			FeatureEnabled: state == hgml.FeatureEnabled,
		}

		// Throughput is read via FieldValues (the ICN utilization counter is not supported on PPU).
		values := []hgml.FieldValue{
			{FieldId: hgml.FiDevIcnLinkThroughputRawRx},
			{FieldId: hgml.FiDevIcnLinkThroughputRawTx},
		}
		if ret := dev.GetFieldValues(values); ret == hgml.Success {
			for _, value := range values {
				if value.Ret != uint32(hgml.Success) {
					continue
				}
				if value.FieldId == hgml.FiDevIcnLinkThroughputRawTx {
					linkState.ThroughputRawTxBytes = binary.NativeEndian.Uint64(value.Value[:]) * 1024 // KiB to bytes
				}
				if value.FieldId == hgml.FiDevIcnLinkThroughputRawRx {
					linkState.ThroughputRawRxBytes = binary.NativeEndian.Uint64(value.Value[:]) * 1024 // KiB to bytes
				}
			}
		} else {
			logger.V(3).Info("failed to get icn link throughput field values", "link", link, "error", hgml.ErrorString(ret))
		}

		icn.States = append(icn.States, linkState)
	}

	return icn, nil
}
