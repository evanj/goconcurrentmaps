// Package goconcurrentmaps contains benchmarks for Go concurrent maps in the standard library.
package goconcurrentmaps

import (
	"sync"
	"sync/atomic"
)

// MutexCounterMap is a map of counters protected by a sync.Mutex.
type MutexCounterMap struct {
	mu sync.Mutex
	m  map[string]int
}

func NewMutexCounterMap() *MutexCounterMap {
	return &MutexCounterMap{
		mu: sync.Mutex{},
		m:  make(map[string]int),
	}
}

func (m *MutexCounterMap) Increment(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[key]++
}

func (m *MutexCounterMap) Get(key string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	val, ok := m.m[key]
	return val, ok
}

func (m *MutexCounterMap) Set(key string, value int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[key] = value
}

func (m *MutexCounterMap) Sum() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	sum := 0
	for _, v := range m.m {
		sum += v
	}
	return sum
}

// RWMutexCounterMap is a map of counters protected by a sync.RWMutex. This means Get uses RLock
// so in theory it can scale with multiple readers.
type RWMutexCounterMap struct {
	mu sync.RWMutex
	m  map[string]int
}

func NewRWMutexCounterMap() *RWMutexCounterMap {
	return &RWMutexCounterMap{
		mu: sync.RWMutex{},
		m:  make(map[string]int),
	}
}

func (m *RWMutexCounterMap) Increment(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[key]++
}

func (m *RWMutexCounterMap) Get(key string) (int, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	val, ok := m.m[key]
	return val, ok
}

func (m *RWMutexCounterMap) Set(key string, value int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[key] = value
}

func (m *RWMutexCounterMap) Sum() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sum := 0
	for _, v := range m.m {
		sum += v
	}
	return sum
}

// RWMutexAtomicCounterMap is a map of atomic integers counters protected by a sync.RWMutex. This
// only new inserts need to use a write lock, so in theory it can scale with readers and writers.
type RWMutexAtomicCounterMap struct {
	mu sync.RWMutex
	m  map[string]*atomic.Int64
}

func NewRWMutexAtomicCounterMap() *RWMutexAtomicCounterMap {
	return &RWMutexAtomicCounterMap{
		mu: sync.RWMutex{},
		m:  make(map[string]*atomic.Int64),
	}
}

// getOrCreateAtomic returns the atomic value for the key, creating it if necessary.
// This method handles the double-check locking pattern for safe concurrent access.
func (m *RWMutexAtomicCounterMap) getOrCreateAtomic(key string) *atomic.Int64 {
	m.mu.RLock()
	val := m.m[key]
	m.mu.RUnlock()

	if val == nil {
		// key did not exist: attempt to allocate one
		newVal := &atomic.Int64{}
		m.mu.Lock()
		// exclusive lock: ensure we won the race to insert
		val = m.m[key]
		if val == nil {
			// still does not exist: insert it
			m.m[key] = newVal
			val = newVal
		}
		m.mu.Unlock()
	}

	return val
}

func (m *RWMutexAtomicCounterMap) Increment(key string) {
	val := m.getOrCreateAtomic(key)
	val.Add(1)
}

func (m *RWMutexAtomicCounterMap) Get(key string) (int, bool) {
	m.mu.RLock()
	val := m.m[key]
	m.mu.RUnlock()

	if val == nil {
		return 0, false
	}
	return int(val.Load()), true
}

func (m *RWMutexAtomicCounterMap) Set(key string, value int) {
	val := m.getOrCreateAtomic(key)
	val.Store(int64(value))
}

func (m *RWMutexAtomicCounterMap) Sum() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sum := 0
	for _, v := range m.m {
		sum += int(v.Load())
	}
	return sum
}

// SyncCounterMap is a map of counters using [sync.Map]. This means it should scare with multiple
// readers and writers.
type SyncCounterMap struct {
	m sync.Map
}

func NewSyncCounterMap() *SyncCounterMap {
	return &SyncCounterMap{}
}

func (m *SyncCounterMap) Increment(key string) {
	// load first: Load does not allocate an interface{} wrappers because it does not leak
	// so this avoids an allocation if the key exists
	oldVal, ok := m.m.Load(key)
	if !ok {
		// it does not exist: attempt to store 1
		var loaded bool
		oldVal, loaded = m.m.LoadOrStore(key, 1)
		if !loaded {
			// Key didn't exist, successfully stored 1
			return
		}
	}

	// key must exist: increment it with CAS
	for {
		oldValInt := oldVal.(int)
		newValInt := oldValInt + 1
		if m.m.CompareAndSwap(key, oldVal, newValInt) {
			// Successfully incremented
			return
		}

		// CAS failed due to concurrent modification, retry
		oldVal, ok = m.m.Load(key)
		if !ok {
			panic("bug: key deleted while incementing")
		}
	}
}

func (m *SyncCounterMap) Get(key string) (int, bool) {
	val, ok := m.m.Load(key)
	if !ok {
		return 0, false
	}
	return val.(int), true
}

func (m *SyncCounterMap) Set(key string, value int) {
	m.m.Store(key, value)
}

func (m *SyncCounterMap) Sum() int {
	sum := 0
	m.m.Range(func(key, value interface{}) bool {
		sum += value.(int)
		return true
	})
	return sum
}

// SyncAtomicCounterMap is a map of atomic counters using [sync.Map], where each value is a
// [*atomic.Int64]. This avoids one allocation for Increment since we can use an atomic increment.
type SyncAtomicCounterMap struct {
	m sync.Map
}

func NewSyncAtomicCounterMap() *SyncAtomicCounterMap {
	return &SyncAtomicCounterMap{}
}

// getOrCreateAtomic returns the atomic value for the key, creating it if necessary.
// This method uses LoadOrStore to safely get or create the atomic value.
func (m *SyncAtomicCounterMap) getOrCreateAtomic(key string) *atomic.Int64 {
	val, ok := m.m.Load(key)
	if !ok {
		// Key doesn't exist: create new atomic value
		newVal := &atomic.Int64{}
		actual, loaded := m.m.LoadOrStore(key, newVal)
		if !loaded {
			// Successfully stored the new value
			return newVal
		}
		// Another goroutine created it first, use that value
		val = actual
	}

	return val.(*atomic.Int64)
}

func (m *SyncAtomicCounterMap) Increment(key string) {
	val := m.getOrCreateAtomic(key)
	val.Add(1)
}

func (m *SyncAtomicCounterMap) Get(key string) (int, bool) {
	val, ok := m.m.Load(key)
	if !ok {
		return 0, false
	}
	return int(val.(*atomic.Int64).Load()), true
}

func (m *SyncAtomicCounterMap) Set(key string, value int) {
	val := m.getOrCreateAtomic(key)
	val.Store(int64(value))
}

func (m *SyncAtomicCounterMap) Sum() int {
	sum := 0
	m.m.Range(func(key, value interface{}) bool {
		sum += int(value.(*atomic.Int64).Load())
		return true
	})
	return sum
}
