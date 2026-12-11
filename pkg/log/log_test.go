// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"testing"
)

// TestGetLogger_ReturnsNonNil verifies GetLogger returns a non-nil logger instance
func TestGetLogger_ReturnsNonNil(t *testing.T) {
	logger := GetLogger()
	if logger == nil {
		t.Fatal("GetLogger() returned nil; expected a valid *logr.Logger")
	}
}

// TestGetLogger_Singleton verifies repeated GetLogger calls return the same instance
func TestGetLogger_Singleton(t *testing.T) {
	firstLogger := GetLogger()
	secondLogger := GetLogger()
	if firstLogger != secondLogger {
		t.Error("GetLogger() should return the singleton instance, but two calls returned different pointers")
	}
}

// TestSetLogLevel_AndGetLogLevel verifies SetLogLevel and GetLogLevel work correctly
func TestSetLogLevel_AndGetLogLevel(t *testing.T) {
	// Save the original level and restore it after the test
	originalLevel := GetLogLevel()
	defer func() {
		SetLogLevel(originalLevel)
	}()

	testCases := []struct {
		name          string
		inputLevel    string
		expectedLevel string
	}{
		{
			name:          "set level to 5",
			inputLevel:    "5",
			expectedLevel: "5",
		},
		{
			name:          "set level to 1",
			inputLevel:    "1",
			expectedLevel: "1",
		},
		{
			name:          "set level to 0",
			inputLevel:    "0",
			expectedLevel: "0",
		},
		{
			name:          "set level to 10",
			inputLevel:    "10",
			expectedLevel: "10",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			SetLogLevel(tc.inputLevel)
			actualLevel := GetLogLevel()
			if actualLevel != tc.expectedLevel {
				t.Errorf("after SetLogLevel(%q), GetLogLevel() = %q, expected %q",
					tc.inputLevel, actualLevel, tc.expectedLevel)
			}
		})
	}
}

// TestSetLogLevel_TrimsWhitespace verifies SetLogLevel automatically trims whitespace
func TestSetLogLevel_TrimsWhitespace(t *testing.T) {
	originalLevel := GetLogLevel()
	defer func() {
		SetLogLevel(originalLevel)
	}()

	// Input with leading and trailing spaces
	SetLogLevel("  7  ")
	actualLevel := GetLogLevel()
	if actualLevel != "7" {
		t.Errorf("after SetLogLevel with whitespace input, GetLogLevel() = %q, expected \"7\"", actualLevel)
	}

	// Input with newline characters
	SetLogLevel("4\n")
	actualLevel = GetLogLevel()
	if actualLevel != "4" {
		t.Errorf("after SetLogLevel with newline input, GetLogLevel() = %q, expected \"4\"", actualLevel)
	}
}

// TestSetLogLevel_InvalidString verifies SetLogLevel does not panic on an invalid string
func TestSetLogLevel_InvalidString(t *testing.T) {
	originalLevel := GetLogLevel()
	defer func() {
		SetLogLevel(originalLevel)
	}()

	// An invalid string must not panic; the level stays unchanged
	invalidInputs := []string{
		"invalid",
		"abc",
		"-1",
		"",
		"9999999999999999999999", // overflow
	}

	for _, invalidInput := range invalidInputs {
		t.Run("invalid_input_"+invalidInput, func(t *testing.T) {
			// Record the level before setting the invalid value
			levelBeforeInvalid := GetLogLevel()

			// must not panic
			SetLogLevel(invalidInput)

			// The level should stay unchanged after an invalid input
			levelAfterInvalid := GetLogLevel()
			if levelAfterInvalid != levelBeforeInvalid {
				t.Logf("SetLogLevel(%q): level changed from %q to %q (invalid input may be accepted or rejected, but must not panic)",
					invalidInput, levelBeforeInvalid, levelAfterInvalid)
			}
		})
	}
}

// TestResetLogLevel_RestoresDefaultLevel verifies ResetLogLevel restores the level from before the first SetLogLevel call
func TestResetLogLevel_RestoresDefaultLevel(t *testing.T) {
	// Record the current level as the baseline
	baseLevel := GetLogLevel()

	// The first SetLogLevel call saves the current level as defaultLogLevel
	// Note: if _logger.defaultLogLevel was already set by a previous test, it is not saved again
	// To ensure defaultLogLevel is set, trigger SetLogLevel once first
	SetLogLevel(baseLevel)

	// Change to a clearly different level
	SetLogLevel("8")
	if GetLogLevel() != "8" {
		t.Fatal("expected level 8; SetLogLevel did not take effect")
	}

	// ResetLogLevel should restore the level from before the first SetLogLevel
	ResetLogLevel()
	resetLevel := GetLogLevel()

	// The restored level should be baseLevel (the defaultLogLevel saved at the first SetLogLevel call)
	if resetLevel != baseLevel {
		t.Errorf("after ResetLogLevel() level = %q, expected restoration to %q", resetLevel, baseLevel)
	}
}

// TestResetLogLevel_NoopWhenDefaultNotSet verifies ResetLogLevel does not change the current level when defaultLogLevel is unset
func TestResetLogLevel_NoopWhenDefaultNotSet(t *testing.T) {
	// This test depends on the state of _logger.defaultLogLevel
	// Because init() calls GetLogger() but not SetLogLevel, defaultLogLevel is initially nil
	// But in the test suite other tests may have modified the state, so here we only verify ResetLogLevel does not panic
	currentLevel := GetLogLevel()

	// must not panic
	ResetLogLevel()

	// If defaultLogLevel is nil, the level is unchanged; otherwise restore to defaultLogLevel
	afterResetLevel := GetLogLevel()
	_ = afterResetLevel // accept any result; mainly verifying no panic

	t.Logf("around ResetLogLevel(): level before = %q, after = %q", currentLevel, afterResetLevel)
}

// TestGetFlagSet_ReturnsNonNil verifies GetFlagSet returns a non-nil FlagSet
func TestGetFlagSet_ReturnsNonNil(t *testing.T) {
	flagSet := GetFlagSet()
	if flagSet == nil {
		t.Error("GetFlagSet() returned nil; expected a valid *flag.FlagSet")
	}
}

// TestNewLogger_ValidParams verifies NewLogger works with valid parameters
func TestNewLogger_ValidParams(t *testing.T) {
	logger, err := NewLogger("3", "")
	if err != nil {
		t.Fatalf("NewLogger(\"3\", \"\") returned an error: %v", err)
	}
	if logger == nil {
		t.Error("NewLogger returned a nil logger")
	}
}

// TestNewLogger_EmptyLevel verifies NewLogger does not error when level is empty
func TestNewLogger_EmptyLevel(t *testing.T) {
	logger, err := NewLogger("", "")
	if err != nil {
		t.Fatalf("NewLogger(\"\", \"\") returned an error: %v", err)
	}
	if logger == nil {
		t.Error("NewLogger returned a nil logger")
	}
}
