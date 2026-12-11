// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Save and restore the global state to avoid affecting other tests
func saveLogGlobals(t *testing.T) {
	t.Helper()
	oldFile := _log_file
	oldOnce := logOnce
	oldLogger := _logger
	t.Cleanup(func() {
		if _log_file != nil && _log_file != oldFile {
			_log_file.Close()
		}
		_log_file = oldFile
		logOnce = oldOnce
		_logger = oldLogger
	})
}

func TestInitLogFile(t *testing.T) {
	t.Run("env-empty-noop", func(t *testing.T) {
		saveLogGlobals(t)
		_log_file = nil
		t.Setenv("DEBUG_LOG_FILE", "")
		if err := initLogFile(); err != nil {
			t.Fatalf("an empty env should return nil, got %v", err)
		}
		if _log_file != nil {
			t.Fatal("an empty env should not set _log_file")
		}
	})

	t.Run("success", func(t *testing.T) {
		saveLogGlobals(t)
		_log_file = nil
		f := filepath.Join(t.TempDir(), "sub", "debug.log")
		t.Setenv("DEBUG_LOG_FILE", f)
		if err := initLogFile(); err != nil {
			t.Fatalf("should succeed, got %v", err)
		}
		if _log_file == nil {
			t.Fatal("_log_file should be set")
		}
	})

	t.Run("mkdir-error", func(t *testing.T) {
		saveLogGlobals(t)
		_log_file = nil
		// /dev/null is a file; creating a directory under it must fail
		t.Setenv("DEBUG_LOG_FILE", "/dev/null/x/debug.log")
		if err := initLogFile(); err == nil {
			t.Fatal("mkdir failure must return an error")
		}
	})

	t.Run("open-error", func(t *testing.T) {
		saveLogGlobals(t)
		_log_file = nil
		// Points to an existing directory; OpenFile(O_WRONLY) must fail
		dir := t.TempDir()
		t.Setenv("DEBUG_LOG_FILE", dir)
		if err := initLogFile(); err == nil {
			t.Fatal("opening a directory should error")
		}
	})
}

func TestClose(t *testing.T) {
	t.Run("nil-noop", func(t *testing.T) {
		saveLogGlobals(t)
		_log_file = nil
		Close() // must not panic
	})
	t.Run("non-nil", func(t *testing.T) {
		saveLogGlobals(t)
		f, err := os.CreateTemp(t.TempDir(), "log")
		if err != nil {
			t.Fatal(err)
		}
		_log_file = f
		Close()
	})
}

func TestGetLogger_WithFile(t *testing.T) {
	saveLogGlobals(t)
	// Reset once so the GetLogger initialization logic reruns (covering the _log_file != nil branch)
	logOnce = sync.Once{}
	_log_file = nil
	f := filepath.Join(t.TempDir(), "d", "g.log")
	t.Setenv("DEBUG_LOG_FILE", f)
	t.Setenv("DEBUG_LOG_LEVEL", "4")
	lg := GetLogger()
	if lg == nil {
		t.Fatal("GetLogger returned nil")
	}
	if _log_file == nil {
		t.Fatal("_log_file should be set when DEBUG_LOG_FILE is present")
	}
}
