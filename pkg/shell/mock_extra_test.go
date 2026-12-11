// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// TestMockShell_ContextMethod
// Verify MockShell.Context() is recorded correctly after the call and returns the mock itself (supports chaining)
// ---------------------------------------------------------------------------

func TestMockShell_ContextMethod(t *testing.T) {
	mockShellInstance := &MockShell{}
	testCtx := context.Background()

	mockShellInstance.On("Context", testCtx).Return(mockShellInstance)

	returnedShell := mockShellInstance.Context(testCtx)

	assert.Equal(t, mockShellInstance, returnedShell,
		"Context() should return the MockShell itself to support chaining")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_ContextMethod_CancelledContext
// Verify MockShell.Context() behaves correctly when given a cancelled context
// ---------------------------------------------------------------------------

func TestMockShell_ContextMethod_CancelledContext(t *testing.T) {
	mockShellInstance := &MockShell{}
	cancelledCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn() // cancel immediately

	mockShellInstance.On("Context", cancelledCtx).Return(mockShellInstance)

	returnedShell := mockShellInstance.Context(cancelledCtx)

	assert.Equal(t, mockShellInstance, returnedShell,
		"Context() should return the MockShell itself even when given a cancelled context")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_NoLoggerMethod
// Verify MockShell.NoLogger() is recorded correctly after the call and returns the mock itself
// ---------------------------------------------------------------------------

func TestMockShell_NoLoggerMethod(t *testing.T) {
	mockShellInstance := &MockShell{}

	mockShellInstance.On("NoLogger").Return(mockShellInstance)

	returnedShell := mockShellInstance.NoLogger()

	assert.Equal(t, mockShellInstance, returnedShell,
		"NoLogger() should return the MockShell itself to support chaining")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_NoLoggerMethod_ChainedWithCommand
// Verify NoLogger can be chained with Command and Run
// ---------------------------------------------------------------------------

func TestMockShell_NoLoggerMethod_ChainedWithCommand(t *testing.T) {
	mockShellInstance := &MockShell{}
	expectedResult := NewReturn().SetupMockStdout("quiet output").SetupMockExitCode(0)

	mockShellInstance.On("NoLogger").Return(mockShellInstance)
	mockShellInstance.On("Command", "echo", "quiet").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	// Chained calls: NoLogger → Command → Run
	result := mockShellInstance.NoLogger().Command("echo", "quiet").Run()

	assert.Equal(t, "quiet output", result.Stdout(),
		"Run after chained NoLogger should return the preset result")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_NoShellMethod
// Verify MockShell.NoShell() is recorded correctly after the call and returns the mock itself
// ---------------------------------------------------------------------------

func TestMockShell_NoShellMethod(t *testing.T) {
	mockShellInstance := &MockShell{}

	mockShellInstance.On("NoShell").Return(mockShellInstance)

	returnedShell := mockShellInstance.NoShell()

	assert.Equal(t, mockShellInstance, returnedShell,
		"NoShell() should return the MockShell itself to support chaining")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_NoShellMethod_ChainedWithCommandAndRun
// Verify NoShell can be chained with Command and Run
// ---------------------------------------------------------------------------

func TestMockShell_NoShellMethod_ChainedWithCommandAndRun(t *testing.T) {
	mockShellInstance := &MockShell{}
	expectedResult := NewReturn().SetupMockStdout("direct exec").SetupMockExitCode(0)

	mockShellInstance.On("NoShell").Return(mockShellInstance)
	mockShellInstance.On("Command", "ls", "/tmp").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.NoShell().Command("ls", "/tmp").Run()

	assert.True(t, result.IsSucceeded(), "the command should succeed after chained NoShell")
	assert.Equal(t, "direct exec", result.Stdout())
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_ChrootMethod
// Verify MockShell.Chroot() is recorded correctly after the call and returns the mock itself
// ---------------------------------------------------------------------------

func TestMockShell_ChrootMethod(t *testing.T) {
	mockShellInstance := &MockShell{}
	chrootDirectory := "/my/container/rootfs"

	mockShellInstance.On("Chroot", chrootDirectory).Return(mockShellInstance)

	returnedShell := mockShellInstance.Chroot(chrootDirectory)

	assert.Equal(t, mockShellInstance, returnedShell,
		"Chroot() should return the MockShell itself to support chaining")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestMockShell_ChrootMethod_ChainedWithCommandAndRun
// Verify Chroot can be chained with other methods
// ---------------------------------------------------------------------------

func TestMockShell_ChrootMethod_ChainedWithCommandAndRun(t *testing.T) {
	mockShellInstance := &MockShell{}
	expectedResult := NewReturn().SetupMockStdout("chroot output")

	mockShellInstance.On("Chroot", "/rootfs").Return(mockShellInstance)
	mockShellInstance.On("Command", "ls").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.Chroot("/rootfs").Command("ls").Run()

	assert.Equal(t, "chroot output", result.Stdout(),
		"Run after chained Chroot should return the preset result")
	mockShellInstance.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// TestShellBuilder_ChrootSetsField
// Verify the real shell.Chroot() sets the chroot field correctly and returns the same instance
// ---------------------------------------------------------------------------

func TestShellBuilder_ChrootSetsField(t *testing.T) {
	shellInstance := New().(*shell)
	chrootPath := "/my/custom/rootfs"

	returnedShell := shellInstance.Chroot(chrootPath)

	// Verify the chroot field is set correctly
	if shellInstance.chroot != chrootPath {
		t.Errorf("chroot field: expected %q, got %q", chrootPath, shellInstance.chroot)
	}
	// Verify the same instance is returned (supports chaining)
	assert.Equal(t, shellInstance, returnedShell,
		"Chroot() should return the same *shell instance to support chaining")
}

// ---------------------------------------------------------------------------
// TestShellBuilder_Chroot_EmptyStringIsIgnored
// Verify the field is not set for Chroot("") (consistent with empty-string behavior)
// ---------------------------------------------------------------------------

func TestShellBuilder_Chroot_EmptyStringIsIgnored(t *testing.T) {
	shellInstance := New().(*shell)
	// Set a value first
	shellInstance.chroot = "/original/path"

	// An empty string must not override the original value
	shellInstance.Chroot("")

	if shellInstance.chroot != "/original/path" {
		t.Errorf("Chroot(\"\") should not modify the existing chroot field, expected %q, got %q",
			"/original/path", shellInstance.chroot)
	}
}

// ---------------------------------------------------------------------------
// TestMockShell_AllUncoveredMethods_InOneChain
// Comprehensively verify Context, NoLogger, NoShell, and Chroot can be chained together
// ---------------------------------------------------------------------------

func TestMockShell_AllUncoveredMethods_InOneChain(t *testing.T) {
	mockShellInstance := &MockShell{}
	testCtx := context.Background()
	expectedResult := NewReturn().SetupMockStdout("all methods chained")

	mockShellInstance.On("Context", testCtx).Return(mockShellInstance)
	mockShellInstance.On("NoLogger").Return(mockShellInstance)
	mockShellInstance.On("NoShell").Return(mockShellInstance)
	mockShellInstance.On("Chroot", "/opt/rootfs").Return(mockShellInstance)
	mockShellInstance.On("Command", "id").Return(mockShellInstance)
	mockShellInstance.On("Run").Return(expectedResult)

	result := mockShellInstance.
		Context(testCtx).
		NoLogger().
		NoShell().
		Chroot("/opt/rootfs").
		Command("id").
		Run()

	assert.Equal(t, "all methods chained", result.Stdout(),
		"Run after full chaining should return the preset result")
	mockShellInstance.AssertExpectations(t)
}
