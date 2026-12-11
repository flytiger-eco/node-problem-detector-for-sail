// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"fmt"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/go-logr/logr"
)

// RemappedRows holds the row-remapping data.
// Row remapping keeps known degraded memory locations from being used, but a device reset may be required to actually finish the remapping.
type RemappedRows struct {
	logger logr.Logger
	// Device UUID.
	UUID string `json:"uuid"`

	// Rows remapped due to correctable errors.
	RemappedDueToCorrectableErrors int `json:"remapped_due_to_correctable_errors"`

	// Rows remapped due to uncorrectable errors.
	RemappedDueToUncorrectableErrors int `json:"remapped_due_to_uncorrectable_errors"`

	// Whether remappings are pending. When true, the device needs a reset to finish the remapping.
	RemappingPending bool `json:"remapping_pending"`

	// Whether a remapping failure occurred in the past.
	RemappingFailed bool `json:"remapping_failed"`
}

func GetRemappedRows(uuid string, dev deviceApi, logger logr.Logger) (RemappedRows, error) {
	remRws := RemappedRows{
		UUID: uuid,
	}

	corrRows, uncRows, isPending, failureOccurred, ret := dev.GetRemappedRows()
	if ret != hgml.Success {
		return RemappedRows{}, fmt.Errorf("failed to get device remapped rows: %v", hgml.ErrorString(ret))
	}
	remRws.RemappedDueToCorrectableErrors = corrRows
	remRws.RemappedDueToUncorrectableErrors = uncRows
	remRws.RemappingPending = isPending
	remRws.RemappingFailed = failureOccurred
	remRws.logger = logger

	return remRws, nil
}

// RequiresReset reports whether the device needs a reset to finish row remapping.
func (r RemappedRows) RequiresReset() bool {
	return r.RemappingPending
}

// QualifiesForRMA reports whether the device meets the RMA criteria: the remapping-failed flag being set is sufficient.
func (r RemappedRows) QualifiesForRMA() bool {
	if r.RemappingFailed && r.RemappedDueToUncorrectableErrors < 8 {
		r.logger.V(3).Info("uncorrectable error count <8 but still qualifies for RMA since remapping failed", "uncorrectableErrors", r.RemappedDueToUncorrectableErrors)
	}

	return r.RemappingFailed
}
