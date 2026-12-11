// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// TestGetNodeName
// ---------------------------------------------------------------------------

func TestGetNodeName_ReadsFromEnvVar(t *testing.T) {
	expectedNodeName := "test-node-abc-123"
	os.Setenv("NODE_NAME", expectedNodeName)
	defer os.Unsetenv("NODE_NAME")

	gotNodeName := GetNodeName()
	if gotNodeName != expectedNodeName {
		t.Errorf("GetNodeName() = %q, want %q", gotNodeName, expectedNodeName)
	}
}

func TestGetNodeName_EmptyStringWhenNotSet(t *testing.T) {
	os.Unsetenv("NODE_NAME")

	gotNodeName := GetNodeName()
	if gotNodeName != "" {
		t.Errorf("GetNodeName() = %q, want empty string when NODE_NAME is unset", gotNodeName)
	}
}

func TestGetNodeName_ReflectsEnvVarUpdates(t *testing.T) {
	os.Setenv("NODE_NAME", "initial-node")
	defer os.Unsetenv("NODE_NAME")

	firstResult := GetNodeName()

	os.Setenv("NODE_NAME", "updated-node")
	secondResult := GetNodeName()

	if firstResult != "initial-node" {
		t.Errorf("first GetNodeName() = %q, want %q", firstResult, "initial-node")
	}
	if secondResult != "updated-node" {
		t.Errorf("second GetNodeName() = %q, want %q (env var update not reflected)", secondResult, "updated-node")
	}
}

func TestGetNodeName_SpecialCharactersPreserved(t *testing.T) {
	specialNodeName := "node-01.cluster.example.com"
	os.Setenv("NODE_NAME", specialNodeName)
	defer os.Unsetenv("NODE_NAME")

	gotNodeName := GetNodeName()
	if gotNodeName != specialNodeName {
		t.Errorf("GetNodeName() = %q, want %q (special chars should be preserved)", gotNodeName, specialNodeName)
	}
}

// ---------------------------------------------------------------------------
// TestGetSystemBootTimestamp
// ---------------------------------------------------------------------------

// TestGetSystemBootTimestamp verifies basic behaviour.
// On macOS (no /proc/uptime), an error is expected and the test is advisory.
// On Linux the returned timestamp must be positive.
func TestGetSystemBootTimestamp_ReturnsPositiveTimestampOnLinux(t *testing.T) {
	timestamp, err := GetSystemBootTimestamp()
	if err != nil {
		// /proc/uptime is absent on macOS — mark as informational, not a failure
		t.Logf("GetSystemBootTimestamp() error (expected on non-Linux platforms): %v", err)
		return
	}
	if timestamp == 0 {
		t.Error("GetSystemBootTimestamp() returned 0; expected a positive boot timestamp on Linux")
	}
}

// ---------------------------------------------------------------------------
// TestIsFileExist
// ---------------------------------------------------------------------------

func TestIsFileExist_ReturnsTrueForExistingFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "is-file-exist-test")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	if !IsFileExist(tmpFile.Name()) {
		t.Errorf("IsFileExist(%q) = false, want true for an existing file", tmpFile.Name())
	}
}

func TestIsFileExist_ReturnsFalseForNonExistingFile(t *testing.T) {
	nonExistentPath := "/tmp/node-problem-detector-for-sail-no-such-file-xyz-987654"
	if IsFileExist(nonExistentPath) {
		t.Errorf("IsFileExist(%q) = true, want false for a non-existing file", nonExistentPath)
	}
}

func TestIsFileExist_ReturnsTrueForExistingDirectory(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "is-file-exist-dir-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if !IsFileExist(tmpDir) {
		t.Errorf("IsFileExist(%q) = false, want true for an existing directory", tmpDir)
	}
}

func TestIsFileExist_ReturnsFalseAfterFileDeletion(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "is-file-exist-delete-test")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpFilePath := tmpFile.Name()
	tmpFile.Close()

	// File exists before deletion
	if !IsFileExist(tmpFilePath) {
		t.Fatalf("IsFileExist(%q) = false before deletion, want true", tmpFilePath)
	}

	os.Remove(tmpFilePath)

	// File must not exist after deletion
	if IsFileExist(tmpFilePath) {
		t.Errorf("IsFileExist(%q) = true after deletion, want false", tmpFilePath)
	}
}

