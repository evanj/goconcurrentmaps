# Go Concurrent Maps Benchmarks

The Go standard library provides a few options for creating a concurrent map. This benchmarks a few of them to provide some "default" recommendations.

* `MutexCounterMap`: map[string]int protected by sync.Mutex.
* `RWMutexCounterMap`: map[string]int protected by sync.RWMutex.
* `RWMutexAtomicCounterMap`: map[string]*atomic.Int64 protected by sync.RWMutex.
* `SyncCounterMap`: sync.Map storing string to int.

### Interpreting Parallel Benchmark Results

We use the Go benchmark framework but explicitly create increasing numbers of threads. This means the ns/op count is a bit misleading: it is not the latency of a single operation, but instead is computed from the throughput. However, the inverse is informative: ops/second.



Test scenarios:

* Single thread write-only (simulates no contention)
* Single thread read-only (simulates no contention)
* Multi-thread read-only independent keys
* Multi-thread read-only one key
* Multi-thread read-write independent keys
* Multi-thread read-write one key
