// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// Package kmsgwatcher provides a kernel log (/dev/kmsg) watcher that directly
// uses github.com/euank/go-kmsg-parser/v3, replacing the node-problem-detector
// dependency. This eliminates the need to patch vendored source files.
//
// Errors from the kmsg parser are written directly to os.Stderr via a custom
// logger, bypassing klog redirection (klog.SetLogger may redirect output to
// a file via DEBUG_LOG_FILE).

package kmsgwatcher

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/euank/go-kmsg-parser/v3/kmsgparser"
)

// stderrLogger implements kmsgparser.Logger, writing all messages to os.Stderr.
// This bypasses klog redirection and the upstream StandardLogger bugs
// (Errorf prefix is [INFO], nil logger silently discards messages).
type stderrLogger struct{}

func (stderrLogger) Warningf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "[kmsg] [WARNING] "+format+"\n", args...)
}

func (stderrLogger) Infof(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "[kmsg] [INFO] "+format+"\n", args...)
}

func (stderrLogger) Errorf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "[kmsg] [ERROR] "+format+"\n", args...)
}

type kmsgWatcher struct {
	cfg       WatcherConfig
	parser    kmsgparser.Parser
	logCh     chan *Log
	closeOnce sync.Once
	stopCh    chan struct{}
}

// New creates a kmsg watcher with the given config.
func New(cfg WatcherConfig) LogWatcher {
	return &kmsgWatcher{
		cfg:    cfg,
		logCh:  make(chan *Log, 100),
		stopCh: make(chan struct{}),
	}
}

func (k *kmsgWatcher) Watch() (<-chan *Log, error) {
	parser, err := kmsgparser.NewParser(kmsgparser.WithLogger(stderrLogger{}))
	if err != nil {
		return nil, fmt.Errorf("failed to create kmsg parser: %w", err)
	}
	k.parser = parser

	go k.watchLoop()
	return k.logCh, nil
}

func (k *kmsgWatcher) Stop() {
	k.closeOnce.Do(func() {
		close(k.stopCh)
		if err := k.parser.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "[kmsg] failed to close parser: %v\n", err)
		}
	})
}

func (k *kmsgWatcher) watchLoop() {
	kmsgs := make(chan kmsgparser.Message, 100)
	parseErr := make(chan error, 1)

	go func() {
		parseErr <- k.parser.Parse(kmsgs)
	}()

	defer func() {
		k.closeOnce.Do(func() {
			if err := k.parser.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "[kmsg] failed to close parser: %v\n", err)
			}
		})
		close(k.logCh)
	}()

	for {
		select {
		case <-k.stopCh:
			return
		case msg, ok := <-kmsgs:
			if !ok {
				if err := <-parseErr; err != nil {
					fmt.Fprintf(os.Stderr, "[kmsg] parser error: %v\n", err)
				} else {
					fmt.Fprintf(os.Stderr, "[kmsg] channel closed\n")
				}
				return
			}
			if msg.Message == "" {
				continue
			}
			k.logCh <- &Log{
				Message:   strings.TrimSpace(msg.Message),
				Timestamp: msg.Timestamp,
			}
		}
	}
}
