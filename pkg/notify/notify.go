// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/utils"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
)

var runscheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(runscheme))

	utilruntime.Must(corev1.AddToScheme(runscheme))
}

type Checkpoint struct {
	initialized bool
	bootId      string
	items       map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem
	lock        *sync.Mutex
	logger      logr.Logger
}

func NewCheckpoint(bootId string) *Checkpoint {
	logger := log.GetLogger().WithName("checkpoint")
	return &Checkpoint{
		items:  make(map[specs.CheckerName]map[specs.CheckingItemId]*specs.CheckingItem),
		lock:   new(sync.Mutex),
		logger: logger,
		bootId: bootId,
	}
}

func (c *Checkpoint) SetInitialized() {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.initialized = true
}

func (c *Checkpoint) IsInitialized() bool {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.initialized
}

func (c *Checkpoint) Update(report *specs.Report) bool {
	c.lock.Lock()
	defer c.lock.Unlock()
	defer func() {
		c.logger.V(6).Info("notifier checkpoint data", "checkpoint", c.items)
	}()
	var updateChecker = func(name specs.CheckerName) bool {
		needUpdate := false
		trackedItems := map[specs.CheckingItemId]*specs.CheckingItem{}
		previousItems := c.items[name]
		if previousItems == nil {
			previousItems = make(map[specs.CheckingItemId]*specs.CheckingItem)
		}
		// When the checker status is failed, the data from this checker run is considered failed and the update is skipped
		if report.CheckerResults == nil ||
			report.CheckerResults[name] == nil ||
			report.CheckerResults[name].State == specs.Failed {
			return needUpdate
		}

		if len(report.CheckingItems) != 0 && len(report.CheckingItems[name]) > 0 {
			for _, item := range report.CheckingItems[name] {
				if item.Status.State == specs.CheckingItemStateFailed || isNormalInfoItem(item) {
					trackedItems[item.Id] = item
				}
			}
		}

		if len(trackedItems) != len(previousItems) {
			needUpdate = true
		} else {
			for k, item := range trackedItems {
				previousItem := previousItems[k]
				if previousItem == nil {
					needUpdate = true
					break
				}
				// If the item opts into timestamp-based identity, treat a new
				// DetectedAt as a genuine change so the condition ID and TTL
				// are reset for every fresh hardware event.
				if item.Status.IncludeTimestampInID &&
					item.Status.DetectedAt > previousItem.Status.DetectedAt {
					needUpdate = true
					break
				}
			}
		}

		if needUpdate {
			c.items[name] = trackedItems
		}

		return needUpdate
	}

	needUpdate := false
	for name := range report.CheckerResults {
		if updateChecker(name) {
			needUpdate = true
		}
	}

	return needUpdate
}

// isNormalInfoItem identifies successful informational checks that explicitly
// request a Normal event. They participate in checkpoint diffing and event
// emission, but are not included in the failed-item report.
func isNormalInfoItem(item *specs.CheckingItem) bool {
	if item == nil || item.Status.State != specs.CheckingItemStateSucceeded ||
		!item.SuggestedActions.Notification.Enabled ||
		!item.SuggestedActions.Notification.Events.Enabled {
		return false
	}
	for _, event := range item.SuggestedActions.Notification.Events.Rules {
		if event.Type == corev1.EventTypeNormal {
			return true
		}
	}
	return false
}

