// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"os"
	"sync"
	"testing"

	"github.com/go-logr/logr"
)

// newTestNotifier creates a minimal Notifier suitable for unit tests that do
// not need a live Kubernetes cluster.
func newTestNotifier() *Notifier {
	return &Notifier{
		logger: logr.Discard(),
		lock:   &sync.Mutex{},
		config: &NotifierConfig{},
	}
}

// ---------------------------------------------------------------------------
// Helper functions
// ---------------------------------------------------------------------------

// fileModTime returns the modification time of the file as a Unix nanosecond
// timestamp.  The test is failed if the file cannot be stat'd.
func fileModTime(t *testing.T, filePath string) int64 {
	t.Helper()
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("os.Stat(%q) failed: %v", filePath, err)
	}
	return info.ModTime().UnixNano()
}

// containsString is a helper to check if haystack contains needle.
func containsString(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle ||
		func() bool {
			for i := 0; i <= len(haystack)-len(needle); i++ {
				if haystack[i:i+len(needle)] == needle {
					return true
				}
			}
			return false
		}())
}
