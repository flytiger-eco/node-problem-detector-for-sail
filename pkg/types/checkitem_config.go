// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package types

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

const (
	CheckingItemProfileLabelKey = "node.npd.io/ppu.profile"
)

type HealthMonitorConfig struct {
	Items []*CheckItemConfig `json:"items" yaml:"items"`
}

func (c *HealthMonitorConfig) Validate() error {
	existed := make(map[string]bool)
	for i, item := range c.Items {
		if existed[item.Name] {
			return fmt.Errorf("duplicated checking item name: %v", item.Name)
		}
		existed[item.Name] = true
		if err := item.Validate(i); err != nil {
			return fmt.Errorf("checking item is invalid: %v", err)
		}
	}
	return nil
}

type CheckItemConfig struct {
	Name      string                           `json:"name,omitempty" yaml:"name,omitempty"`
	Enabled   bool                             `json:"enabled,omitempty" yaml:"enabled,omitempty"`
	Selectors []corev1.NodeSelectorRequirement `json:"selector,omitempty" yaml:"selector,omitempty"`
	Actions   CheckItemActions                 `json:"actions,omitempty" yaml:"actions,omitempty"`
	selector  labels.Selector                  `json:"-" yaml:"-"`
	Args      map[string]string                `json:"args,omitempty" yaml:"args,omitempty"`
}

func (c *CheckItemConfig) Validate(index int) error {
	if c.Name == "" {
		return fmt.Errorf("name of checking item(index is %v) is empty", index)
	}
	s, errors := nodeSelectorRequirementsAsSelector(c.Selectors, nil)
	if len(errors) > 0 {
		return fmt.Errorf("selector of checkingItem(%v) is invalid: %v", c.Name, errors)
	}
	c.selector = s
	return nil
}

func (c *CheckItemConfig) Match(nodeLabels map[string]string) bool {
	if c.selector == nil {
		return true
	}
	l := labels.Set(nodeLabels)
	return c.selector.Empty() || c.selector.Matches(l)
}

type CheckItemActions struct {
	Notify         EventPolicy           `json:"event" yaml:"event"`                     // replaces eventAction
	Condition      ConditionPolicy       `json:"condition" yaml:"condition"`             // whether to report a NodeCondition
	IsolateDevices DeviceIsolationPolicy `json:"deviceIsolation" yaml:"deviceIsolation"` // GPU isolation policy
}

// Notification policy: whether to fire an Event
type EventPolicy struct {
	Enabled bool `json:"enabled" yaml:"enabled"`
}

// Condition update policy: whether to update Node.Condition
type ConditionPolicy struct {
	Enabled bool `json:"enabled" yaml:"enabled"`
}

// GPU isolation policy
type DeviceIsolationPolicy struct {
	Enabled bool `json:"enabled" yaml:"enabled"`
}

func nodeSelectorRequirementsAsSelector(
	nsm []corev1.NodeSelectorRequirement,
	path *field.Path,
) (labels.Selector, []error) {
	if len(nsm) == 0 {
		return labels.Everything(), nil
	}
	var errs []error
	selector := labels.NewSelector()
	for i, expr := range nsm {
		p := path.Index(i)
		var op selection.Operator
		switch expr.Operator {
		case corev1.NodeSelectorOpIn:
			op = selection.In
		case corev1.NodeSelectorOpNotIn:
			op = selection.NotIn
		case corev1.NodeSelectorOpExists:
			op = selection.Exists
		case corev1.NodeSelectorOpDoesNotExist:
			op = selection.DoesNotExist
		case corev1.NodeSelectorOpGt:
			op = selection.GreaterThan
		case corev1.NodeSelectorOpLt:
			op = selection.LessThan
		default:
			errs = append(errs, fmt.Errorf("unsupported operator: %q", expr.Operator))
			continue
		}
		r, err := labels.NewRequirement(expr.Key, op, expr.Values, field.WithPath(p))
		if err != nil {
			errs = append(errs, err)
		} else {
			selector = selector.Add(*r)
		}
	}
	if len(errs) != 0 {
		return nil, errs
	}
	return selector, nil
}
