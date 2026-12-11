// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package specs

type Report struct {
	CheckingItems  map[CheckerName][]*CheckingItem `json:"checkingItems,omitempty"`
	Data           map[CheckerName]any             `json:"data,omitempty"`
	Devices        map[DeviceType][]Device         `json:"devices,omitempty"`
	State          ReportState                     `json:"state,omitempty"`
	Summary        ReportSummary                   `json:"summary,omitempty"`
	CheckerResults map[CheckerName]*Result         `json:"checkerResults,omitempty"`
}

func NewReport() *Report {
	return &Report{
		CheckingItems: map[CheckerName][]*CheckingItem{},
		Data:          map[CheckerName]any{},
		Summary:       ReportSummary{},
	}
}

type ReportSummary struct {
	Total     int `json:"total,omitempty"`
	Succeeded int `json:"succeeded,omitempty"`
	Failed    int `json:"failed,omitempty"`
	Skipped   int `json:"skipped,omitempty"`
}

type ReportState string

const (
	ReportStateSucceeded ReportState = "Succeeded"
	ReportStateFailed    ReportState = "Failed"
	ReportStateSkipped   ReportState = "Skipped"
	ReportStateUnknown   ReportState = ""
)

type SimpleReport struct {
	Name      string                `json:"name,omitempty"`
	Version   string                `json:"version,omitempty"`
	Timestamp uint64                `json:"timestamp,omitempty"`
	Items     []*SimpleCheckingItem `json:"checkingItems,omitempty"`
	BootId    string                `json:"bootId,omitempty"`
}

const Version = "v1"