func (c *Checkpoint) Build() (*specs.SimpleReport, []specs.EventRule, map[string]specs.ConditionRule, map[specs.AffectedDevice]bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	events := []specs.EventRule{}
	conditions := map[string]specs.ConditionRule{}
	affectedDevices := map[specs.AffectedDevice]bool{}

	simpleReport := &specs.SimpleReport{
		Name:    "SailNpdReport",
		Version: specs.Version,
		Items:   []*specs.SimpleCheckingItem{},
		BootId:  c.bootId,
	}

	for _, items := range c.items {
		for _, item := range items {
			isFailed := item.Status.State == specs.CheckingItemStateFailed
			isInfo := isNormalInfoItem(item)
			if !isFailed && !isInfo {
				continue
			}
			if isFailed {
				simpleReport.Items = append(simpleReport.Items, &specs.SimpleCheckingItem{
					Name:            item.Name,
					Type:            item.Type,
					State:           item.Status.State,
					Message:         item.Status.Message,
					AffectedDevices: item.Status.AffectedDevices,
					DetectedAt:      item.Status.DetectedAt,
				})

				if item.SuggestedActions.IsolateDevicePolicy != specs.IsolateDevicePolicyNone {
					for _, d := range item.Status.AffectedDevices {
						affectedDevices[d] = true
					}
				}
			}

			if !item.SuggestedActions.Notification.Enabled {
				continue
			}

			if item.SuggestedActions.Notification.Events.Enabled {
				events = append(events, item.SuggestedActions.Notification.Events.Rules...)
			}

			if isFailed && item.SuggestedActions.Notification.Conditions.Enabled {
				for _, v := range item.SuggestedActions.Notification.Conditions.Rules {
					conditions[v.Type] = v
				}

			}
		}
	}
	simpleReport.Timestamp = uint64(time.Now().Unix())
	return simpleReport, events, conditions, affectedDevices
}

type Notifier struct {
	config                  *NotifierConfig
	recorder                record.EventRecorder
	client                  client.Client
	kubeClient              *kubernetes.Clientset
	checkpoint              *Checkpoint
	nodeName                string
	logger                  logr.Logger
	node                    *corev1.Node
	bootId                  string
	lock                    *sync.Mutex
	updateNodeConditionLock *sync.Mutex
}

func NewNotifier(config *NotifierConfig, clientSet *kubernetes.Clientset, recorder record.EventRecorder, cli client.Client) (*Notifier, error) {
	logger := log.GetLogger().WithName("notifier")

	nodeName := utils.GetNodeName()
	bootId, err := utils.GetBootId()
	if err != nil {
		return nil, err
	}

	n := &Notifier{
		client:                  cli,
		kubeClient:              clientSet,
		recorder:                recorder,
		nodeName:                nodeName,
		logger:                  logger,
		checkpoint:              NewCheckpoint(bootId),
		lock:                    new(sync.Mutex),
		updateNodeConditionLock: new(sync.Mutex),
		config:                  config,
	}

	return n, nil
}

func (n *Notifier) Run(ctx context.Context) {

	if n.config.ReportFile != "" {
		os.MkdirAll(path.Dir(n.config.ReportFile), 0755)
	}

	dur := 10 * time.Minute
	if n.config.UpdateNodeConditionLastHeartbeatTimeInterval >= 5 {
		dur = time.Duration(n.config.UpdateNodeConditionLastHeartbeatTimeInterval) * time.Minute
	}
	ticker := time.NewTicker(dur)
	for {
		select {
		case <-ctx.Done():
			return
		case report := <-n.config.ReportChan:
			if err := n.Notify(report); err != nil {
				n.logger.Error(err, "notify failed")
			}
		case <-ticker.C:
			if err := n.updateNodeConditionLastHeartbeatTime(); err != nil {
				n.logger.Error(err, "update node condition last transition time failed")
			}
		}
	}
}

func (n *Notifier) Notify(reports ...*specs.Report) error {
	n.lock.Lock()
	defer n.lock.Unlock()
	needUpdate := false
	for _, report := range reports {
		if n.checkpoint.Update(report) || !n.checkpoint.IsInitialized() {
			needUpdate = true
		}
		n.logger.V(10).Info("accept report to notify", "report", report)
	}

	if needUpdate {
		simpleReport, events, conditions, _ := n.checkpoint.Build()
		n.logger.V(1).Info("update node conditions", "newConditions", conditions)
		if err := n.updateNodeConditions(conditions); err != nil {
			n.logger.Error(err, "update node conditions failed")
		} else {
			n.checkpoint.SetInitialized()
		}

		n.emitEvents(events)

		if n.config.ReportFile != "" {
			if err := buildSimpleReport(n.config.ReportFile, simpleReport); err != nil {
				n.logger.Error(err, "failed to save report", "file", n.config.ReportFile)
			}
		}
	}

	return nil
}

