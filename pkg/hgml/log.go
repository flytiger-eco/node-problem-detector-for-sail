// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package hgml

import (
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/go-logr/logr"
)

// logger returns the package-level logger (the V(8) instrumentation writes through it).
func logger() logr.Logger {
	return log.GetLogger().WithName("hgml")
}
