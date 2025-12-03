# Go Concurrent Maps Benchmarks

The Go standard library provides a few options for creating a concurrent map. This benchmarks a few of them to provide some "default" recommendations.

* sync.Map.
* map protected by sync.Mutex.
* map protected by sync.RWMutex with read-only operations using RLock.
* map protected by sync.RWMutex with thread-safe values, so inserts only protected with RLock.

Test scenarios:

* Single thread write-only (simulates no contention)
* Single thread read-only (simulates no contention)
* Multi-thread read-only independent keys
* Multi-thread read-only one key
* Multi-thread read-write independent keys
* Multi-thread read-write one key