func (n *Notifier) emitEvents(events []specs.EventRule) {
	if len(events) > 0 {
		n.logger.V(1).Info("emit events", "events", events)
	}
	for _, event := range events {
		var nodeObj client.Object = &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: n.nodeName}}

		// If the UID is known, set it to improve performance (optional)
		if n.node != nil {
			nodeObj.SetUID(n.node.UID)
		}
		// Send events using the EventRecorder
		n.recorder.Eventf(
			nodeObj,
			event.Type,
			event.Reason,
			"%s", event.Message,
		)
	}
}

func (n *Notifier) updateNodeConditions(conditions map[string]specs.ConditionRule) error {
	n.updateNodeConditionLock.Lock()
	defer n.updateNodeConditionLock.Unlock()
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		node := &corev1.Node{}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := n.client.Get(ctx, client.ObjectKey{Name: n.nodeName}, node); err != nil {
			return err
		}

		newConditions := []corev1.NodeCondition{}
		existedConditions := map[corev1.NodeConditionType]*corev1.NodeCondition{}
		for _, condition := range node.Status.Conditions {
			if !strings.Contains(condition.Message, CONDITION_FROM_KEY) {
				newConditions = append(newConditions, condition)
			} else {
				existedConditions[condition.Type] = condition.DeepCopy()
			}
		}

		for _, v := range conditions {
			condType := corev1.NodeConditionType(v.Type)
			lastTransitionTime := metav1.Now()
			newMessage := CONDITION_FROM_KEY + ";" + v.Message

			if condition, ok := existedConditions[condType]; ok {
				// Only preserve LastTransitionTime when the message is unchanged.
				// A changed message indicates a new underlying event (e.g. new TS),
				// which should be treated as a fresh transition.
				if condition.Message == newMessage {
					lastTransitionTime = condition.LastTransitionTime
				}
			}

			cond := corev1.NodeCondition{
				Type:               condType,
				Status:             corev1.ConditionTrue,
				Reason:             v.Reason,
				Message:            newMessage,
				LastHeartbeatTime:  metav1.Now(),
				LastTransitionTime: lastTransitionTime,
			}
			newConditions = append(newConditions, cond)
			n.logger.V(3).Info("update node condition", "condition", cond)
		}
		node.Status.Conditions = newConditions
		n.node = node
		return n.client.Status().Update(ctx, node)
	})
}

func (n *Notifier) updateNodeConditionLastHeartbeatTime() error {
	n.updateNodeConditionLock.Lock()
	defer n.updateNodeConditionLock.Unlock()
	_, _, conditions, _ := n.checkpoint.Build()
	if len(conditions) == 0 {
		return nil
	}
	n.logger.V(5).Info("update node condition last heartbeat time")
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		node := &corev1.Node{}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := n.client.Get(ctx, client.ObjectKey{Name: n.nodeName}, node); err != nil {
			return err
		}

		newConditions := []corev1.NodeCondition{}
		for _, condition := range node.Status.Conditions {
			if !strings.Contains(condition.Message, CONDITION_FROM_KEY) {
				newConditions = append(newConditions, condition)
				continue
			}
			condition.LastHeartbeatTime = metav1.Now()
			newConditions = append(newConditions, condition)
		}

		node.Status.Conditions = newConditions
		n.node = node
		return n.client.Status().Update(ctx, node)
	})
}

func buildSimpleReport(file string, r *specs.SimpleReport) error {
	if err := os.MkdirAll(path.Dir(file), 0755); err != nil {
		return fmt.Errorf("failed to create directory %v: %v", path.Dir(file), err)
	}
	b, err := json.MarshalIndent(r, "    ", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal report: %v", err)
	}

	return os.WriteFile(file, b, 0644)
}
