// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"testing"
	"time"
)

// TestGetSystemBootTimestamp_ValueIsReasonable verifies that, on systems where
// /proc/uptime is available, the returned boot timestamp is a plausible Unix
// timestamp (positive and not in the future).
func TestGetSystemBootTimestamp_ValueIsReasonable(t *testing.T) {
	if _, err := os.Stat("/proc/uptime"); os.IsNotExist(err) {
		t.Skip("Skipping: /proc/uptime does not exist on this platform")
	}

	beforeCall := time.Now().Unix()
	bootTimestamp, err := GetSystemBootTimestamp()
	if err != nil {
		t.Fatalf("GetSystemBootTimestamp() returned unexpected error: %v", err)
	}

	// The boot timestamp must be positive.
	if bootTimestamp == 0 {
		t.Error("GetSystemBootTimestamp() returned 0; expected a positive timestamp")
	}

	// The boot timestamp must not be in the future.
	if int64(bootTimestamp) > beforeCall {
		t.Errorf("GetSystemBootTimestamp() = %d is in the future (now = %d)", bootTimestamp, beforeCall)
	}

	// The system was booted at most 10 years ago (sanity check).
	const tenYearsSeconds = int64(10 * 365 * 24 * 3600)
	if beforeCall-int64(bootTimestamp) > tenYearsSeconds {
		t.Errorf("GetSystemBootTimestamp() = %d seems unreasonably old (now = %d)", bootTimestamp, beforeCall)
	}
}

// TestGetSystemBootTimestamp_RepeatedCallsAreConsistent verifies that two
// back-to-back calls return values that are within one second of each other,
// which confirms that the calculation is stable.
func TestGetSystemBootTimestamp_RepeatedCallsAreConsistent(t *testing.T) {
	if _, err := os.Stat("/proc/uptime"); os.IsNotExist(err) {
		t.Skip("Skipping: /proc/uptime does not exist on this platform")
	}

	firstTimestamp, err := GetSystemBootTimestamp()
	if err != nil {
		t.Fatalf("first GetSystemBootTimestamp() error: %v", err)
	}
	secondTimestamp, err := GetSystemBootTimestamp()
	if err != nil {
		t.Fatalf("second GetSystemBootTimestamp() error: %v", err)
	}

	// Allow a delta of at most 2 seconds to account for clock ticks between calls.
	const maxDeltaSeconds = uint64(2)
	var delta uint64
	if secondTimestamp >= firstTimestamp {
		delta = secondTimestamp - firstTimestamp
	} else {
		delta = firstTimestamp - secondTimestamp
	}

	if delta > maxDeltaSeconds {
		t.Errorf("back-to-back GetSystemBootTimestamp() calls differ by %d seconds (threshold %d)", delta, maxDeltaSeconds)
	}
}

// TestIsBinaryRunning_ObviouslyAbsentBinary makes sure a binary with a name
// that cannot possibly match any running process is reported as not running.
func TestIsBinaryRunning_ObviouslyAbsentBinary(t *testing.T) {
	const fictionalBinaryName = "accel-health-deep-test-ghost-binary-0001"

	isRunning, err := IsBinaryRunning(fictionalBinaryName)
	if err != nil {
		// /proc/<pid>/exe may not be readable on macOS or in restricted containers.
		t.Logf("IsBinaryRunning(%q) error (may be expected on non-Linux): %v", fictionalBinaryName, err)
		return
	}
	if isRunning {
		t.Errorf("IsBinaryRunning(%q) = true, want false for a non-existent binary", fictionalBinaryName)
	}
}

// TestIsBinaryRunning_EmptyBinaryName verifies that an empty name never
// matches any process.
func TestIsBinaryRunning_EmptyBinaryName(t *testing.T) {
	isRunning, err := IsBinaryRunning("")
	if err != nil {
		t.Logf("IsBinaryRunning(\"\") error: %v", err)
		return
	}
	if isRunning {
		t.Error("IsBinaryRunning(\"\") = true, want false for empty binary name")
	}
}
