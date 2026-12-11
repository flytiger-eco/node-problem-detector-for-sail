// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package types

import "testing"

// TestCheckItemConfig_Match_NilSelector covers the c.selector == nil → return true branch in Match.
func TestCheckItemConfig_Match_NilSelector(t *testing.T) {
	c := &CheckItemConfig{Name: "x"} // Validate not called; selector is nil
	if !c.Match(map[string]string{"any": "label"}) {
		t.Fatal("Match should return true when selector is nil")
	}
}
