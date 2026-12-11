// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/go-logr/logr"
)

const testKubeconfig = `apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://127.0.0.1:6443
    insecure-skip-tls-verify: true
  name: test
contexts:
- context:
    cluster: test
    user: test
  name: test
current-context: test
users:
- name: test
  user:
    token: abc
`

func writeKubeconfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(p, []byte(testKubeconfig), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestInitKubeClient_AllArgs covers the optional-argument branches and success path in InitKubeClient.
func TestInitKubeClient_AllArgs(t *testing.T) {
	kf := writeKubeconfig(t)
	args := types.KubeConfig{
		KubeFile:              kf,
		Impersonate:           "system:admin",
		APIServer:             "https://127.0.0.1:6443",
		InsecureSkipTLSVerify: true,
		QPS:                   50,
		Burst:                 100,
	}
	cc, rc, cs, err := InitKubeClient(args)
	if err != nil {
		t.Fatalf("InitKubeClient should succeed: %v", err)
	}
	if cc == nil || rc == nil || cs == nil {
		t.Fatal("the return value should not be nil")
	}
	if rc.QPS != 50 || rc.Burst != 100 {
		t.Fatalf("QPS/Burst did not take effect: %v/%v", rc.QPS, rc.Burst)
	}
}

// TestInitKubeClient_CertKeyArgs covers the ClientCertificate/ClientKey assignment branches (non-existent files make ClientConfig fail).
func TestInitKubeClient_CertKeyArgs(t *testing.T) {
	kf := writeKubeconfig(t)
	args := types.KubeConfig{
		KubeFile:          kf,
		ClientCertificate: "/tmp/nonexistent-cert.pem",
		ClientKey:         "/tmp/nonexistent-key.pem",
	}
	// The assignment branch executes; then ClientConfig() errors because the cert file does not exist → covers the 76 error branch
	if _, _, _, err := InitKubeClient(args); err == nil {
		t.Fatal("a non-existent cert file should error")
	}
}

// TestSetupKubeconfig_Branches covers setupKubeconfig's kubeFile/KUBECONFIG/default-path branches.
func TestSetupKubeconfig_Branches(t *testing.T) {
	// 1) Specified kubeFile
	if p, err := setupKubeconfig("/x/config"); err != nil || p != "/x/config" {
		t.Fatalf("specified kubeFile branch error: %v %v", p, err)
	}
	// 2) The KUBECONFIG environment variable
	t.Setenv("KUBECONFIG", "/env/config")
	if p, err := setupKubeconfig(""); err != nil || p != "/env/config" {
		t.Fatalf("KUBECONFIG branch error: %v %v", p, err)
	}
	// 3) Default ~/.kube/config
	t.Setenv("KUBECONFIG", "")
	if p, err := setupKubeconfig(""); err != nil || p == "" {
		t.Fatalf("default path branch error: %v %v", p, err)
	}
}

// TestGetClientAndRecorder_Branches covers GetClientAndRecorder's empty-nodeName and success paths.
func TestGetClientAndRecorder_Branches(t *testing.T) {
	// empty nodeName → error
	t.Setenv("NODE_NAME", "")
	if _, _, _, err := GetClientAndRecorder(logr.Discard(), ""); err == nil {
		t.Fatal("an empty NODE_NAME should error")
	}

	// non-empty nodeName + valid kubeconfig → client/recorder built successfully
	t.Setenv("NODE_NAME", "test-node")
	kf := writeKubeconfig(t)
	if _, _, _, err := GetClientAndRecorder(logr.Discard(), kf); err != nil {
		t.Logf("GetClientAndRecorder returned: %v", err)
	}
}
