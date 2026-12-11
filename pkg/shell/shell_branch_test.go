// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"strings"
	"testing"
)

// TestShell_Run_Chroot covers the branch in Run that builds the "chroot <dir>" prefix when s.chroot != "".
func TestShell_Run_Chroot(t *testing.T) {
	// chroot into a non-existent/unprivileged directory fails, but the command construction branch (201-203) is covered.
	ret := New().Chroot("/nonexistent-chroot-dir").Command("echo", "hi").NoShell().Run()
	// The command string should contain the chroot prefix
	if !strings.Contains(ret.command, "chroot /nonexistent-chroot-dir") {
		t.Fatalf("the command should contain the chroot prefix, got %q", ret.command)
	}
}

// TestShell_Run_StartError covers the cmd.Start() failure branch (executable does not exist).
func TestShell_Run_StartError(t *testing.T) {
	ret := New().Command("this-binary-does-not-exist-xyz").NoShell().Run()
	if ret.IsSucceeded() {
		t.Fatal("a non-existent executable should fail to run")
	}
	if ret.Error() == nil {
		t.Fatal("should return an error")
	}
}
