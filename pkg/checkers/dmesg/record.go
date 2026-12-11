// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package dmesg

import (
	"regexp"
	"strings"

	dbpkg "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/db"
	kmsgwatcher "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/kmsgwatcher"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

type Record interface {
	Parse(logger logr.Logger, line *kmsgwatcher.Log) (*dbpkg.DmesgTableRow, error)
}

type PpuXidData struct {
	Message string `json:"message" yaml:"message"`
	PCI     string `json:"pci" yaml:"pci"`
	XID     string `json:"xid" yaml:"xid"`
	PpuId   string `json:"ppuId,omitempty" yaml:"ppuId,omitempty"`
	Index   string `json:"index,omitempty" yaml:"index,omitempty"`
}

// ppuXidRecord parses PPU (alixpu) XID logs in dmesg
// Example 1 (underscore-joined): [alixpu] PPU0011_default_gi Xid (0001:0b:00.0): 2703, pid=-1, engine fault
// Example 2 (space-separated): [alixpu] PPU0007 defgi Xid (0000:d7:00.0): 896, pid=2581144, Shader: vmid:1, ceid0-cuid0-puid3-warpid0, exception error, payload: 0xe3-hbm ecc error on data
//
// Matching strategy: the line must contain the [alixpu] keyword first (guarded twice: Parse pre-check + regex anchor),
// Then extract the stable structure "Xid (PCI): number" — the middle segment uses a non-greedy .*? match,
// Does not depend on the middle-token format between the PPU number and Xid,
// To tolerate driver log format changes (e.g. _default_gi becoming defgi).
// Whitespace tolerance: zero or more whitespace characters are allowed between Xid and (, between ) and :, and between : and the number,
// For example, "[alixpu] PPU0007 defgi Xid   (0000:d7:00.0)  : 896" also matches.
// Lines without [alixpu] (e.g. NVRM Xid) never match even if the structure fits.
var ppuXidRegex = regexp.MustCompile(
	`\[alixpu\].*?Xid\s+\(([0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-9a-fA-F]+)\)` +
		`\s*:\s*(\d+)` +
		`(?:\s*,\s*(.*))?` +
		`$`,
)

// ppuIdRegex extracts the PPU number separately (e.g. PPU0007 -> 7), decoupled from the XID main regex.
var ppuIdRegex = regexp.MustCompile(`PPU(\d+)`)

type ppuXidRecord struct{}

func NewPpuXidRecord() Record {
	return &ppuXidRecord{}
}

func (r *ppuXidRecord) Parse(logger logr.Logger, line *kmsgwatcher.Log) (*dbpkg.DmesgTableRow, error) {
	if !strings.Contains(line.Message, "[alixpu]") {
		return nil, nil
	}

	if !strings.Contains(line.Message, "Xid") {
		return nil, nil
	}

	logger.V(6).Info("log include alixpu Xid key word", "line", line)

	matches := ppuXidRegex.FindStringSubmatch(strings.TrimSpace(line.Message))
	if len(matches) < 3 {
		return nil, nil
	}

	// Extract the PPU number separately and strip leading zeros, e.g. PPU0011 -> 11; leave DevId empty when not extractable
	ppuId := ""
	if m := ppuIdRegex.FindStringSubmatch(line.Message); m != nil {
		ppuId = strings.TrimLeft(m[1], "0")
		if ppuId == "" {
			ppuId = "0"
		}
	}
	pci := matches[1]
	xid := matches[2]
	msg := strings.TrimSpace(matches[3])
	if msg == "" {
		msg = "Unknown error"
	}

	row := &dbpkg.DmesgTableRow{
		Type:      dbpkg.DmesgTableRowTypePpuXid,
		Timestamp: line.Timestamp.Unix(),
		Status:    dbpkg.TableRowStatusUnfixed,
		DevType:   specs.DeviceTypePPU,
		ErrorCode: xid,
		DevPciId:  pci,
		DevId:     specs.DeviceId(ppuId),
		Message:   msg,
	}

	logger.V(5).Info("ppu xid regex match success", "row", row, "line", line)

	return row, nil
}
