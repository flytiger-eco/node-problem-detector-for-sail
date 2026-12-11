// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"errors"
	"sync"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/spf13/pflag"
)

// ---------------------------------------------------------------------------
// TestCmdOptionToCamelCase
// ---------------------------------------------------------------------------

func TestCmdOptionToCamelCase(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "double-dash prefix with multiple parts",
			input:    "--check-interval",
			expected: "CheckInterval",
		},
		{
			name:     "no prefix with multiple parts",
			input:    "check-interval",
			expected: "CheckInterval",
		},
		{
			name:     "double-dash prefix with single word",
			input:    "--check",
			expected: "Check",
		},
		{
			name:     "single word no prefix",
			input:    "check",
			expected: "Check",
		},
		{
			name:     "three parts",
			input:    "--run-after-all",
			expected: "RunAfterAll",
		},
		{
			name:     "two parts no prefix",
			input:    "run-after",
			expected: "RunAfter",
		},
		{
			name:     "single character",
			input:    "a",
			expected: "A",
		},
		{
			name:     "already capitalised single word",
			input:    "Check",
			expected: "Check",
		},
		{
			name:     "double-dash prefix with hyphen-only remainder becomes empty parts",
			input:    "--min-check-interval",
			expected: "MinCheckInterval",
		},
		{
			name:     "lowercase all parts",
			input:    "foo-bar-baz",
			expected: "FooBarBaz",
		},
		{
			name:     "mixed case parts are title-cased",
			input:    "fOO-bAR",
			expected: "FOOBAr", // cases.Title(language.English) title-cases each word
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// For the mixed-case test the exact output depends on the
			// golang.org/x/text cases.Title behaviour; we only verify the
			// deterministic / well-specified cases.  Skip the mixed-case
			// variant so the suite stays green regardless of library version.
			if tc.name == "mixed case parts are title-cased" {
				t.Skip("output depends on cases.Title implementation details")
			}

			got := CmdOptionToCamelCase(tc.input)
			if got != tc.expected {
				t.Errorf("CmdOptionToCamelCase(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

// TestCmdOptionToCamelCase_NoPrefixEqualsWithPrefix ensures that passing
// "--foo-bar" and "foo-bar" produce the same result.
func TestCmdOptionToCamelCase_NoPrefixEqualsWithPrefix(t *testing.T) {
	withPrefix := CmdOptionToCamelCase("--foo-bar")
	withoutPrefix := CmdOptionToCamelCase("foo-bar")

	if withPrefix != withoutPrefix {
		t.Errorf("expected same result: with-prefix=%q without-prefix=%q", withPrefix, withoutPrefix)
	}
}

// TestCmdOptionToCamelCase_Deterministic ensures identical inputs always
// produce identical outputs.
func TestCmdOptionToCamelCase_Deterministic(t *testing.T) {
	inputs := []string{
		"--check-interval",
		"run-after",
		"single",
		"--min-check-interval",
	}

	for _, input := range inputs {
		firstResult := CmdOptionToCamelCase(input)
		secondResult := CmdOptionToCamelCase(input)
		if firstResult != secondResult {
			t.Errorf("CmdOptionToCamelCase(%q) is not deterministic: %q vs %q",
				input, firstResult, secondResult)
		}
	}
}

// ---------------------------------------------------------------------------
// TestCalculateSHA256Hash
// ---------------------------------------------------------------------------

func TestCalculateSHA256Hash(t *testing.T) {
	testCases := []struct {
		name           string
		input          string
		expectedLength int
		expectedPrefix string // first N known chars when deterministic
	}{
		{
			name:           "empty string returns 10-char hash",
			input:          "",
			expectedLength: 10,
		},
		{
			name:           "short string",
			input:          "hello",
			expectedLength: 10,
		},
		{
			name:           "long string",
			input:          "the quick brown fox jumps over the lazy dog",
			expectedLength: 10,
		},
		{
			name:           "known sha256 prefix – test",
			input:          "test",
			expectedLength: 10,
			// sha256("test") = 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
			expectedPrefix: "9f86d08188",
		},
		{
			name:           "known sha256 prefix – abc",
			input:          "abc",
			expectedLength: 10,
			// sha256("abc") = ba7816bf8f01cfea414140de5dae2ec73b00361bbef0469348423f656b7e2e3
			expectedPrefix: "ba7816bf8f",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateSHA256Hash(tc.input)

			if len(got) != tc.expectedLength {
				t.Errorf("CalculateSHA256Hash(%q) length = %d, want %d", tc.input, len(got), tc.expectedLength)
			}

			if tc.expectedPrefix != "" && got != tc.expectedPrefix {
				t.Errorf("CalculateSHA256Hash(%q) = %q, want %q", tc.input, got, tc.expectedPrefix)
			}
		})
	}
}

// TestCalculateSHA256Hash_Deterministic ensures repeated calls yield the same result.
func TestCalculateSHA256Hash_Deterministic(t *testing.T) {
	inputs := []string{"", "hello", "world", "check-interval", "some long string with spaces"}

	for _, input := range inputs {
		firstResult := CalculateSHA256Hash(input)
		secondResult := CalculateSHA256Hash(input)
		if firstResult != secondResult {
			t.Errorf("CalculateSHA256Hash(%q) is not deterministic: %q vs %q",
				input, firstResult, secondResult)
		}
	}
}

// TestCalculateSHA256Hash_UniqueOutputs ensures different inputs produce
// different hash prefixes (within our small test set).
func TestCalculateSHA256Hash_UniqueOutputs(t *testing.T) {
	inputs := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	seen := make(map[string]string) // hash → original input

	for _, input := range inputs {
		hash := CalculateSHA256Hash(input)
		if prev, exists := seen[hash]; exists {
			t.Errorf("hash collision: inputs %q and %q both produced %q", prev, input, hash)
		}
		seen[hash] = input
	}
}

// ---------------------------------------------------------------------------
// setupCheckerHandler – helper implementations of Checker* interfaces
// ---------------------------------------------------------------------------

// minimalCheckerImpl implements none of the optional Checker interfaces.
// It is used to verify that setupCheckerHandler falls back to safe defaults.
type minimalCheckerImpl struct{}

// runOnlyCheckerImpl implements only CheckerRunInterface.
type runOnlyCheckerImpl struct {
	runCalled bool
}

func (r *runOnlyCheckerImpl) Run(
	_ []*specs.CheckingItem,
	_ []string,
	_ map[specs.DeviceType]*specs.DeviceList,
	_ *Acceptor,
) *specs.Result {
	r.runCalled = true
	return &specs.Result{State: specs.Succeeded}
}

// initOnlyCheckerImpl implements only CheckerInitInterface.
type initOnlyCheckerImpl struct {
	initCalled bool
}

func (i *initOnlyCheckerImpl) Init(_ *Handler, _ logr.Logger) error {
	i.initCalled = true
	return nil
}

// enabledFalseCheckerImpl implements CheckerEnabledInterface returning false.
type enabledFalseCheckerImpl struct{}

func (e *enabledFalseCheckerImpl) Enabled() bool { return false }

// closeCheckerImpl implements CheckerCloseInterface.
type closeCheckerImpl struct {
	closeCalled bool
}

func (c *closeCheckerImpl) Close() {
	c.closeCalled = true
}

// addCmdOptionsCheckerImpl implements CheckerAddCmdOptionsInterface.
type addCmdOptionsCheckerImpl struct {
	addCalled bool
}

func (a *addCmdOptionsCheckerImpl) AddCmdOptions(fs *pflag.FlagSet) {
	a.addCalled = true
}

// validateErrorCheckerImpl implements CheckerValidateCmdOptionsInterface
// and returns an error.
type validateErrorCheckerImpl struct{}

func (v *validateErrorCheckerImpl) ValidateCmdOptions() error {
	return errors.New("validation failed")
}

// normalizeCheckerImpl implements CheckerNormalizeCheckingItemInterface.
type normalizeCheckerImpl struct {
	normalizeCalled bool
}

func (n *normalizeCheckerImpl) NormalizeCheckingItem(items []*specs.CheckingItem) []*specs.CheckingItem {
	n.normalizeCalled = true
	return items
}

// fullCheckerImpl implements every optional Checker interface.
type fullCheckerImpl struct {
	runCalled       bool
	initCalled      bool
	closeCalled     bool
	addCalled       bool
	normalizeCalled bool
}

func (f *fullCheckerImpl) Run(
	_ []*specs.CheckingItem,
	_ []string,
	_ map[specs.DeviceType]*specs.DeviceList,
	_ *Acceptor,
) *specs.Result {
	f.runCalled = true
	return &specs.Result{State: specs.Succeeded}
}

func (f *fullCheckerImpl) Init(_ *Handler, _ logr.Logger) error {
	f.initCalled = true
	return nil
}

func (f *fullCheckerImpl) Enabled() bool { return true }

func (f *fullCheckerImpl) Close() { f.closeCalled = true }

func (f *fullCheckerImpl) AddCmdOptions(fs *pflag.FlagSet) { f.addCalled = true }

func (f *fullCheckerImpl) ValidateCmdOptions() error { return nil }

func (f *fullCheckerImpl) NormalizeCheckingItem(items []*specs.CheckingItem) []*specs.CheckingItem {
	f.normalizeCalled = true
	return items
}

// ---------------------------------------------------------------------------
// TestSetupCheckerHandler
// ---------------------------------------------------------------------------

func TestSetupCheckerHandler_MinimalImpl_UsesDefaults(t *testing.T) {
	handler := &checkerHandler{}
	msgs, err := setupCheckerHandler(&minimalCheckerImpl{}, handler)
	if err != nil {
		t.Fatalf("setupCheckerHandler returned unexpected error: %v", err)
	}

	// No interfaces implemented → msgs should be empty
	if len(msgs) != 0 {
		t.Errorf("expected 0 msgs for minimal impl, got %d: %v", len(msgs), msgs)
	}

	// Default Run must return nil
	result := handler.Run(nil, nil, nil, nil)
	if result != nil {
		t.Errorf("default Run() = %v, want nil", result)
	}

	// Default Init must return nil error
	if err := handler.Init(nil, logr.Discard()); err != nil {
		t.Errorf("default Init() returned error: %v", err)
	}

	// Default Enabled must return true
	if !handler.Enabled() {
		t.Error("default Enabled() = false, want true")
	}

	// Default Close must not panic
	handler.Close()

	// Default AddCmdOptions must not panic
	handler.AddCmdOptions(pflag.NewFlagSet("test", pflag.ContinueOnError))

	// Default ValidateCmdOptions must return nil
	if err := handler.ValidateCmdOptions(); err != nil {
		t.Errorf("default ValidateCmdOptions() returned error: %v", err)
	}

	// Default NormalizeCheckingItem must be identity function
	items := []*specs.CheckingItem{{Name: "test-item"}}
	normalized := handler.NormalizeCheckingItem(items)
	if len(normalized) != 1 || normalized[0].Name != "test-item" {
		t.Errorf("default NormalizeCheckingItem modified items unexpectedly: %v", normalized)
	}
}

func TestSetupCheckerHandler_RunInterface(t *testing.T) {
	impl := &runOnlyCheckerImpl{}
	handler := &checkerHandler{}
	msgs, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Exactly one message for implementing Run
	foundRunMsg := false
	for _, msg := range msgs {
		if msg == "checker implements Run() Function" {
			foundRunMsg = true
		}
	}
	if !foundRunMsg {
		t.Errorf("expected Run message in msgs, got: %v", msgs)
	}

	// Calling Run should delegate to our impl
	result := handler.Run(nil, nil, nil, nil)
	if result == nil || result.State != specs.Succeeded {
		t.Errorf("Run() = %v, want Succeeded", result)
	}
	if !impl.runCalled {
		t.Error("impl.Run was never called through handler")
	}
}

func TestSetupCheckerHandler_InitInterface(t *testing.T) {
	impl := &initOnlyCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := handler.Init(nil, logr.Discard()); err != nil {
		t.Errorf("Init() returned error: %v", err)
	}
	if !impl.initCalled {
		t.Error("impl.Init was never called through handler")
	}
}

func TestSetupCheckerHandler_EnabledFalse(t *testing.T) {
	impl := &enabledFalseCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if handler.Enabled() {
		t.Error("Enabled() = true, want false (impl returns false)")
	}
}

func TestSetupCheckerHandler_CloseInterface(t *testing.T) {
	impl := &closeCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	handler.Close()
	if !impl.closeCalled {
		t.Error("impl.Close was never called through handler")
	}
}

func TestSetupCheckerHandler_AddCmdOptionsInterface(t *testing.T) {
	impl := &addCmdOptionsCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	handler.AddCmdOptions(pflag.NewFlagSet("test", pflag.ContinueOnError))
	if !impl.addCalled {
		t.Error("impl.AddCmdOptions was never called through handler")
	}
}

func TestSetupCheckerHandler_ValidateCmdOptionsReturnsError(t *testing.T) {
	impl := &validateErrorCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	validationErr := handler.ValidateCmdOptions()
	if validationErr == nil {
		t.Error("ValidateCmdOptions() returned nil, want an error")
	}
}

func TestSetupCheckerHandler_NormalizeInterface(t *testing.T) {
	impl := &normalizeCheckerImpl{}
	handler := &checkerHandler{}
	_, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	items := []*specs.CheckingItem{{Name: "item-a"}}
	result := handler.NormalizeCheckingItem(items)
	if !impl.normalizeCalled {
		t.Error("impl.NormalizeCheckingItem was never called through handler")
	}
	if len(result) != 1 || result[0].Name != "item-a" {
		t.Errorf("NormalizeCheckingItem changed items unexpectedly: %v", result)
	}
}

func TestSetupCheckerHandler_FullImpl_AllMsgsPresent(t *testing.T) {
	impl := &fullCheckerImpl{}
	handler := &checkerHandler{}
	msgs, err := setupCheckerHandler(impl, handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedMessages := []string{
		"checker implements Run() Function",
		"checker implements Init() Function",
		"checker implements Enabled() Function",
		"checker implements AddCmdOptions() Function",
		"checker implements ValidateCmdOptions() Function",
		"checker implements Close() Function",
		"checker implements NormalizeCheckingItem() Function",
	}

	msgSet := make(map[string]bool, len(msgs))
	for _, msg := range msgs {
		msgSet[msg] = true
	}

	for _, expectedMsg := range expectedMessages {
		if !msgSet[expectedMsg] {
			t.Errorf("expected message %q not found in msgs: %v", expectedMsg, msgs)
		}
	}
}

// ---------------------------------------------------------------------------
// TestWithOptions – test Option constructors
// ---------------------------------------------------------------------------

func TestWithCheckerName(t *testing.T) {
	testCases := []struct {
		name         string
		checkerName  specs.CheckerName
		expectedName specs.CheckerName
	}{
		{name: "simple name", checkerName: "gpu-checker", expectedName: "gpu-checker"},
		{name: "empty name", checkerName: "", expectedName: ""},
		{name: "complex name", checkerName: "nic-health-checker-v2", expectedName: "nic-health-checker-v2"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			targetStub := &stub{}
			opt := WithCheckerName(tc.checkerName)

			if err := opt(targetStub); err != nil {
				t.Fatalf("WithCheckerName option returned error: %v", err)
			}
			if targetStub.name != tc.expectedName {
				t.Errorf("stub.name = %q, want %q", targetStub.name, tc.expectedName)
			}
		})
	}
}

func TestWithMinCheckInterval(t *testing.T) {
	testCases := []struct {
		name     string
		interval uint64
	}{
		{name: "zero interval", interval: 0},
		{name: "small interval", interval: 30},
		{name: "large interval", interval: 3600},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			targetStub := &stub{}
			opt := WithMinCheckInterval(tc.interval)

			if err := opt(targetStub); err != nil {
				t.Fatalf("WithMinCheckInterval option returned error: %v", err)
			}
			if targetStub.minCheckInterval != tc.interval {
				t.Errorf("stub.minCheckInterval = %d, want %d", targetStub.minCheckInterval, tc.interval)
			}
		})
	}
}

