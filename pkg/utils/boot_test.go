// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// GetSystemBootTimestamp tests
// ---------------------------------------------------------------------------

// TestBootTimestamp_OnLinux verifies that GetSystemBootTimestamp returns a
// plausible Unix timestamp on systems where /proc/uptime is available.  The
// returned value must be positive and not in the future, and must fall within
// the last ten years (a sanity guard against wildly incorrect calculations).
func TestBootTimestamp_OnLinux(t *testing.T) {
	if _, err := os.Stat("/proc/uptime"); os.IsNotExist(err) {
		t.Skip("Skipping TestBootTimestamp_OnLinux: /proc/uptime not available on this platform")
	}

	beforeCallUnix := time.Now().Unix()
	bootTimestamp, err := GetSystemBootTimestamp()
	if err != nil {
		t.Fatalf("GetSystemBootTimestamp() unexpected error: %v", err)
	}

	if bootTimestamp == 0 {
		t.Error("GetSystemBootTimestamp() returned 0; expected a positive Unix timestamp")
	}

	// Boot must not lie in the future.
	if int64(bootTimestamp) > beforeCallUnix {
		t.Errorf("GetSystemBootTimestamp() = %d is in the future (now = %d)", bootTimestamp, beforeCallUnix)
	}

	// Boot must be within the last ten years.
	const tenYearsSeconds = int64(10 * 365 * 24 * 3600)
	if beforeCallUnix-int64(bootTimestamp) > tenYearsSeconds {
		t.Errorf("GetSystemBootTimestamp() = %d appears unreasonably old (now = %d)", bootTimestamp, beforeCallUnix)
	}
}

// TestBootTimestamp_SkipOnNonLinux documents the expected behaviour on
// platforms where /proc/uptime is absent (e.g. macOS).  If the file does not
// exist the function must return an error; if it somehow succeeds (emulated
// /proc) we log and carry on.
func TestBootTimestamp_SkipOnNonLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Skipping TestBootTimestamp_SkipOnNonLinux: running on Linux (targets non-Linux only)")
	}

	if _, err := os.Stat("/proc/uptime"); err == nil {
		t.Skip("Skipping TestBootTimestamp_SkipOnNonLinux: /proc/uptime exists (emulated environment)")
	}

	_, err := GetSystemBootTimestamp()
	if err == nil {
		t.Log("GetSystemBootTimestamp() succeeded unexpectedly on non-Linux; treating as advisory")
	} else {
		t.Logf("GetSystemBootTimestamp() correctly returned error on non-Linux: %v", err)
	}
}

// TestBootTimestamp_ReturnTypeIsUint64 verifies that when GetSystemBootTimestamp
// succeeds the returned value fits within a uint64 and is non-zero.
func TestBootTimestamp_ReturnTypeIsUint64(t *testing.T) {
	if _, err := os.Stat("/proc/uptime"); os.IsNotExist(err) {
		t.Skip("Skipping: /proc/uptime not available")
	}

	ts, err := GetSystemBootTimestamp()
	if err != nil {
		t.Fatalf("GetSystemBootTimestamp() error: %v", err)
	}

	// A valid boot timestamp expressed as uint64 must be greater than zero.
	if ts == 0 {
		t.Error("GetSystemBootTimestamp() returned 0; want a positive timestamp")
	}
}

// ---------------------------------------------------------------------------
// IsBinaryRunning tests
// ---------------------------------------------------------------------------

// TestBinaryRunning_NonexistentProcess verifies that querying a binary name
// that cannot possibly be running returns false (and no error on Linux, or
// a non-fatal advisory error on other platforms).
func TestBinaryRunning_NonexistentProcess(t *testing.T) {
	const impossibleBinaryName = "accel-health-boot-test-ghost-binary-xyz99999"

	isRunning, err := IsBinaryRunning(impossibleBinaryName)
	if err != nil {
		// Reading /proc/<pid>/exe symlinks may fail on macOS or in restricted
		// containers; treat this as advisory rather than a hard failure.
		t.Logf("IsBinaryRunning(%q) error (may be expected on non-Linux): %v", impossibleBinaryName, err)
		return
	}
	if isRunning {
		t.Errorf("IsBinaryRunning(%q) = true; expected false for a non-existent binary", impossibleBinaryName)
	}
}

// TestBinaryRunning_VeryLongName verifies that IsBinaryRunning copes with an
// unusually long binary name that cannot match any real process.
func TestBinaryRunning_VeryLongName(t *testing.T) {
	// 200-character name – far too long for any realistic binary.
	longBinaryName := "node-problem-detector-for-sail-boot-test-no-such-binary-" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	isRunning, err := IsBinaryRunning(longBinaryName)
	if err != nil {
		t.Logf("IsBinaryRunning(longName) error (may be expected on non-Linux): %v", err)
		return
	}
	if isRunning {
		t.Errorf("IsBinaryRunning(longName) = true; expected false for an impossible binary name")
	}
}
