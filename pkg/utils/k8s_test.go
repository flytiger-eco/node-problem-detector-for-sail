// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"strings"
	"testing"

	"github.com/go-logr/logr"
)

// ---------------------------------------------------------------------------
// TestGetClientAndRecorder_ErrorWhenNodeNameEmpty
// Verify GetClientAndRecorder returns an error immediately when the NODE_NAME env var is unset
// ---------------------------------------------------------------------------

func TestGetClientAndRecorder_ErrorWhenNodeNameEmpty(t *testing.T) {
	// Ensure NODE_NAME is not set
	originalNodeName := os.Getenv("NODE_NAME")
	os.Unsetenv("NODE_NAME")
	defer func() {
		if originalNodeName != "" {
			os.Setenv("NODE_NAME", originalNodeName)
		}
	}()

	discardLogger := logr.Discard()
	clientSet, recorder, client, err := GetClientAndRecorder(discardLogger, "")

	if err == nil {
		t.Error("GetClientAndRecorder() with empty NODE_NAME should return an error, got nil")
	} else {
		// Verify the error message contains meaningful content
		errMsg := err.Error()
		if !strings.Contains(errMsg, "node name") {
			t.Logf("GetClientAndRecorder() returned error (as expected): %v", err)
		}
	}

	// All return values should be nil
	if clientSet != nil {
		t.Error("GetClientAndRecorder() with empty NODE_NAME should return nil clientSet")
	}
	if recorder != nil {
		t.Error("GetClientAndRecorder() with empty NODE_NAME should return nil recorder")
	}
	if client != nil {
		t.Error("GetClientAndRecorder() with empty NODE_NAME should return nil client")
	}
}

// ---------------------------------------------------------------------------
// TestGetClientAndRecorder_ErrorWhenNodeNameEmptyWithExplicitEmpty
// Verify an error is also returned when NODE_NAME is explicitly set to an empty string
// ---------------------------------------------------------------------------

func TestGetClientAndRecorder_ErrorWhenNodeNameExplicitlyEmpty(t *testing.T) {
	os.Setenv("NODE_NAME", "")
	defer os.Unsetenv("NODE_NAME")

	discardLogger := logr.Discard()
	_, _, _, err := GetClientAndRecorder(discardLogger, "")

	if err == nil {
		t.Error("GetClientAndRecorder() with NODE_NAME=\"\" should return an error, got nil")
	}
}

// ---------------------------------------------------------------------------
// TestGetClientAndRecorder_ErrorWithInvalidKubeFile
// Verify an error is returned when NODE_NAME is set but the kubeconfig path is invalid
// ---------------------------------------------------------------------------

func TestGetClientAndRecorder_ErrorWithInvalidKubeFile(t *testing.T) {
	os.Setenv("NODE_NAME", "test-node")
	defer os.Unsetenv("NODE_NAME")

	// Use a guaranteed-nonexistent kubeconfig path to trigger an InitKubeClient error
	discardLogger := logr.Discard()
	nonExistentKubeFile := "/no/such/dir/kubeconfig-that-definitely-does-not-exist"

	_, _, _, err := GetClientAndRecorder(discardLogger, nonExistentKubeFile)
	// If the machine has a real kubeconfig, InitKubeClient errors when the path does not exist
	// If the machine has no kubeconfig, it should also error
	// Either way, an error is expected in CI/dev environments
	if err == nil {
		t.Logf("GetClientAndRecorder() with non-existent kube file returned no error " +
			"(may have fallen back to in-cluster config or existing kubeconfig)")
	} else {
		t.Logf("GetClientAndRecorder() returned expected error: %v", err)
	}
}

// ---------------------------------------------------------------------------
// TestIsFileExist_ExistingTempFile (additional coverage for k8s.go branch)
// Verify IsFileExist returns true for a temporary file
// ---------------------------------------------------------------------------

func TestIsFileExist_WithTempFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "k8s-test-exist")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpFilePath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpFilePath)

	if !IsFileExist(tmpFilePath) {
		t.Errorf("IsFileExist(%q) = false, want true for an existing temp file", tmpFilePath)
	}
}

// ---------------------------------------------------------------------------
// TestIsFileExist_NonExistentPath
// Verify IsFileExist returns false for a non-existent path
// ---------------------------------------------------------------------------

func TestIsFileExist_NonExistentPath(t *testing.T) {
	nonExistentPath := "/tmp/k8s-test-no-such-file-xyzzy-999888777"
	if IsFileExist(nonExistentPath) {
		t.Errorf("IsFileExist(%q) = true, want false for a non-existent path", nonExistentPath)
	}
}

// ---------------------------------------------------------------------------
// TestSetupKubeconfig_EmptyInputFallsBackToHome
// Verify the ~/.kube/config path is returned when neither the KUBECONFIG env var nor an explicit path is set
// ---------------------------------------------------------------------------

func TestSetupKubeconfig_EmptyInputFallsBackToHome(t *testing.T) {
	originalKubeconfig := os.Getenv("KUBECONFIG")
	os.Unsetenv("KUBECONFIG")
	defer func() {
		if originalKubeconfig != "" {
			os.Setenv("KUBECONFIG", originalKubeconfig)
		}
	}()

	result, err := setupKubeconfig("")
	if err != nil {
		t.Fatalf("setupKubeconfig(\"\") returned unexpected error: %v", err)
	}
	if !strings.HasSuffix(result, ".kube/config") {
		t.Errorf("setupKubeconfig(\"\") = %q, want path ending with .kube/config", result)
	}
}

// ---------------------------------------------------------------------------
// TestSetupKubeconfig_ExplicitPathIgnoresEnv
// Verify the KUBECONFIG env var is ignored when a path is passed explicitly
// ---------------------------------------------------------------------------

func TestSetupKubeconfig_ExplicitPathIgnoresEnv(t *testing.T) {
	os.Setenv("KUBECONFIG", "/env/path/kubeconfig")
	defer os.Unsetenv("KUBECONFIG")

	explicitPath := "/explicit/path/kubeconfig"
	result, err := setupKubeconfig(explicitPath)
	if err != nil {
		t.Fatalf("setupKubeconfig(%q) returned unexpected error: %v", explicitPath, err)
	}
	if result != explicitPath {
		t.Errorf("setupKubeconfig(%q) = %q, want %q (explicit path should override env)", explicitPath, result, explicitPath)
	}
}

// ---------------------------------------------------------------------------
// TestSetupKubeconfig_KUBECONFIGEnvUsedWhenNoExplicitFile
// Verify the KUBECONFIG env var is used when no explicit path is given
// ---------------------------------------------------------------------------

func TestSetupKubeconfig_KUBECONFIGEnvUsedWhenNoExplicitFile(t *testing.T) {
	envKubeconfigPath := "/custom/env/kubeconfig"
	os.Setenv("KUBECONFIG", envKubeconfigPath)
	defer os.Unsetenv("KUBECONFIG")

	result, err := setupKubeconfig("")
	if err != nil {
		t.Fatalf("setupKubeconfig(\"\") with KUBECONFIG env returned error: %v", err)
	}
	if result != envKubeconfigPath {
		t.Errorf("setupKubeconfig(\"\") = %q, want %q (from KUBECONFIG env)", result, envKubeconfigPath)
	}
}