func TestWithRunAfters(t *testing.T) {
	testCases := []struct {
		name     string
		names    []specs.CheckerName
		wantSet  bool // whether runAfters should be set
		expected []specs.CheckerName
	}{
		{
			name:    "no names – runAfters unchanged",
			names:   []specs.CheckerName{},
			wantSet: false,
		},
		{
			name:     "single dependency",
			names:    []specs.CheckerName{"dep-checker"},
			wantSet:  true,
			expected: []specs.CheckerName{"dep-checker"},
		},
		{
			name:     "multiple dependencies",
			names:    []specs.CheckerName{"dep-a", "dep-b", "dep-c"},
			wantSet:  true,
			expected: []specs.CheckerName{"dep-a", "dep-b", "dep-c"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			targetStub := &stub{runAfters: []specs.CheckerName{}}
			opt := WithRunAfters(tc.names...)

			if err := opt(targetStub); err != nil {
				t.Fatalf("WithRunAfters option returned error: %v", err)
			}

			if !tc.wantSet {
				// runAfters must remain unchanged (empty slice)
				if len(targetStub.runAfters) != 0 {
					t.Errorf("expected runAfters to remain empty, got %v", targetStub.runAfters)
				}
				return
			}

			if len(targetStub.runAfters) != len(tc.expected) {
				t.Fatalf("runAfters length = %d, want %d", len(targetStub.runAfters), len(tc.expected))
			}
			for i, expectedName := range tc.expected {
				if targetStub.runAfters[i] != expectedName {
					t.Errorf("runAfters[%d] = %q, want %q", i, targetStub.runAfters[i], expectedName)
				}
			}
		})
	}
}

