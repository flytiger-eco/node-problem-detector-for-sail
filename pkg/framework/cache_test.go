// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// Test helper: cacheTestData implements the Data interface.
// It records how many times Clone() has been called so we can verify
// that the cache really clones Data values on Set and Get.
// ---------------------------------------------------------------------------

type cacheTestData struct {
	Value      string
	CloneCount int
}

func (d *cacheTestData) Clone() Data {
	return &cacheTestData{
		Value:      d.Value,
		CloneCount: d.CloneCount + 1,
	}
}

// ---------------------------------------------------------------------------
// TestNewCache
// ---------------------------------------------------------------------------

func TestNewCache(t *testing.T) {
	c := NewCache()
	if c == nil {
		t.Fatal("NewCache() returned nil, expected a valid Cache instance")
	}
}

// ---------------------------------------------------------------------------
// TestCache_SetAndGet – primitive (non-Data) values
// ---------------------------------------------------------------------------

func TestCache_SetAndGet_Primitive(t *testing.T) {
	testCases := []struct {
		name        string
		key         string
		value       any
		wantMissing bool // true when we should NOT find the key
	}{
		{name: "string value", key: "strKey", value: "hello"},
		{name: "int value", key: "intKey", value: 42},
		{name: "bool true", key: "boolTrue", value: true},
		{name: "bool false", key: "boolFalse", value: false},
		{name: "float value", key: "floatKey", value: 3.14},
		{name: "nil value", key: "nilKey", value: nil},
	}

	c := NewCache()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c.Set(tc.key, tc.value)

			gotValue, gotOk := c.Get(tc.key)
			if !gotOk {
				t.Fatalf("Get(%q) returned ok=false, expected true", tc.key)
			}
			if gotValue != tc.value {
				t.Errorf("Get(%q) = %v, want %v", tc.key, gotValue, tc.value)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestCache_Get_MissingKey
// ---------------------------------------------------------------------------

func TestCache_Get_MissingKey(t *testing.T) {
	c := NewCache()

	gotValue, gotOk := c.Get("does-not-exist")
	if gotOk {
		t.Errorf("Get on missing key returned ok=true, expected false")
	}
	if gotValue != nil {
		t.Errorf("Get on missing key returned %v, expected nil", gotValue)
	}
}

// ---------------------------------------------------------------------------
// TestCache_Set_OverwriteExistingKey
// ---------------------------------------------------------------------------

func TestCache_Set_OverwriteExistingKey(t *testing.T) {
	c := NewCache()
	const key = "overwrite-key"

	c.Set(key, "original")
	c.Set(key, "updated")

	gotValue, gotOk := c.Get(key)
	if !gotOk {
		t.Fatalf("Get(%q) returned ok=false after overwrite", key)
	}
	if gotValue != "updated" {
		t.Errorf("Get(%q) = %v, want %q", key, gotValue, "updated")
	}
}

// ---------------------------------------------------------------------------
// TestCache_Delete
// ---------------------------------------------------------------------------

func TestCache_Delete(t *testing.T) {
	testCases := []struct {
		name          string
		presetKeys    []string
		deleteKey     string
		expectedAlive []string
	}{
		{
			name:          "delete existing key",
			presetKeys:    []string{"alpha", "beta", "gamma"},
			deleteKey:     "beta",
			expectedAlive: []string{"alpha", "gamma"},
		},
		{
			name:          "delete only key",
			presetKeys:    []string{"only"},
			deleteKey:     "only",
			expectedAlive: []string{},
		},
		{
			name:          "delete non-existing key is a no-op",
			presetKeys:    []string{"x", "y"},
			deleteKey:     "z",
			expectedAlive: []string{"x", "y"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewCache()

			for _, k := range tc.presetKeys {
				c.Set(k, k+"-value")
			}

			c.Delete(tc.deleteKey)

			// deleted key must no longer be present
			if _, ok := c.Get(tc.deleteKey); ok {
				t.Errorf("key %q still present after Delete", tc.deleteKey)
			}

			// all expected-alive keys must still be accessible
			for _, k := range tc.expectedAlive {
				if _, ok := c.Get(k); !ok {
					t.Errorf("key %q unexpectedly missing after deleting %q", k, tc.deleteKey)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestCache_Delete_Idempotent – deleting the same key twice must not panic
// ---------------------------------------------------------------------------

func TestCache_Delete_Idempotent(t *testing.T) {
	c := NewCache()
	c.Set("k", "v")
	c.Delete("k")
	// second delete should be a safe no-op
	c.Delete("k")

	if _, ok := c.Get("k"); ok {
		t.Error("key still present after double Delete")
	}
}

// ---------------------------------------------------------------------------
// TestCache_Clear
// ---------------------------------------------------------------------------

func TestCache_Clear(t *testing.T) {
	testCases := []struct {
		name       string
		presetKeys []string
	}{
		{name: "clear non-empty cache", presetKeys: []string{"a", "b", "c"}},
		{name: "clear already empty cache", presetKeys: []string{}},
		{name: "clear single-entry cache", presetKeys: []string{"solo"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewCache()
			for _, k := range tc.presetKeys {
				c.Set(k, k)
			}

			c.Clear()

			for _, k := range tc.presetKeys {
				if _, ok := c.Get(k); ok {
					t.Errorf("key %q still present after Clear()", k)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestCache_Clear_ThenReuse – cache should be usable after Clear
// ---------------------------------------------------------------------------

func TestCache_Clear_ThenReuse(t *testing.T) {
	c := NewCache()
	c.Set("initial", 1)
	c.Clear()

	c.Set("fresh", 2)
	gotValue, gotOk := c.Get("fresh")
	if !gotOk {
		t.Fatal("Get after Clear + Set returned ok=false")
	}
	if gotValue != 2 {
		t.Errorf("Get after Clear + Set = %v, want 2", gotValue)
	}
}

// ---------------------------------------------------------------------------
// TestCache_DataInterface_SetClonesValue
// Verifies that when a Data value is stored, the cache stores a clone so
// that subsequent mutations to the original do not affect the cached copy.
// ---------------------------------------------------------------------------

func TestCache_DataInterface_SetClonesValue(t *testing.T) {
	c := NewCache()
	original := &cacheTestData{Value: "original"}

	c.Set("dataKey", original)

	// Mutate the original after storing
	original.Value = "mutated"

	gotRaw, ok := c.Get("dataKey")
	if !ok {
		t.Fatal("Get returned ok=false for a key that was Set")
	}

	gotData, ok := gotRaw.(*cacheTestData)
	if !ok {
		t.Fatalf("Got unexpected type %T, want *cacheTestData", gotRaw)
	}

	// The cache should hold the cloned (pre-mutation) value
	if gotData.Value != "original" {
		t.Errorf("cached value = %q, want %q – Set did not clone the Data value", gotData.Value, "original")
	}
}

// ---------------------------------------------------------------------------
// TestCache_DataInterface_GetClonesValue
// Verifies that Get returns a clone of the stored Data value so that
// mutations to the returned value do not affect future calls.
// ---------------------------------------------------------------------------

func TestCache_DataInterface_GetClonesValue(t *testing.T) {
	c := NewCache()
	c.Set("dataKey", &cacheTestData{Value: "stored"})

	// First get
	firstRaw, _ := c.Get("dataKey")
	firstData := firstRaw.(*cacheTestData)

	// Mutate the first result
	firstData.Value = "tampered"

	// Second get must still return the unchanged stored value
	secondRaw, ok := c.Get("dataKey")
	if !ok {
		t.Fatal("second Get returned ok=false")
	}
	secondData := secondRaw.(*cacheTestData)

	if secondData.Value != "stored" {
		t.Errorf("second Get returned %q, want %q – Get did not return a clone", secondData.Value, "stored")
	}
}

// ---------------------------------------------------------------------------
// TestCache_DataInterface_CloneCountIncrement
// Each Get on a Data value increments CloneCount by 1 (one Clone per Get,
// one per Set).
// ---------------------------------------------------------------------------

func TestCache_DataInterface_CloneCountIncrement(t *testing.T) {
	c := NewCache()
	initial := &cacheTestData{Value: "v", CloneCount: 0}

	// Set stores a clone → stored CloneCount = 1
	c.Set("k", initial)

	// First Get returns a clone of the stored copy → returned CloneCount = 2
	firstRaw, _ := c.Get("k")
	firstData := firstRaw.(*cacheTestData)
	if firstData.CloneCount != 2 {
		t.Errorf("after Set+Get CloneCount = %d, want 2", firstData.CloneCount)
	}

	// Second Get → another clone of the stored copy → CloneCount = 2 again
	secondRaw, _ := c.Get("k")
	secondData := secondRaw.(*cacheTestData)
	if secondData.CloneCount != 2 {
		t.Errorf("second Get CloneCount = %d, want 2", secondData.CloneCount)
	}
}

// ---------------------------------------------------------------------------
// TestCache_MixedDataAndPrimitive
// A cache can hold both Data-implementing and plain values simultaneously.
// ---------------------------------------------------------------------------

func TestCache_MixedDataAndPrimitive(t *testing.T) {
	c := NewCache()
	c.Set("data", &cacheTestData{Value: "structured"})
	c.Set("prim", "plain-string")

	rawData, okData := c.Get("data")
	rawPrim, okPrim := c.Get("prim")

	if !okData || !okPrim {
		t.Fatalf("Get returned ok=false: okData=%v okPrim=%v", okData, okPrim)
	}

	dataVal, ok := rawData.(*cacheTestData)
	if !ok {
		t.Fatalf("expected *cacheTestData, got %T", rawData)
	}
	if dataVal.Value != "structured" {
		t.Errorf("Data value = %q, want %q", dataVal.Value, "structured")
	}
	if rawPrim != "plain-string" {
		t.Errorf("primitive value = %v, want %q", rawPrim, "plain-string")
	}
}

// ---------------------------------------------------------------------------
// TestCache_ConcurrentAccess
// Runs many goroutines performing Set, Get, Delete, and Clear concurrently
// to expose any data races when run with -race.
// ---------------------------------------------------------------------------

func TestCache_ConcurrentAccess(t *testing.T) {
	const numWorkers = 50
	const numOperationsPerWorker = 100

	c := NewCache()
	var waitGroup sync.WaitGroup

	// Writers
	for workerIndex := 0; workerIndex < numWorkers; workerIndex++ {
		waitGroup.Add(1)
		go func(id int) {
			defer waitGroup.Done()
			for opIndex := 0; opIndex < numOperationsPerWorker; opIndex++ {
				key := "key"
				c.Set(key, id*numOperationsPerWorker+opIndex)
			}
		}(workerIndex)
	}

	// Readers
	for workerIndex := 0; workerIndex < numWorkers; workerIndex++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for opIndex := 0; opIndex < numOperationsPerWorker; opIndex++ {
				c.Get("key")
			}
		}()
	}

	// Deleters
	for workerIndex := 0; workerIndex < numWorkers/10; workerIndex++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for opIndex := 0; opIndex < numOperationsPerWorker; opIndex++ {
				c.Delete("key")
			}
		}()
	}

	// Clearers
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		for opIndex := 0; opIndex < 10; opIndex++ {
			c.Clear()
		}
	}()

	waitGroup.Wait()
	// No panic or data-race → test passes
}

// ---------------------------------------------------------------------------
// TestCache_ConcurrentDataAccess
// Verifies that concurrent Get / Set of Data values does not cause races
// and that each caller receives its own independent clone.
// ---------------------------------------------------------------------------

func TestCache_ConcurrentDataAccess(t *testing.T) {
	const numGoroutines = 40

	c := NewCache()
	c.Set("shared", &cacheTestData{Value: "initial"})

	var waitGroup sync.WaitGroup
	results := make([]*cacheTestData, numGoroutines)

	for goroutineIndex := 0; goroutineIndex < numGoroutines; goroutineIndex++ {
		waitGroup.Add(1)
		go func(idx int) {
			defer waitGroup.Done()
			raw, ok := c.Get("shared")
			if !ok {
				return
			}
			if d, ok := raw.(*cacheTestData); ok {
				// Each goroutine mutates its own copy
				d.Value = "modified-by-goroutine"
				results[idx] = d
			}
		}(goroutineIndex)
	}

	waitGroup.Wait()

	// The stored value must still be "initial" – no goroutine should have
	// been able to corrupt the cache-internal copy.
	raw, ok := c.Get("shared")
	if !ok {
		t.Fatal("shared key missing after concurrent access")
	}
	stored := raw.(*cacheTestData)
	if stored.Value != "initial" {
		t.Errorf("stored value corrupted to %q after concurrent access, want %q",
			stored.Value, "initial")
	}
}

// ---------------------------------------------------------------------------
// TestCache_SetSameKey_MultipleTypes
// Replacing a Data value with a primitive (and vice-versa) must work.
// ---------------------------------------------------------------------------

func TestCache_SetSameKey_MultipleTypes(t *testing.T) {
	c := NewCache()
	const key = "shapeshifter"

	// First: store a Data value
	c.Set(key, &cacheTestData{Value: "data"})
	raw1, ok1 := c.Get(key)
	if !ok1 {
		t.Fatal("Get after setting Data value returned ok=false")
	}
	if _, isData := raw1.(*cacheTestData); !isData {
		t.Errorf("expected *cacheTestData, got %T", raw1)
	}

	// Second: overwrite with a plain int
	c.Set(key, 999)
	raw2, ok2 := c.Get(key)
	if !ok2 {
		t.Fatal("Get after overwriting with int returned ok=false")
	}
	if raw2 != 999 {
		t.Errorf("expected 999, got %v", raw2)
	}

	// Third: overwrite back with a Data value
	c.Set(key, &cacheTestData{Value: "back-to-data"})
	raw3, ok3 := c.Get(key)
	if !ok3 {
		t.Fatal("Get after second Data overwrite returned ok=false")
	}
	data3, ok := raw3.(*cacheTestData)
	if !ok {
		t.Fatalf("expected *cacheTestData after second overwrite, got %T", raw3)
	}
	if data3.Value != "back-to-data" {
		t.Errorf("value = %q, want %q", data3.Value, "back-to-data")
	}
}
