// Package goconcurrentmaps contains benchmarks for Go concurrent maps in the standard library.
package goconcurrentmaps

import "sync"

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
