package goconcurrentmaps

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
)

var keyCounts = []int{10, 100, 1000, 10000}

// benchmarkThreadCounts is the number of threads in the concurrent benchmarks.
var benchmarkThreadCounts = []int{1, 2, 4, 8}

// CounterMap interface that all implementations satisfy
type CounterMap interface {
	Increment(key string)
	Get(key string) (int, bool)
	Set(key string, value int)
	Sum() int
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

func (m *unsafeCounterMap) Sum() int {
	sum := 0
	for _, v := range m.m {
		sum += v
	}
	return sum
}

type counterImplementation struct {
	name        string
	constructor func() CounterMap
}

// newCounterImplementations returns all thread-safe map implementations.
func newCounterImplementations() []counterImplementation {
	return []counterImplementation{
		{"MutexCounterMap", func() CounterMap { return NewMutexCounterMap() }},
		{"RWMutexCounterMap", func() CounterMap { return NewRWMutexCounterMap() }},
		{"RWMutexAtomicCounterMap", func() CounterMap { return NewRWMutexAtomicCounterMap() }},
		{"SyncCounterMap", func() CounterMap { return NewSyncCounterMap() }},
		{"SyncAtomicCounterMap", func() CounterMap { return NewSyncAtomicCounterMap() }},
	}
}

// newSingleThreadedCounterImplementations returns all map implementations plus the unsafe single
// threaded implementation.
func newSingleThreadedCounterImplementations() []counterImplementation {
	implementations := newCounterImplementations()
	implementations = append(implementations, counterImplementation{"unsafeCounterMap", func() CounterMap { return newUnsafeCounterMap() }})
	return implementations
}

// TestSingleThreaded tests basic increment and get operations in a single thread
func TestSingleThreaded(t *testing.T) {
	for _, impl := range newSingleThreadedCounterImplementations() {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.constructor()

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
	for _, impl := range newSingleThreadedCounterImplementations() {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.constructor()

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

// TestSum tests the Sum operation
func TestSum(t *testing.T) {
	for _, impl := range newSingleThreadedCounterImplementations() {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.constructor()

			// Test sum on empty map (for fresh maps, not SyncCounterMap_1000)
			sum := cm.Sum()
			if sum != 0 {
				t.Errorf("Expected sum 0 for empty map, got %d", sum)
			}

			// Test sum with single key
			cm.Set("key1", 10)
			sum = cm.Sum()
			expectedSum := 10
			if sum != expectedSum {
				t.Errorf("Expected sum %d after setting one key, got %d", expectedSum, sum)
			}

			// Test sum with multiple keys
			cm.Set("key2", 20)
			cm.Set("key3", 30)
			sum = cm.Sum()
			expectedSum = 60
			if sum != expectedSum {
				t.Errorf("Expected sum %d after setting three keys, got %d", expectedSum, sum)
			}

			// Test sum after increments
			cm.Increment("key4")
			cm.Increment("key4")
			cm.Increment("key4")
			sum = cm.Sum()
			expectedSum = 63
			if sum != expectedSum {
				t.Errorf("Expected sum %d after increments, got %d", expectedSum, sum)
			}

			// Test sum with negative values
			cm.Set("key5", -10)
			sum = cm.Sum()
			expectedSum = 53
			if sum != expectedSum {
				t.Errorf("Expected sum %d with negative value, got %d", expectedSum, sum)
			}

			// Test sum with zero values
			cm.Set("key6", 0)
			sum = cm.Sum()
			if sum != expectedSum {
				t.Errorf("Expected sum %d after adding zero, got %d", expectedSum, sum)
			}
		})
	}
}

// TestConcurrent tests concurrent operations to detect race conditions
func TestConcurrent(t *testing.T) {
	for _, impl := range newCounterImplementations() {
		t.Run(impl.name, func(t *testing.T) {
			cm := impl.constructor()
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

type benchmarkKeyGenerator struct {
	rng  *rand.Rand
	keys []string
}

func newBenchmarkKeyGenerator(numKeys int) *benchmarkKeyGenerator {
	keys := make([]string, 0, numKeys)
	for i := 0; i < numKeys; i++ {
		keys = append(keys, fmt.Sprintf("key_%d", i))
	}

	return &benchmarkKeyGenerator{
		rng:  rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		keys: keys,
	}
}

func (g *benchmarkKeyGenerator) RandomKey() string {
	return g.keys[g.rng.IntN(len(g.keys))]
}

// Fill pre-populates the CounterMap with all keys in the generator, each set to value 1.
func (g *benchmarkKeyGenerator) Fill(cm CounterMap) {
	for _, key := range g.keys {
		cm.Set(key, 1)
	}
}

func BenchmarkSingleThread(b *testing.B) {
	const benchmarkValue = 42

	for _, impl := range newSingleThreadedCounterImplementations() {
		for _, keyCount := range keyCounts {
			keyGenerator := newBenchmarkKeyGenerator(keyCount)
			cm := impl.constructor()
			keyGenerator.Fill(cm)

			// Increment benchmark
			b.Run(fmt.Sprintf("%s_%d_keys_increment", impl.name, keyCount), func(b *testing.B) {
				for b.Loop() {
					key := keyGenerator.RandomKey()
					cm.Increment(key)
				}
			})

			// Get benchmark
			b.Run(fmt.Sprintf("%s_%d_keys_get", impl.name, keyCount), func(b *testing.B) {
				for b.Loop() {
					key := keyGenerator.RandomKey()
					cm.Get(key)
				}
			})

			// Set benchmark
			b.Run(fmt.Sprintf("%s_%d_keys_set", impl.name, keyCount), func(b *testing.B) {
				for b.Loop() {
					key := keyGenerator.RandomKey()
					cm.Set(key, benchmarkValue)
				}
			})

			// Sum benchmark
			b.Run(fmt.Sprintf("%s_%d_keys_sum", impl.name, keyCount), func(b *testing.B) {
				for b.Loop() {
					cm.Sum()
				}
			})
		}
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

// BenchmarkConcurrent has multiple goroutines each generating random keys.
func BenchmarkConcurrent(b *testing.B) {
	const benchmarkValue = 42

	for _, impl := range newCounterImplementations() {
		for _, keyCount := range keyCounts {
			for _, numThreads := range benchmarkThreadCounts {
				// Create a key generator for each thread
				keyGenerators := make([]*benchmarkKeyGenerator, numThreads)
				for i := range keyGenerators {
					keyGenerators[i] = newBenchmarkKeyGenerator(keyCount)
				}

				b.Run(fmt.Sprintf("%s_%d_keys_increment_%d_threads", impl.name, keyCount, numThreads), func(b *testing.B) {
					cm := impl.constructor()
					// Pre-fill map with keys using first generator
					keyGenerators[0].Fill(cm)

					distributeWorkParallel(b, keyGenerators, func(n int, kg *benchmarkKeyGenerator) {
						for j := 0; j < n; j++ {
							cm.Increment(kg.RandomKey())
						}
					})
				})

				b.Run(fmt.Sprintf("%s_%d_keys_get_%d_threads", impl.name, keyCount, numThreads), func(b *testing.B) {
					cm := impl.constructor()
					// Pre-fill map with keys
					keyGenerators[0].Fill(cm)

					distributeWorkParallel(b, keyGenerators, func(n int, kg *benchmarkKeyGenerator) {
						for j := 0; j < n; j++ {
							cm.Get(kg.RandomKey())
						}
					})
				})

				b.Run(fmt.Sprintf("%s_%d_keys_set_%d_threads", impl.name, keyCount, numThreads), func(b *testing.B) {
					cm := impl.constructor()
					// Pre-fill map with keys
					keyGenerators[0].Fill(cm)

					distributeWorkParallel(b, keyGenerators, func(n int, kg *benchmarkKeyGenerator) {
						for j := 0; j < n; j++ {
							cm.Set(kg.RandomKey(), benchmarkValue)
						}
					})
				})

				b.Run(fmt.Sprintf("%s_%d_keys_sum_%d_threads", impl.name, keyCount, numThreads), func(b *testing.B) {
					cm := impl.constructor()
					// Pre-fill map with keys
					keyGenerators[0].Fill(cm)

					// For sum, we don't need the generators, just thread IDs
					ignoredThreadArgs := make([]int, numThreads)
					distributeWorkParallel(b, ignoredThreadArgs, func(n int, _ignored int) {
						for j := 0; j < n; j++ {
							cm.Sum()
						}
					})
				})
			}
		}
	}
}
