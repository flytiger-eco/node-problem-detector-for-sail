// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"database/sql"
	"sync/atomic"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	LogLevelDir  = "/etc/node-problem-detector-for-sail/config"
	LogLevelFile = "loglevel.txt"
)

type Handler struct {
	DB     *sql.DB
	Cache  Cache
	Config *Config
	Client client.Client
	// DevicesDirty points to the Manager's device-cache dirty flag: after a checker (e.g. hgml) updates the device table,
	// Set; the Manager reloads the device cache once on the next round accordingly. May be nil (no refresh when not assembled).
	DevicesDirty       *atomic.Bool
	totalCheckingItems []*specs.CheckingItem
	checkingItemConfig []*types.CheckItemConfig
}

type DeviceDetector func() (*specs.DeviceList, error)

type ManagerInitOption func(*Handler)

func WithClient(c client.Client) ManagerInitOption {
	return func(h *Handler) {
		h.Client = c
	}
}
