package goconcurrentmaps

import (
	"sync"
	"testing"
)

// CounterMap interface that all implementations satisfy
type CounterMap interface {
	Increment(key string)
	Get(key string) (int, bool)
}

// TestSingleThreaded tests basic increment and get operations in a single thread
func TestSingleThreaded(t *testing.T) {
	implementations := []struct {
		name string
		cm   CounterMap
	}{
		{"MutexCounterMap", NewMutexCounterMap()},
		{"RWMutexCounterMap", NewRWMutexCounterMap()},
		{"SyncCounterMap", NewSyncCounterMap()},
	}

	for _, impl := range implementations {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.cm

			// Test non-existent key
			val, ok := cm.Get("nonexistent")
			if ok {
				t.Errorf("Expected key 'nonexistent' to not exist, but got value %d", val)
			}
			if val != 0 {
				t.Errorf("Expected value 0 for non-existent key, got %d", val)
			}

			// Test single increment
			cm.Increment("key1")
			val, ok = cm.Get("key1")
			if !ok {
				t.Errorf("Expected key 'key1' to exist after increment")
			}
			if val != 1 {
				t.Errorf("Expected value 1 after single increment, got %d", val)
			}

			// Test multiple increments
			cm.Increment("key1")
			cm.Increment("key1")
			cm.Increment("key1")
			val, ok = cm.Get("key1")
			if !ok {
				t.Errorf("Expected key 'key1' to exist")
			}
			if val != 4 {
				t.Errorf("Expected value 4 after 4 increments, got %d", val)
			}

			// Test multiple keys
			cm.Increment("key2")
			cm.Increment("key2")
			val2, ok2 := cm.Get("key2")
			if !ok2 {
				t.Errorf("Expected key 'key2' to exist")
			}
			if val2 != 2 {
				t.Errorf("Expected value 2 for key2, got %d", val2)
			}

			// Verify key1 is still correct
			val1, ok1 := cm.Get("key1")
			if !ok1 {
				t.Errorf("Expected key 'key1' to still exist")
			}
			if val1 != 4 {
				t.Errorf("Expected key1 to still be 4, got %d", val1)
			}
		})
	}
}

// TestConcurrent tests concurrent operations to detect race conditions
func TestConcurrent(t *testing.T) {
	implementations := []struct {
		name string
		cm   CounterMap
	}{
		{"MutexCounterMap", NewMutexCounterMap()},
		{"RWMutexCounterMap", NewRWMutexCounterMap()},
		{"SyncCounterMap", NewSyncCounterMap()},
	}

	for _, impl := range implementations {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.cm
			const numGoroutines = 100
			const incrementsPerGoroutine = 100

			// Test concurrent increments on a single key
			var wg sync.WaitGroup
			wg.Add(numGoroutines)

			for i := 0; i < numGoroutines; i++ {
				go func() {
					defer wg.Done()
					for j := 0; j < incrementsPerGoroutine; j++ {
						cm.Increment("concurrent_key")
					}
				}()
			}

			wg.Wait()

			// Verify the final count
			const expectedValue = numGoroutines * incrementsPerGoroutine
			val, ok := cm.Get("concurrent_key")
			if !ok {
				t.Errorf("Expected key 'concurrent_key' to exist")
			}
			if val != expectedValue {
				t.Errorf("Expected value %d after concurrent increments, got %d (lost %d increments)",
					expectedValue, val, expectedValue-val)
			}

			// Test concurrent increments on multiple keys
			const numKeys = 10
			wg.Add(numGoroutines * numKeys)

			for k := 0; k < numKeys; k++ {
				key := string(rune('a' + k))
				for i := 0; i < numGoroutines; i++ {
					go func(key string) {
						defer wg.Done()
						for j := 0; j < incrementsPerGoroutine; j++ {
							cm.Increment(key)
						}
					}(key)
				}
			}

			wg.Wait()

			// Verify all keys have correct counts
			for k := 0; k < numKeys; k++ {
				key := string(rune('a' + k))
				val, ok := cm.Get(key)
				if !ok {
					t.Errorf("Expected key '%s' to exist", key)
				}
				if val != expectedValue {
					t.Errorf("Key '%s': expected value %d, got %d (lost %d increments)",
						key, expectedValue, val, expectedValue-val)
				}
			}
		})
	}
}

func BenchmarkSingleThread(b *testing.B) {
	benchmarks := []struct {
		name string
		cm   CounterMap
	}{
		{"MutexCounterMap", NewMutexCounterMap()},
		{"RWMutexCounterMap", NewRWMutexCounterMap()},
		{"SyncCounterMap", NewSyncCounterMap()},
	}

	const benchmarkKey = "key"
	for _, bm := range benchmarks {
		b.Run(bm.name+"_increment", func(b *testing.B) {
			cm := bm.cm
			for b.Loop() {
				cm.Increment(benchmarkKey)
			}
		})

		// increment once to ensure the key exists
		bm.cm.Increment(benchmarkKey)
		b.Run(bm.name+"_get", func(b *testing.B) {
			cm := bm.cm
			for b.Loop() {
				cm.Get(benchmarkKey)
			}
		})
	}
}