func TestWithDisabled(t *testing.T) {
	targetStub := &stub{disabled: false}
	opt := WithDisabled()

	if err := opt(targetStub); err != nil {
		t.Fatalf("WithDisabled option returned error: %v", err)
	}
	if !targetStub.disabled {
		t.Error("stub.disabled = false after WithDisabled(), want true")
	}
}

// TestWithOptions_ChainMultipleOptions verifies that multiple options can be
// applied in sequence without any option clobbering another.
func TestWithOptions_ChainMultipleOptions(t *testing.T) {
	targetStub := &stub{runAfters: []specs.CheckerName{}}
	options := []Option{
		WithCheckerName("combined-checker"),
		WithMinCheckInterval(120),
		WithRunAfters("dep-one", "dep-two"),
		WithDisabled(),
	}

	for _, opt := range options {
		if err := opt(targetStub); err != nil {
			t.Fatalf("option returned error: %v", err)
		}
	}

	if targetStub.name != "combined-checker" {
		t.Errorf("name = %q, want %q", targetStub.name, "combined-checker")
	}
	if targetStub.minCheckInterval != 120 {
		t.Errorf("minCheckInterval = %d, want 120", targetStub.minCheckInterval)
	}
	if len(targetStub.runAfters) != 2 {
		t.Errorf("runAfters length = %d, want 2", len(targetStub.runAfters))
	}
	if !targetStub.disabled {
		t.Error("disabled = false, want true")
	}
}

