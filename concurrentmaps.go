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

// SyncCounterMap is a map of counters using [sync.Map]. This means it should scare with multiple
// readers and writers.
type SyncCounterMap struct {
	m sync.Map
}

func NewSyncCounterMap() *SyncCounterMap {
	return &SyncCounterMap{}
}

func (m *SyncCounterMap) Increment(key string) {
	for {
		oldVal, loaded := m.m.LoadOrStore(key, 1)
		if !loaded {
			// Key didn't exist, successfully stored 1
			return
		}
		// Key exists, atomically increment it
		oldInt := oldVal.(int)
		newInt := oldInt + 1
		if m.m.CompareAndSwap(key, oldVal, newInt) {
			// Successfully incremented
			return
		}
		// CAS failed due to concurrent modification, retry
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
