// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"errors"
	"testing"

	"github.com/spf13/cobra"
)

// ---------------------------------------------------------------------------
// stub.AddCmdOptions – delegates to checkerHandler.AddCmdOptions and registers the common flags
//
// Note: addCmdOptionsCheckerImpl, validateErrorCheckerImpl, minimalCheckerImpl,
// Helper types like fullCheckerImpl and newTestManager are defined in checker_extra_test.go,
// Since they are in the same package, it can be used directly here.
// ---------------------------------------------------------------------------

// TestChecker_AddCmdOptions_AllComponents verifies: the underlying implementation's AddCmdOptions
// is called, and the common flags (run-after, check-interval) are registered to cobra.Command.
func TestChecker_AddCmdOptions_AllComponents(t *testing.T) {
	impl := &fullCheckerImpl{}
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("all-addopts-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["all-addopts-checker"].(*stub)
	cmd := &cobra.Command{Use: "test"}
	s.AddCmdOptions(cmd)

	// Verify the underlying AddCmdOptions is called.
	if !impl.addCalled {
		t.Error("fullCheckerImpl.AddCmdOptions was not called through stub")
	}

	// After normalization, flag names look like "<checkerName>.<CamelCase>".
	if cmd.Flags().Lookup("all-addopts-checker.RunAfter") == nil {
		t.Error("expected flag all-addopts-checker.RunAfter to be registered")
	}
	if cmd.Flags().Lookup("all-addopts-checker.CheckInterval") == nil {
		t.Error("expected flag all-addopts-checker.CheckInterval to be registered")
	}
}

// TestChecker_AddCmdOptions_NilComponents verifies: when the underlying implementation does not provide AddCmdOptions
// with minimalCheckerImpl, the call does not panic and the common flags are still registered.
func TestChecker_AddCmdOptions_NilComponents(t *testing.T) {
	impl := &minimalCheckerImpl{}
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("nil-addopts-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["nil-addopts-checker"].(*stub)
	cmd := &cobra.Command{Use: "test"}

	// Must not panic.
	s.AddCmdOptions(cmd)

	// The common flags must still be registered.
	if cmd.Flags().Lookup("nil-addopts-checker.RunAfter") == nil {
		t.Error("expected flag nil-addopts-checker.RunAfter to be registered")
	}
	if cmd.Flags().Lookup("nil-addopts-checker.CheckInterval") == nil {
		t.Error("expected flag nil-addopts-checker.CheckInterval to be registered")
	}
}

// TestChecker_AddCmdOptions_PartialComponents verifies: only the AddCmdOptions interface is implemented
// the stub delegates the call correctly.
func TestChecker_AddCmdOptions_PartialComponents(t *testing.T) {
	impl := &addCmdOptionsCheckerImpl{}
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("partial-addopts-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["partial-addopts-checker"].(*stub)
	cmd := &cobra.Command{Use: "test"}
	s.AddCmdOptions(cmd)

	if !impl.addCalled {
		t.Error("addCmdOptionsCheckerImpl.AddCmdOptions was not called")
	}
}

// TestChecker_AddCmdOptions_CmdRunAftersInitialized verifies: after calling AddCmdOptions
// The stub.cmdRunAfters field has been initialized (no longer nil).
func TestChecker_AddCmdOptions_CmdRunAftersInitialized(t *testing.T) {
	impl := &minimalCheckerImpl{}
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("runafters-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["runafters-checker"].(*stub)
	cmd := &cobra.Command{Use: "test"}
	s.AddCmdOptions(cmd)

	if s.cmdRunAfters == nil {
		t.Error("cmdRunAfters should be non-nil after AddCmdOptions()")
	}
}

// ---------------------------------------------------------------------------
// stub.ValidateCmdOptions – delegates to checkerHandler.ValidateCmdOptions
// ---------------------------------------------------------------------------

// TestChecker_ValidateCmdOptions_AllPass verifies: when the underlying implementation validates successfully
// stub.ValidateCmdOptions returns nil.
func TestChecker_ValidateCmdOptions_AllPass(t *testing.T) {
	impl := &fullCheckerImpl{} // ValidateCmdOptions returns nil
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("validate-pass-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["validate-pass-checker"].(*stub)

	if err := s.ValidateCmdOptions(); err != nil {
		t.Errorf("ValidateCmdOptions() = %v, want nil", err)
	}
}

// TestChecker_ValidateCmdOptions_IniterFails verifies: when the underlying implementation returns an error,
// stub.ValidateCmdOptions passes the error through.
func TestChecker_ValidateCmdOptions_IniterFails(t *testing.T) {
	impl := &validateErrorCheckerImpl{} // ValidateCmdOptions returns "validation failed"
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("validate-err-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["validate-err-checker"].(*stub)

	if err := s.ValidateCmdOptions(); err == nil {
		t.Error("ValidateCmdOptions() = nil, want error from validateErrorCheckerImpl")
	}
}

// validateNormalizerErrorImpl only implements ValidateCmdOptions, returning a specific error message,
// Used to simulate a validation failure of the "normalizer" component.
type validateNormalizerErrorImpl struct{}

func (v *validateNormalizerErrorImpl) ValidateCmdOptions() error {
	return errors.New("normalizer validation failed")
}

// TestChecker_ValidateCmdOptions_NormalizerFails verifies: another error-returning underlying
// The implementation is also correctly passed through.
func TestChecker_ValidateCmdOptions_NormalizerFails(t *testing.T) {
	impl := &validateNormalizerErrorImpl{}
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("validate-normalizer-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["validate-normalizer-checker"].(*stub)

	err := s.ValidateCmdOptions()
	if err == nil {
		t.Error("ValidateCmdOptions() = nil, want error from validateNormalizerErrorImpl")
	}
	const wantMsg = "normalizer validation failed"
	if err.Error() != wantMsg {
		t.Errorf("ValidateCmdOptions() error = %q, want %q", err.Error(), wantMsg)
	}
}

// TestChecker_ValidateCmdOptions_NilComponents verifies: when the underlying implementation does not provide
// ValidateCmdOptions with minimalCheckerImpl: the default implementation returns nil.
func TestChecker_ValidateCmdOptions_NilComponents(t *testing.T) {
	impl := &minimalCheckerImpl{} // no ValidateCmdOptions; uses the default no-op
	mgr := newTestManager()

	if err := NewChecker(impl, mgr, WithCheckerName("validate-nil-checker")); err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	s := mgr.stubs["validate-nil-checker"].(*stub)

	if err := s.ValidateCmdOptions(); err != nil {
		t.Errorf("ValidateCmdOptions() = %v, want nil for minimal impl", err)
	}
}
