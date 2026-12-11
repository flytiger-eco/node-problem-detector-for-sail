// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package types

type KubeConfig struct {
	// --kubeconfig
	KubeFile string
	// --server
	APIServer string
	// --as
	Impersonate string
	// --client-key
	ClientKey string
	// --client-certificate
	ClientCertificate string
	// --insecure-skip-tls-verify
	InsecureSkipTLSVerify bool
	// --qps
	QPS int
	// --burst
	Burst int
}