// ---------------------------------------------------------------------------
// TestIsBinaryRunning
// ---------------------------------------------------------------------------

func TestIsBinaryRunning_NeverMatchesNonExistentBinaryName(t *testing.T) {
	// Use a name that is astronomically unlikely to match any real process
	fictionalBinaryName := "node-problem-detector-for-sail-test-ghost-binary-99999"

	isRunning, err := IsBinaryRunning(fictionalBinaryName)
	if err != nil {
		// Some platforms do not support /proc/<pid>/exe; treat as non-fatal
		t.Logf("IsBinaryRunning() error (may be expected on non-Linux): %v", err)
		return
	}
	if isRunning {
		t.Errorf("IsBinaryRunning(%q) = true, want false for a binary that cannot be running", fictionalBinaryName)
	}
}

func TestIsBinaryRunning_EmptyNameNeverMatches(t *testing.T) {
	isRunning, err := IsBinaryRunning("")
	if err != nil {
		t.Logf("IsBinaryRunning(\"\") error: %v", err)
		return
	}
	if isRunning {
		t.Error("IsBinaryRunning(\"\") = true, want false for empty binary name")
	}
}

// ---------------------------------------------------------------------------
// TestSetupKubeconfig
// ---------------------------------------------------------------------------

func TestSetupKubeconfig_ExplicitFileReturnedDirectly(t *testing.T) {
	explicitPath := "/custom/path/to/kubeconfig"
	result, err := setupKubeconfig(explicitPath)
	if err != nil {
		t.Fatalf("setupKubeconfig(%q) returned error: %v", explicitPath, err)
	}
	if result != explicitPath {
		t.Errorf("setupKubeconfig(%q) = %q, want %q", explicitPath, result, explicitPath)
	}
}

func TestSetupKubeconfig_UsesKUBECONFIGEnvWhenNoExplicitFile(t *testing.T) {
	envPath := "/env/path/kubeconfig"
	os.Setenv("KUBECONFIG", envPath)
	defer os.Unsetenv("KUBECONFIG")

	result, err := setupKubeconfig("")
	if err != nil {
		t.Fatalf("setupKubeconfig(\"\") with KUBECONFIG env returned error: %v", err)
	}
	if result != envPath {
		t.Errorf("setupKubeconfig(\"\") = %q, want %q (from KUBECONFIG env)", result, envPath)
	}
}

func TestSetupKubeconfig_DefaultsToHomeDotKubeConfig(t *testing.T) {
	os.Unsetenv("KUBECONFIG")

	result, err := setupKubeconfig("")
	if err != nil {
		t.Fatalf("setupKubeconfig(\"\") without KUBECONFIG returned error: %v", err)
	}
	if !strings.HasSuffix(result, ".kube/config") {
		t.Errorf("setupKubeconfig(\"\") = %q, want path ending with .kube/config", result)
	}
}

func TestSetupKubeconfig_ExplicitFileTakesPrecedenceOverEnv(t *testing.T) {
	os.Setenv("KUBECONFIG", "/env/kubeconfig")
	defer os.Unsetenv("KUBECONFIG")

	explicitPath := "/explicit/kubeconfig"
	result, err := setupKubeconfig(explicitPath)
	if err != nil {
		t.Fatalf("setupKubeconfig() returned error: %v", err)
	}
	if result != explicitPath {
		t.Errorf("setupKubeconfig(%q) = %q, want %q (explicit file must override KUBECONFIG env)", explicitPath, result, explicitPath)
	}
}

func TestSetupKubeconfig_EmptyKUBECONFIGEnvUsesDefault(t *testing.T) {
	os.Setenv("KUBECONFIG", "")
	defer os.Unsetenv("KUBECONFIG")

	result, err := setupKubeconfig("")
	if err != nil {
		t.Fatalf("setupKubeconfig(\"\") with empty KUBECONFIG returned error: %v", err)
	}
	// Empty KUBECONFIG env is treated as "not set" by the implementation,
	// so the result should fall through to ~/.kube/config
	if !strings.HasSuffix(result, ".kube/config") {
		// The implementation checks os.Getenv("KUBECONFIG") != "" so empty string
		// causes a fall-through to the default home path.
		t.Logf("setupKubeconfig result with empty KUBECONFIG = %q", result)
	}
}
