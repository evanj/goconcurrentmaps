# Go Concurrent Maps Benchmarks

The Go standard library provides a few options for creating a map that is safe to be accessed from multiple threads. This benchmarks a few of them to provide some "default" recommendations. This was ~80% written by Claude.


### Recommendations

* **Default**: use `sync.Mutex`. Most maps are uncontended, which means when a thread goes to access it, the mutex is locked and unlocked very quickly. The benchmark results with 1 thread represent this case. This has the best performance for writes and very good performance for reads, and is also the simplest.
* **Read-heavy (> 2× more reads than writes)**: `sync.Map` . Be careful with allocations on writes.
* **Contended with mixed writes**: `sync.RWMutex`: This is better than `sync.Mutex` for reads, but slightly worse for writes. It is also more complex. I think most maps should start with `sync.Mutex`, and upgrade to `sync.RWMutex` if you observe mutex contention.


### When to use `sync.Map`

* **Iterating while being modified**: If readers iterating over the map might be interleaved with writers, sync.Map is excellent, since neither need to be blocked.
* **Read-heavy maps (> 2× more reads than writes)**: Single key `Load` and iteration is just as fast as using a Mutex, even when using 1 thread. However writes are much slower, and they must allocate new `interface{}` wrappers for both keys and values since they may leak to the heap.
* **Large maps**: Writes scale to multiple threads better with larger numbers of keys.
* **Thread-safe values**: Every write to sync.Map allocates 2 `interface{}` wrappers. If you can make the values in the map thread-safe, this means you can use more fast `Load`


### Implementations

* `MutexCounterMap`: map[string]int protected by sync.Mutex.
* `RWMutexCounterMap`: map[string]int protected by sync.RWMutex.
* `RWMutexAtomicCounterMap`: `map[string]*atomic.Int64` protected by sync.RWMutex.
* `SyncCounterMap`: sync.Map storing string to int.
* `SyncAtomicCounterMap`: sync.Map storing string to `*atomic.Int64`.

I tested the following operations:

* Get: Read a single key.
* Set: Set the value for a key.
* Increment: A read/modify/write operation that must be atomic.
* Sum: Sums all values. This is to simulate iterating over the entire map, but also is its own function to ensure the Go compiler can inline the accesses as much as possible (the benchmark uses a Go `interface` and I wanted to avoid any possible interface or generic function call overhead).


### Detailed Benchmark Results

I ran this using go1.25.5 on two of the "newest" ARM and x86 CPUs in data centers, which is usually where I care about performance. The links are to HTML files containing charts of the results.

* [Google Axion ARM](arm_google_axion_c4a.html): GCP C4A-highcpu-8: 8 cores (no hyperthreading); Arm V9; Neoverse V2; Released 2024
* [Apple M4 Max ARM](arm_apple_m4.html): In a 2024 Macbook Pro (12 performance cores; 4 efficiency cores); Arm V9 (but not Neoverse V2); Released 2024
* [AMD Turin Zen5](x86_amd_zen5_c4d.html): GCP C4d-highcpu-16: 8 cores/16 threads; Released 2025

I also ran it on a really old machine:

* [Intel 1st/2nd gen Xeon Platinum 8000 Cascade Lake](amd64_intel_xeon_m5d.txt): Amazon EC2 m5d.4xlarge 8 cores/16 threads; Released 2019


### Interpreting Parallel Benchmark Results

I used the Go benchmark framework but explicitly create increasing numbers of threads. This means the ns/op count is a bit misleading: it is not the latency of a single operation, but instead is computed from the throughput. However, the inverse is informative: ops/second.


### Test scenarios

* `BenchmarkSingleThread`: Single thread write-only and read-only benchmark. This simulates no contention, and is basically the same as the multi-threaded test with 1 thread.
  - This also includes a non-thread-safe map implementation for comparison.
* `BenchmarkConcurrentSharedKey`: Runs 1 to 8 goroutines that access the same key.
* `BenchmarkConcurrentUniqueKey`: Runs 1 to 8 goroutines that access a unique key per goroutine.
