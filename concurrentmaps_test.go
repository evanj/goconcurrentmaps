package goconcurrentmaps

import (
	"fmt"
	"sync"
	"testing"
)

// CounterMap interface that all implementations satisfy
type CounterMap interface {
	Increment(key string)
	Get(key string) (int, bool)
	Set(key string, value int)
}

// unsafeCounterMap is a map of counters with no synchronization. It is NOT thread-safe
// and should only be used for single-threaded benchmarks.
type unsafeCounterMap struct {
	m map[string]int
}

func newUnsafeCounterMap() *unsafeCounterMap {
	return &unsafeCounterMap{
		m: make(map[string]int),
	}
}

func (m *unsafeCounterMap) Increment(key string) {
	m.m[key]++
}

func (m *unsafeCounterMap) Get(key string) (int, bool) {
	val, ok := m.m[key]
	return val, ok
}

func (m *unsafeCounterMap) Set(key string, value int) {
	m.m[key] = value
}

type counterImplementation struct {
	name string
	cm   CounterMap
}

func newCounterImplementations() []counterImplementation {
	return []counterImplementation{
		{"MutexCounterMap", NewMutexCounterMap()},
		{"RWMutexCounterMap", NewRWMutexCounterMap()},
		{"RWMutexAtomicCounterMap", NewRWMutexAtomicCounterMap()},
		{"SyncCounterMap", NewSyncCounterMap()},
	}
}

// TestSingleThreaded tests basic increment and get operations in a single thread
func TestSingleThreaded(t *testing.T) {
	for _, impl := range newCounterImplementations() {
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

// TestSet tests the Set operation
func TestSet(t *testing.T) {
	for _, impl := range newCounterImplementations() {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.cm

			// Test setting a new key
			cm.Set("key1", 42)
			val, ok := cm.Get("key1")
			if !ok {
				t.Errorf("Expected key 'key1' to exist after Set")
			}
			if val != 42 {
				t.Errorf("Expected value 42, got %d", val)
			}

			// Test overwriting an existing key
			cm.Set("key1", 100)
			val, ok = cm.Get("key1")
			if !ok {
				t.Errorf("Expected key 'key1' to exist")
			}
			if val != 100 {
				t.Errorf("Expected value 100 after overwrite, got %d", val)
			}

			// Test setting multiple keys
			cm.Set("key2", 200)
			cm.Set("key3", 300)

			val2, ok2 := cm.Get("key2")
			if !ok2 || val2 != 200 {
				t.Errorf("Expected key2 to be 200, got %d", val2)
			}

			val3, ok3 := cm.Get("key3")
			if !ok3 || val3 != 300 {
				t.Errorf("Expected key3 to be 300, got %d", val3)
			}

			// Test Set after Increment
			cm.Increment("key4")
			cm.Increment("key4")
			cm.Set("key4", 999)
			val4, ok4 := cm.Get("key4")
			if !ok4 || val4 != 999 {
				t.Errorf("Expected key4 to be 999 after Set, got %d", val4)
			}
		})
	}
}

// TestConcurrent tests concurrent operations to detect race conditions
func TestConcurrent(t *testing.T) {
	for _, impl := range newCounterImplementations() {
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
	const benchmarkKey = "key"

	// Include unsafe implementation for single-threaded benchmarks
	implementations := append(
		newCounterImplementations(),
		counterImplementation{"unsafeCounterMap", newUnsafeCounterMap()},
	)

	for _, impl := range implementations {
		b.Run(impl.name+"_increment", func(b *testing.B) {
			cm := impl.cm
			for b.Loop() {
				cm.Increment(benchmarkKey)
			}
		})

		// increment once to ensure the key exists
		impl.cm.Increment(benchmarkKey)
		b.Run(impl.name+"_get", func(b *testing.B) {
			cm := impl.cm
			for b.Loop() {
				cm.Get(benchmarkKey)
			}
		})

		b.Run(impl.name+"_set", func(b *testing.B) {
			cm := impl.cm
			value := 42
			for b.Loop() {
				cm.Set(benchmarkKey, value)
			}
		})
	}
}

// distributeWorkParallel distributes B.N operations across multiple goroutines, with each goroutine
// getting passed an operation count and the unique argument. The work function must execute n
// operations in a loop.
func distributeWorkParallel[T any](b *testing.B, threadArgs []T, work func(n int, arg T)) {
	opsPerThread := b.N / len(threadArgs)
	remainder := b.N % len(threadArgs)

	var wg sync.WaitGroup
	wg.Add(len(threadArgs))

	b.ResetTimer()
	for i, threadArg := range threadArgs {
		ops := opsPerThread
		// Give remainder to first thread
		if i == 0 {
			ops += remainder
		}

		go func() {
			defer wg.Done()
			work(ops, threadArg)
		}()
	}

	wg.Wait()
}

func BenchmarkConcurrentSharedKey(b *testing.B) {
	threadCounts := []int{1, 2, 4, 8}
	const benchmarkKey = "key"

	for _, impl := range newCounterImplementations() {
		for _, numThreads := range threadCounts {
			ignoredThreadArgs := make([]int, numThreads)
			b.Run(fmt.Sprintf("%s_increment_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm

				distributeWorkParallel(b, ignoredThreadArgs, func(n int, _ignored int) {
					for j := 0; j < n; j++ {
						cm.Increment(benchmarkKey)
					}
				})
			})

			// increment once to ensure the key exists
			impl.cm.Increment(benchmarkKey)

			b.Run(fmt.Sprintf("%s_get_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm

				distributeWorkParallel(b, ignoredThreadArgs, func(n int, _ignored int) {
					for j := 0; j < n; j++ {
						cm.Get(benchmarkKey)
					}
				})
			})

			b.Run(fmt.Sprintf("%s_set_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm
				value := 42

				distributeWorkParallel(b, ignoredThreadArgs, func(n int, _ignored int) {
					for j := 0; j < n; j++ {
						cm.Set(benchmarkKey, value)
					}
				})
			})
		}
	}
}

// BenchmarkConcurrentUniqueKeys benchmarks with each goroutine using its own unique key
func BenchmarkConcurrentUniqueKeys(b *testing.B) {
	threadCounts := []int{1, 2, 4, 8}

	for _, impl := range newCounterImplementations() {
		for _, numThreads := range threadCounts {
			threadArgs := make([]string, numThreads)
			for i := range threadArgs {
				threadArgs[i] = fmt.Sprintf("key_%d", i)
				// increment to ensure the key exists
				impl.cm.Increment(threadArgs[i])
			}

			b.Run(fmt.Sprintf("%s_increment_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm

				distributeWorkParallel(b, threadArgs, func(n int, key string) {
					for j := 0; j < n; j++ {
						cm.Increment(key)
					}
				})
			})

			b.Run(fmt.Sprintf("%s_get_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm

				distributeWorkParallel(b, threadArgs, func(n int, key string) {
					for j := 0; j < n; j++ {
						cm.Get(key)
					}
				})
			})

			b.Run(fmt.Sprintf("%s_set_%d_threads", impl.name, numThreads), func(b *testing.B) {
				cm := impl.cm
				value := 42

				distributeWorkParallel(b, threadArgs, func(n int, key string) {
					for j := 0; j < n; j++ {
						cm.Set(key, value)
					}
				})
			})
		}
	}
}
