// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"k8s.io/client-go/tools/record"
)

// TestRun_ReportFile covers the ReportFile MkdirAll branch and the ReportChan receive branch in Run.
func TestRun_ReportFile(t *testing.T) {
	reportChan := make(chan *specs.Report, 1)
	n := &Notifier{
		client:                  newFakeClientWithNode("test-node"),
		recorder:                record.NewFakeRecorder(100),
		nodeName:                "test-node",
		logger:                  logr.Discard(),
		checkpoint:              NewCheckpoint("boot"),
		lock:                    &sync.Mutex{},
		updateNodeConditionLock: &sync.Mutex{},
		config: &NotifierConfig{
			ReportChan: reportChan,
			ReportFile: filepath.Join(t.TempDir(), "sub", "r.json"), // triggers MkdirAll
			UpdateNodeConditionLastHeartbeatTimeInterval: 5, // covers the >=5 branch
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { n.Run(ctx); close(done) }()

	// Send a report, covering the ReportChan receive + Notify branches
	reportChan <- newFailedReport()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit")
	}
}
