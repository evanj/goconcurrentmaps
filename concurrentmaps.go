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
	// TODO: this is a bug: make sure the tests find it
	val, ok := m.m.Load(key)
	valInt := 0
	if ok {
		valInt = val.(int) + 1
	}
	valInt++
	m.m.Store(key, valInt)
}

func (m *SyncCounterMap) Get(key string) (int, bool) {
	val, ok := m.m.Load(key)
	if !ok {
		return 0, false
	}
	return val.(int), true
}