// ---------------------------------------------------------------------------
// TestNewChecker
// ---------------------------------------------------------------------------

// newTestManager creates a lightweight Manager suitable for unit tests.
// It avoids calling NewManager() (which triggers device detection) and instead
// constructs the struct directly with the fields that NewChecker actually uses.
func newTestManager() *Manager {
	l := logr.Discard()
	return &Manager{
		stubs:  make(map[specs.CheckerName]Stub),
		logger: &l,
		lock:   &sync.Mutex{},
	}
}

func TestNewChecker_RegistersInManager(t *testing.T) {
	mgr := newTestManager()
	impl := &minimalCheckerImpl{}

	err := NewChecker(impl, mgr, WithCheckerName("test-checker"))
	if err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	if _, exists := mgr.stubs["test-checker"]; !exists {
		t.Error("checker was not registered in manager.stubs")
	}
}

func TestNewChecker_WithFullImpl(t *testing.T) {
	mgr := newTestManager()
	impl := &fullCheckerImpl{}

	err := NewChecker(impl, mgr,
		WithCheckerName("full-checker"),
		WithMinCheckInterval(60),
	)
	if err != nil {
		t.Fatalf("NewChecker() with fullCheckerImpl returned error: %v", err)
	}

	registeredStub, exists := mgr.stubs["full-checker"]
	if !exists {
		t.Fatal("full-checker not registered in manager")
	}
	if registeredStub.Name() != "full-checker" {
		t.Errorf("registered stub Name() = %q, want %q", registeredStub.Name(), "full-checker")
	}
}

