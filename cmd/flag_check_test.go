// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	_ "github.com/flytiger-eco/node-problem-detector-for-sail/pkg/checkers"
)

func TestHgmlFlagsRegistered(t *testing.T) {
	cmd := NewCommand()
	for _, f := range []string{"hgml.CheckInterval", "hgml.LibPath", "hgml.InitialDelaySeconds", "dmesg.CheckInterval", "kernel.CheckInterval", "k8snode.CheckInterval"} {
		if cmd.Flags().Lookup(f) == nil {
			t.Errorf("flag %s not registered", f)
		}
	}
}
