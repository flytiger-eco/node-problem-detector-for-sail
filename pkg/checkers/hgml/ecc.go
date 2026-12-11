// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"encoding/json"
	"fmt"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/go-logr/logr"
	"sigs.k8s.io/yaml"
)

// GetECCModeEnabled returns the current and pending ECC modes.
// The "pending" ECC mode is the target mode after the next reboot.
func GetECCModeEnabled(uuid string, dev deviceApi) (ECCMode, error) {
	result := ECCMode{
		UUID: uuid,
	}

	current, pending, ret := dev.GetEccMode()
	if ret != hgml.Success {
		return ECCMode{}, fmt.Errorf("failed to get current/pending ecc mode: %s", hgml.ErrorString(ret))
	}

	result.EnabledCurrent = current == hgml.FeatureEnabled
	result.EnabledPending = pending == hgml.FeatureEnabled

	return result, nil
}

type ECCMode struct {
	// Device UUID.
	UUID string `json:"uuid"`

	EnabledCurrent bool `json:"enabled_current"`

	// The "pending" ECC mode is the target mode after the next reboot.
	EnabledPending bool `json:"enabled_pending"`
}

type ECCErrors struct {
	// Device UUID.
	UUID string `json:"uuid"`

	FoundPendingRetiredPages bool

	// Aggregate counts persist across reboots (device lifetime).
	Aggregate ECCErrorCounts `json:"aggregate"`

	// Volatile counts reset on every driver load.
	Volatile ECCErrorCounts `json:"volatile"`
}

func (es ECCErrors) JSON() ([]byte, error) {
	return json.Marshal(es)
}

func (es ECCErrors) YAML() ([]byte, error) {
	return yaml.Marshal(es)
}

type ECCErrorCounts struct {
	// Count of correctable errors (single-bit).
	Corrected uint64 `json:"corrected"`
	// Count of uncorrectable errors (double-bit).
	Uncorrected uint64 `json:"uncorrected"`
}

// GetECCErrors collects the device ECC error overview: retired-page status plus the
// total error counts (correctable/uncorrectable x aggregate/volatile).
// On PPU (verified on a real node) per-location MemoryErrorCounter calls
// (L1/L2/SRAM) are not supported, so this function collects only the totals.
func GetECCErrors(uuid string, dev deviceApi, logger logr.Logger) (ECCErrors, error) {
	result := ECCErrors{
		UUID: uuid,
	}

	isPending, ret := dev.GetRetiredPagesPendingStatus()
	if ret != hgml.Success {
		if ret == hgml.ErrorNotSupported {
			logger.V(6).Info("get retired pages pending status not supported", "error", hgml.ErrorString(ret))
		} else {
			return result, fmt.Errorf("failed to get retired pages pending status: %s", hgml.ErrorString(ret))
		}
	} else {
		result.FoundPendingRetiredPages = isPending == hgml.FeatureEnabled
	}

	queries := []struct {
		name    string
		errType hgml.MemoryErrorType
		eccType hgml.EccCounterType
		assign  func(uint64)
	}{
		{"(aggregate, corrected)", hgml.MemoryErrorTypeCorrected, hgml.AggregateEcc, func(v uint64) { result.Aggregate.Corrected = v }},
		{"(aggregate, uncorrected)", hgml.MemoryErrorTypeUncorrected, hgml.AggregateEcc, func(v uint64) { result.Aggregate.Uncorrected = v }},
		{"(volatile, corrected)", hgml.MemoryErrorTypeCorrected, hgml.VolatileEcc, func(v uint64) { result.Volatile.Corrected = v }},
		{"(volatile, uncorrected)", hgml.MemoryErrorTypeUncorrected, hgml.VolatileEcc, func(v uint64) { result.Volatile.Uncorrected = v }},
	}
	for _, q := range queries {
		v, ret := dev.GetTotalEccErrors(q.errType, q.eccType)
		if ret != hgml.Success {
			if ret == hgml.ErrorNotSupported {
				logger.V(3).Info("get total ecc errors not supported", "query", q.name, "error", hgml.ErrorString(ret))
				continue
			}
			return result, fmt.Errorf("%s failed to get total ecc errors: %s", q.name, hgml.ErrorString(ret))
		}
		q.assign(v)
	}

	return result, nil
}
