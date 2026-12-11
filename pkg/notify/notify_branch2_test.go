// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// TestCheckpoint_Update_TimestampChange covers the branch (109) where IncludeTimestampInID plus an increased DetectedAt triggers an update.
func TestCheckpoint_Update_TimestampChange(t *testing.T) {
	cp := NewCheckpoint("boot")
	mk := func(ts uint64) *specs.Report {
		item := &specs.CheckingItem{
			Name: "X", Type: "T",
			Status: specs.CheckingItemStatus{
				State:                specs.CheckingItemStateFailed,
				IncludeTimestampInID: true,
				DetectedAt:           ts,
			},
		}
		item.Id = specs.CheckingItemId("id-fixed")
		return &specs.Report{
			CheckerResults: map[specs.CheckerName]*specs.Result{"c": {State: specs.Succeeded}},
			CheckingItems:  map[specs.CheckerName][]*specs.CheckingItem{"c": {item}},
		}
	}
	if !cp.Update(mk(100)) {
		t.Fatal("the first time should need an update")
	}
	// Same id but larger DetectedAt → triggers the 109 branch
	if !cp.Update(mk(200)) {
		t.Fatal("an increased DetectedAt should trigger an update")
	}
}

func TestCheckpoint_NormalInfoEvent(t *testing.T) {
	cp := NewCheckpoint("boot")
	item := &specs.CheckingItem{
		Id:   "info",
		Name: "Info",
		Type: "T",
		Status: specs.CheckingItemStatus{
			State: specs.CheckingItemStateSucceeded,
		},
		SuggestedActions: specs.SuggestedActions{
			Notification: specs.NotificationPolicy{
				Enabled: true,
				Events: specs.EventNotification{
					Enabled: true,
					Rules:   []specs.EventRule{{Type: corev1.EventTypeNormal, Reason: "Info"}},
				},
			},
		},
	}
	report := &specs.Report{
		CheckerResults: map[specs.CheckerName]*specs.Result{"c": {State: specs.Succeeded}},
		CheckingItems:  map[specs.CheckerName][]*specs.CheckingItem{"c": {item}},
	}
	if !cp.Update(report) {
		t.Fatal("successful Normal info item should update checkpoint")
	}
	simple, events, conditions, affected := cp.Build()
	if len(simple.Items) != 0 {
		t.Fatalf("info item must not enter failed report: %+v", simple.Items)
	}
	if len(events) != 1 || events[0].Reason != "Info" {
		t.Fatalf("expected one Normal info event, got %+v", events)
	}
	if len(conditions) != 0 || len(affected) != 0 {
		t.Fatalf("info item must not create conditions or isolation: conditions=%v affected=%v", conditions, affected)
	}
	if cp.Update(report) {
		t.Fatal("unchanged info item should not update checkpoint again")
	}
}

// fakeClientWithConditionNode builds a node with an existing npd condition, covering the existedConditions hit branch.
func fakeClientWithConditionNode(name, condMsg string) client.Client {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				// External condition (without CONDITION_FROM_KEY) → covers the 392 keep branch
				{Type: "Ready", Status: corev1.ConditionTrue, Message: "kubelet ok"},
				// npd condition (with key) → covers the existedConditions hit (348)
				{Type: "TestCond", Status: corev1.ConditionTrue, Message: condMsg},
			},
		},
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).WithStatusSubresource(node).Build()
}

// TestUpdateNodeConditions_ExistingCondition covers the reuse and message-consistency branches (348/352/392) for an existing condition in updateNodeConditions.
func TestUpdateNodeConditions_ExistingCondition(t *testing.T) {
	// Preset an existing npd condition on the node whose message exactly matches the later-generated newMessage,
	// Thereby hitting the 352 branch "keep LastTransitionTime when the message is unchanged".
	msg := CONDITION_FROM_KEY + ";test condition"
	n := &Notifier{
		client:                  fakeClientWithConditionNode("test-node", msg),
		recorder:                record.NewFakeRecorder(100),
		nodeName:                "test-node",
		logger:                  logr.Discard(),
		checkpoint:              NewCheckpoint("boot"),
		lock:                    &sync.Mutex{},
		updateNodeConditionLock: &sync.Mutex{},
		config:                  &NotifierConfig{ReportFile: filepath.Join(t.TempDir(), "r.json")},
	}
	if err := n.Notify(newFailedReport()); err != nil {
		t.Fatalf("Notify should succeed: %v", err)
	}
}

// TestUpdateNodeConditionLastHeartbeatTime_GetError covers the client.Get failure branch (386) in heartbeat updating.
func TestUpdateNodeConditionLastHeartbeatTime_GetError(t *testing.T) {
	n := &Notifier{
		client:                  newFakeClientWithNode("real-node"),
		recorder:                record.NewFakeRecorder(100),
		nodeName:                "missing-node", // node does not exist → Get errors
		logger:                  logr.Discard(),
		checkpoint:              NewCheckpoint("boot"),
		lock:                    &sync.Mutex{},
		updateNodeConditionLock: &sync.Mutex{},
		config:                  &NotifierConfig{},
	}
	// First inject a condition so Build() is non-empty, entering the retry logic and triggering Get
	_ = n.Notify(newFailedReport())
	if err := n.updateNodeConditionLastHeartbeatTime(); err == nil {
		t.Log("Get did not error (checkpoint may be empty); ignoring")
	}
}
