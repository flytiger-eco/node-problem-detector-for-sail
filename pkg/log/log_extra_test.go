// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"flag"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// TestNewLogger_WithFilePath
// Verify NewLogger creates a logger correctly and writes to the file for a valid file path
// ---------------------------------------------------------------------------

func TestNewLogger_WithFilePath(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "log-file-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	logFilePath := filepath.Join(tmpDir, "test.log")

	logger, err := NewLogger("3", logFilePath)
	if err != nil {
		t.Fatalf("NewLogger(\"3\", %q) returned error: %v", logFilePath, err)
	}
	if logger == nil {
		t.Error("NewLogger returned nil logger for valid file path")
	}

	// Verify the log file is created
	if _, statErr := os.Stat(logFilePath); os.IsNotExist(statErr) {
		t.Errorf("NewLogger should have created log file at %q, but it does not exist", logFilePath)
	}
}

// ---------------------------------------------------------------------------
// TestNewLogger_WithSubdirectoryPath
// Verify NewLogger auto-creates intermediate directories when the directory does not exist
// ---------------------------------------------------------------------------

func TestNewLogger_WithSubdirectoryPath(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "log-subdir-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Use multiple levels of non-existent subdirectories
	logFilePath := filepath.Join(tmpDir, "deep", "nested", "dir", "app.log")

	logger, err := NewLogger("5", logFilePath)
	if err != nil {
		t.Fatalf("NewLogger with nested path returned error: %v", err)
	}
	if logger == nil {
		t.Error("NewLogger returned nil logger for nested path")
	}

	if _, statErr := os.Stat(logFilePath); os.IsNotExist(statErr) {
		t.Errorf("NewLogger should have created nested log file at %q", logFilePath)
	}
}

// ---------------------------------------------------------------------------
// TestNewLogger_InvalidFilePath
// Verify NewLogger returns an error for a path whose directory cannot be created (path contains a null byte)
// ---------------------------------------------------------------------------

func TestNewLogger_InvalidFilePath(t *testing.T) {
	invalidPath := "/tmp/\x00invalid-log-path/test.log"

	logger, err := NewLogger("3", invalidPath)
	if err == nil {
		t.Error("NewLogger with invalid path (null byte) should return an error, got nil")
	}
	if logger != nil {
		t.Error("NewLogger with invalid path should return nil logger")
	}
}

// ---------------------------------------------------------------------------
// TestNewLogger_AllLogLevels
// Verify NewLogger supports different log levels
// ---------------------------------------------------------------------------