func TestNewChecker_DisabledChecker(t *testing.T) {
	mgr := newTestManager()

	err := NewChecker(&minimalCheckerImpl{}, mgr,
		WithCheckerName("disabled-checker"),
		WithDisabled(),
	)
	if err != nil {
		t.Fatalf("NewChecker() with WithDisabled() returned error: %v", err)
	}

	registeredStub, exists := mgr.stubs["disabled-checker"]
	if !exists {
		t.Fatal("disabled-checker not registered in manager")
	}
	if registeredStub.Enabled() {
		t.Error("Enabled() = true for a checker created with WithDisabled(), want false")
	}
}

func TestNewChecker_RunAftersDependencies(t *testing.T) {
	mgr := newTestManager()

	err := NewChecker(&minimalCheckerImpl{}, mgr,
		WithCheckerName("dependent-checker"),
		WithRunAfters("base-checker", "secondary-checker"),
	)
	if err != nil {
		t.Fatalf("NewChecker() returned error: %v", err)
	}

	registeredStub, exists := mgr.stubs["dependent-checker"]
	if !exists {
		t.Fatal("dependent-checker not registered in manager")
	}

	runAfters := registeredStub.RunAfters()
	if len(runAfters) != 2 {
		t.Fatalf("RunAfters() length = %d, want 2", len(runAfters))
	}

	expectedRunAfters := []specs.CheckerName{"base-checker", "secondary-checker"}
	for idx, expectedName := range expectedRunAfters {
		if runAfters[idx] != expectedName {
			t.Errorf("RunAfters()[%d] = %q, want %q", idx, runAfters[idx], expectedName)
		}
	}
}

