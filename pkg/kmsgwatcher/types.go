// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package kmsgwatcher

import "time"

// Log is a kernel log message.
type Log struct {
	Timestamp time.Time
	Message   string
}

// WatcherConfig configures the kmsg watcher.
type WatcherConfig struct {
	Plugin       string
	LogPath      string
	PluginConfig map[string]string
}

// LogWatcher watches kernel log and returns messages via a channel.
type LogWatcher interface {
	Watch() (<-chan *Log, error)
	Stop()
}