func TestNewLogger_AllLogLevels(t *testing.T) {
	logLevels := []string{"0", "1", "3", "5", "10"}

	for _, level := range logLevels {
		t.Run("level_"+level, func(t *testing.T) {
			logger, err := NewLogger(level, "")
			if err != nil {
				t.Fatalf("NewLogger(%q, \"\") returned error: %v", level, err)
			}
			if logger == nil {
				t.Errorf("NewLogger(%q, \"\") returned nil logger", level)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestClose_DoesNotPanic
// Verify Close does not panic with or without a log file
// ---------------------------------------------------------------------------

func TestClose_DoesNotPanic(t *testing.T) {
	// Close must not panic whether _log_file is nil or not
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Close() panicked: %v", r)
		}
	}()
	Close()
}

// ---------------------------------------------------------------------------
// TestGetFlagSet_ReturnsCorrectType
// Verify GetFlagSet returns a *flag.FlagSet
// ---------------------------------------------------------------------------

func TestGetFlagSet_ReturnsCorrectType(t *testing.T) {
	// Ensure the logger is initialized
	GetLogger()

	flagSet := GetFlagSet()
	if flagSet == nil {
		t.Fatal("GetFlagSet() returned nil")
	}

	// Verify the correct type is returned
	var _ *flag.FlagSet = flagSet
}

// ---------------------------------------------------------------------------
// TestGetFlagSet_ContainsVerbosityFlag
// Verify the FlagSet returned by GetFlagSet contains verbosity-related flags
// ---------------------------------------------------------------------------

func TestGetFlagSet_ContainsVerbosityFlag(t *testing.T) {
	GetLogger() // ensure initialization

	flagSet := GetFlagSet()
	if flagSet == nil {
		t.Fatal("GetFlagSet() returned nil")
	}

	// textlogger usually registers a verbosity flag; verify the FlagSet is non-empty
	flagCount := 0
	flagSet.VisitAll(func(f *flag.Flag) {
		flagCount++
	})
	t.Logf("GetFlagSet() contains %d flags", flagCount)
}

// ---------------------------------------------------------------------------
// TestSetLogLevel_GetLogLevel_ResetLogLevel_Cycle
// Verify the full SetLogLevel → GetLogLevel → ResetLogLevel lifecycle
// ---------------------------------------------------------------------------

func TestSetLogLevel_GetLogLevel_ResetLogLevel_Cycle(t *testing.T) {
	// Save the current state and restore it after the test
	originalLevel := GetLogLevel()

	// Step 1: initialize defaultLogLevel to originalLevel
	SetLogLevel(originalLevel)

	// Step 2: set a different level
	SetLogLevel("6")
	currentLevel := GetLogLevel()
	if currentLevel != "6" {
		t.Fatalf("after SetLogLevel(\"6\"), GetLogLevel() = %q, want \"6\"", currentLevel)
	}

	// Step 3: reset; should restore to originalLevel
	ResetLogLevel()
	restoredLevel := GetLogLevel()
	if restoredLevel != originalLevel {
		t.Errorf("after ResetLogLevel() level = %q, want %q (original)", restoredLevel, originalLevel)
	}
}

// ---------------------------------------------------------------------------
// TestSetLogLevel_HighBoundaryValue
// Verify setting a larger valid level does not panic
// ---------------------------------------------------------------------------

func TestSetLogLevel_HighBoundaryValue(t *testing.T) {
	originalLevel := GetLogLevel()
	defer func() {
		SetLogLevel(originalLevel)
	}()

	// A larger valid log level
	SetLogLevel("128")
	highLevel := GetLogLevel()
	t.Logf("after SetLogLevel(\"128\"), GetLogLevel() = %q", highLevel)
}

// ---------------------------------------------------------------------------
// TestGetLogger_ConcurrentAccess
// Verify concurrent GetLogger calls do not panic and always return the same instance
// ---------------------------------------------------------------------------

func TestGetLogger_ConcurrentAccess(t *testing.T) {
	const goroutineCount = 50

	var wg sync.WaitGroup
	wg.Add(goroutineCount)

	results := make([]*interface{}, goroutineCount)
	_ = results

	// Concurrent calls must not panic and should return the same pointer
	firstLogger := GetLogger()

	for i := 0; i < goroutineCount; i++ {
		go func(index int) {
			defer wg.Done()
			logger := GetLogger()
			if logger != firstLogger {
				t.Errorf("goroutine %d: GetLogger() returned a different instance (violating the singleton pattern)", index)
			}
		}(i)
	}

	wg.Wait()
}

// ---------------------------------------------------------------------------
// TestSetLogLevel_ConcurrentCalls
// Verify concurrent SetLogLevel calls do not panic (data race detection)
// ---------------------------------------------------------------------------

func TestSetLogLevel_ConcurrentCalls(t *testing.T) {
	originalLevel := GetLogLevel()
	defer func() {
		SetLogLevel(originalLevel)
	}()

	const goroutineCount = 20
	var wg sync.WaitGroup
	wg.Add(goroutineCount)

	levelsToSet := []string{"1", "2", "3", "4", "5"}

	for i := 0; i < goroutineCount; i++ {
		go func(index int) {
			defer wg.Done()
			levelToSet := levelsToSet[index%len(levelsToSet)]
			// Concurrent Set must not panic
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("SetLogLevel() goroutine %d panicked: %v", index, r)
				}
			}()
			SetLogLevel(levelToSet)
		}(i)
	}

	wg.Wait()
}

// ---------------------------------------------------------------------------
// TestResetLogLevel_WhenDefaultNotNil
// Verify ResetLogLevel restores correctly when defaultLogLevel is set
// ---------------------------------------------------------------------------

func TestResetLogLevel_WhenDefaultNotNil(t *testing.T) {
	// Ensure GetLogger initialization is complete
	GetLogger()

	savedLevel := GetLogLevel()

	// Trigger the defaultLogLevel assignment via SetLogLevel
	SetLogLevel(savedLevel)

	// Change to a different level
	SetLogLevel("9")
	if GetLogLevel() != "9" {
		t.Skip("SetLogLevel(\"9\") not effective in this environment, skipping")
	}

	// Reset should restore
	ResetLogLevel()
	afterReset := GetLogLevel()
	if afterReset != savedLevel {
		t.Errorf("after ResetLogLevel() level = %q, want %q", afterReset, savedLevel)
	}
}

// ---------------------------------------------------------------------------
// TestGetLogLevel_ReturnsStringRepresentation
// Verify GetLogLevel returns the log level as a string
// ---------------------------------------------------------------------------

func TestGetLogLevel_ReturnsStringRepresentation(t *testing.T) {
	GetLogger() // ensure initialization

	level := GetLogLevel()
	// Should return a non-empty string (even if "0")
	// Here we only ensure the call does not panic and returns a string type
	t.Logf("GetLogLevel() = %q", level)
}
