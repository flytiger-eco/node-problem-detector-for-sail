// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package checkers

import (
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/dmesg"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/k8snode"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers/kernel"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/framework"
)

// TestInit triggers package init() (auto-registering all checkers) and verifies each checker is registered to the global Manager.
func TestInit(t *testing.T) {
	m := framework.GetManager()
	if m == nil {
		t.Fatal("GetManager returned nil")
	}

	registered := map[string]bool{}
	for _, n := range m.GetCheckerNames() {
		registered[n] = true
	}

	want := []string{
		string(hgml.CheckerName),
		string(dmesg.CheckerName),
		string(kernel.CheckerName),
		string(k8snode.CheckerName),
	}
	for _, n := range want {
		if !registered[n] {
			t.Errorf("checker %q not registered; registered: %v", n, registered)
		}
	}
}