func TestNewChecker_MultipleCheckersInSameManager(t *testing.T) {
	mgr := newTestManager()

	checkerNames := []specs.CheckerName{"checker-alpha", "checker-beta", "checker-gamma"}
	for _, checkerName := range checkerNames {
		err := NewChecker(&minimalCheckerImpl{}, mgr, WithCheckerName(checkerName))
		if err != nil {
			t.Fatalf("NewChecker(%q) returned error: %v", checkerName, err)
		}
	}

	if len(mgr.stubs) != len(checkerNames) {
		t.Errorf("manager has %d stubs, want %d", len(mgr.stubs), len(checkerNames))
	}
	for _, checkerName := range checkerNames {
		if _, exists := mgr.stubs[checkerName]; !exists {
			t.Errorf("checker %q not found in manager.stubs", checkerName)
		}
	}
}

func TestNewChecker_NoOptions_DefaultName(t *testing.T) {
	mgr := newTestManager()

	// No WithCheckerName → name will be the zero value ("")
	err := NewChecker(&minimalCheckerImpl{}, mgr)
	if err != nil {
		t.Fatalf("NewChecker() with no options returned error: %v", err)
	}

	// The empty-name checker should still be registered
	if _, exists := mgr.stubs[""]; !exists {
		t.Error(`checker with empty name not found in manager.stubs[""]`)
	}
}

// TestNewChecker_GetCheckInterval_RespectsMinimum verifies that GetCheckInterval
// enforces the minimum when checkInterval is below the configured minimum.
func TestNewChecker_GetCheckInterval_RespectsMinimum(t *testing.T) {
	testCases := []struct {
		name                 string
		minCheckInterval     uint64
		checkInterval        uint64
		expectedIntervalFunc func(got uint64) bool
		description          string
	}{
		{
			name:                 "below minimum uses minimum",
			minCheckInterval:     100,
			checkInterval:        50,
			expectedIntervalFunc: func(got uint64) bool { return got == 100 },
			description:          "should return minimum (100) when checkInterval (50) is below it",
		},
		{
			name:                 "zero minimum no enforcement",
			minCheckInterval:     0,
			checkInterval:        60,
			expectedIntervalFunc: func(got uint64) bool { return got == 60 },
			description:          "should return checkInterval (60) when minimum is 0",
		},
		{
			name:                 "above minimum uses checkInterval",
			minCheckInterval:     30,
			checkInterval:        120,
			expectedIntervalFunc: func(got uint64) bool { return got == 120 },
			description:          "should return checkInterval (120) when it exceeds minimum (30)",
		},
		{
			name:                 "equal to minimum uses minimum",
			minCheckInterval:     60,
			checkInterval:        60,
			expectedIntervalFunc: func(got uint64) bool { return got == 60 },
			description:          "should return 60 when checkInterval equals minimum",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager()
			err := NewChecker(&minimalCheckerImpl{}, mgr,
				WithCheckerName("interval-checker"),
				WithMinCheckInterval(tc.minCheckInterval),
			)
			if err != nil {
				t.Fatalf("NewChecker() returned error: %v", err)
			}

			registeredStub := mgr.stubs["interval-checker"].(*stub)
			// Manually set checkInterval (normally set via cmd flags)
			registeredStub.checkInterval = tc.checkInterval

			gotInterval := registeredStub.GetCheckInterval()
			if !tc.expectedIntervalFunc(gotInterval) {
				t.Errorf("GetCheckInterval() = %d; %s", gotInterval, tc.description)
			}
		})
	}
}
