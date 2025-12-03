# Go Concurrent Maps Benchmarks

The Go standard library provides a few options for creating a concurrent map. This benchmarks a few of them to provide some "default" recommendations.

* `MutexCounterMap`: map[string]int protected by sync.Mutex.
* `RWMutexCounterMap`: map[string]int protected by sync.RWMutex.
* `RWMutexAtomicCounterMap`: map[string]*atomic.Int64 protected by sync.RWMutex.
* `SyncCounterMap`: sync.Map storing string to int.

### Benchmark Results

I ran this using go1.25.5 on two of the "newest" ARM and x86 CPUs in data centers, which is usually where I care about performance:

* [Google Axion ARM](arm_google_axion_c4a.html): GCP C4A-highcpu-8: 8 cores (no hyperthreading); Arm V9; Neoverse V2
* [AMD Turin Zen5](x86_amd_zen5_c4d.html): GCP C4d-highcpu-16: 8 cores/16 threads

The files in this repository contain the results:

* 


### Interpreting Parallel Benchmark Results

We use the Go benchmark framework but explicitly create increasing numbers of threads. This means the ns/op count is a bit misleading: it is not the latency of a single operation, but instead is computed from the throughput. However, the inverse is informative: ops/second.


### Test scenarios

* `BenchmarkSingleThread`: Single thread write-only and read-only benchmark. This simulates no contention, and is basically the same as the multi-threaded test with 1 thread.
* `BenchmarkConcurrentSharedKey`: Runs 1 to 8 goroutines that access the same key.
* `BenchmarkConcurrentUniqueKey`: Runs 1 to 8 goroutines that access a unique key per goroutine.
