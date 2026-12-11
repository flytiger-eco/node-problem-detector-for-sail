// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/agiledragon/gomonkey/v2"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
)

func newFakeClientWithNode(name string) client.Client {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).WithStatusSubresource(node).Build()
}

// Construct a report containing a failed checking item (with event + condition notifications)
func newFailedReport() *specs.Report {
	item := &specs.CheckingItem{
		Name: "TestFailItem",
		Type: "TEST",
		SuggestedActions: specs.SuggestedActions{
			IsolateDevicePolicy: specs.IsolateDevicePolicyNone,
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules:   []specs.EventRule{{Type: "Warning", Reason: "TestReason", Message: "test event"}},
				},
				Conditions: specs.ConditionNotification{
					Enabled: true,
					Rules:   []specs.ConditionRule{{Type: "TestCond", Reason: "TestCondReason", Message: "test condition"}},
				},
			},
		},
		Status: specs.CheckingItemStatus{
			State:   specs.CheckingItemStateFailed,
			Message: "failed",
		},
	}
	item.Id = specs.CheckingItemId("test-fail-id")
	return &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{"c": {State: specs.Succeeded}},
		CheckingItems:  map[specs.CheckerName][]*specs.CheckingItem{"c": {item}},
	}
}

func TestBuildSimpleReport(t *testing.T) {
	r := &specs.SimpleReport{Name: "x"}
	t.Run("success", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "sub", "r.json")
		if err := buildSimpleReport(f, r); err != nil {
			t.Fatalf("should succeed: %v", err)
		}
	})
	t.Run("mkdir-error", func(t *testing.T) {
		if err := buildSimpleReport("/dev/null/x/r.json", r); err == nil {
			t.Fatal("mkdir failure must return an error")
		}
	})
}

func TestNewNotifier(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		n, err := NewNotifier(&NotifierConfig{}, nil, nil, nil)
		if err != nil || n == nil {
			t.Fatalf("should succeed: n=%v err=%v", n, err)
		}
	})
	t.Run("bootid-error", func(t *testing.T) {
		p := gomonkey.ApplyFunc(utils.GetBootId, func() (string, error) { return "", errors.New("boom") })
		defer p.Reset()
		if _, err := NewNotifier(&NotifierConfig{}, nil, nil, nil); err == nil {
			t.Fatal("GetBootId should return an error on failure")
		}
	})
}

func TestNotifier_Run_CtxDone(t *testing.T) {
	n := &Notifier{
		logger:                  logr.Discard(),
		lock:                    &sync.Mutex{},
		updateNodeConditionLock: &sync.Mutex{},
		checkpoint:              NewCheckpoint("b"),
		config: &NotifierConfig{
			ReportChan: make(chan *specs.Report),
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { n.Run(ctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit within the timeout")
	}
}

func newTestNotifierWithClient(t *testing.T) *Notifier {
	t.Helper()
	return &Notifier{
		client:                  newFakeClientWithNode("test-node"),
		recorder:                record.NewFakeRecorder(100),
		nodeName:                "test-node",
		logger:                  logr.Discard(),
		checkpoint:              NewCheckpoint("boot"),
		lock:                    &sync.Mutex{},
		updateNodeConditionLock: &sync.Mutex{},
		config:                  &NotifierConfig{ReportFile: filepath.Join(t.TempDir(), "r.json")},
	}
}

func TestNotifier_Notify(t *testing.T) {
	n := newTestNotifierWithClient(t)
	if err := n.Notify(newFailedReport()); err != nil {
		t.Fatalf("Notify should succeed: %v", err)
	}
	// Notify the same report again, hitting the needUpdate=false branch
	if err := n.Notify(newFailedReport()); err != nil {
		t.Fatalf("Notify(2) should succeed: %v", err)
	}
}

func TestNotifier_UpdateNodeConditionLastHeartbeatTime(t *testing.T) {
	t.Run("empty-early-return", func(t *testing.T) {
		n := newTestNotifierWithClient(t)
		if err := n.updateNodeConditionLastHeartbeatTime(); err != nil {
			t.Fatalf("an empty condition should return nil: %v", err)
		}
	})
	t.Run("with-conditions", func(t *testing.T) {
		n := newTestNotifierWithClient(t)
		// First Notify writes the condition to the node and the checkpoint
		if err := n.Notify(newFailedReport()); err != nil {
			t.Fatalf("Notify: %v", err)
		}
		if err := n.updateNodeConditionLastHeartbeatTime(); err != nil {
			t.Fatalf("updating the heartbeat should succeed: %v", err)
		}
	})
}
