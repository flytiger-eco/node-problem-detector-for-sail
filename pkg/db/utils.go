// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"fmt"
	"runtime"

	"github.com/go-logr/logr"
)

// SafeExecute executes the function f and catches panics
func SafeExecute(logger logr.Logger, f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			// Catch the panic and print the full stack
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			stack := string(buf[:n])
			logger.Error(nil, "panic recovery in DeviceTable.Query", "err", r, "stack", stack)
			// Convert to a plain error
			err = fmt.Errorf("panic during database operation: %v", r)
		}
	}()
	return f()
}
