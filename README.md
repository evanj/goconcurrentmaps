# Go Concurrent Maps Benchmarks

The Go standard library provides a few options for creating a map that is safe to be accessed from multiple threads. This benchmarks a few of them to provide some "default" recommendations. This was ~80% written by Claude.


### Recommendations

Most maps are uncontended, which means the benchmark results with 1 thread are actually the most important to consider. Multi-thread scalability is important for a few hot maps, but not the common case.

* **Default**: use `sync.Mutex`. . This has the best performance for writes and very good performance for reads, and is also the simplest.
* **Read-heavy (> 3× more reads than writes)**: `sync.Map` is very efficient for reads (~1.3× faster than a Mutex). However, it allocates for writes, so writes are about ~2.6× slower.
* **Contended with mixed writes**: `sync.RWMutex`: This is better than `sync.Mutex` for reads, but slightly worse for writes. It is also more complex. I think most maps should start with `sync.Mutex`, and upgrade to `sync.RWMutex` if you observe mutex contention.


### When to use `sync.Map`

* **Hot usage across threads**: If multiple threads are accessing the map at the same time, sync.Map has excellent multi-thread scalability. However: most maps are not this hot.
* **Iterating while being modified**: If readers iterating over the map might be interleaved with writers, sync.Map is excellent, since neither need to be blocked.
* **Read-heavy maps (> 2× more reads than writes)**: Single key `Load` and iteration can be faster than using a Mutex, even when using 1 thread. However writes are much slower, since they must allocate new `interface{}` wrappers for both keys and values.
* **Medium sized maps** (e.g. < 100k values): Operations slow down with more keys, so large uncontended maps can be faster with a Mutex.
* **Thread-safe values**: Every Store allocates 2 `interface{}` wrappers. If you can make the values in the map thread-safe, this means you can use `Load`, which does not need to allocate on the heap, then modify the pointed to value itself, which can be much faster.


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

* [Intel 1st/2nd gen Xeon Platinum 8000 Cascade Lake](amd64_intel_xeon_m5d.html): Amazon EC2 m5d.4xlarge 8 cores/16 threads; Released 2019


### Interpreting Parallel Benchmark Results

I used the Go benchmark framework but explicitly create increasing numbers of threads. This means the ns/op count is a bit misleading: it is not the latency of a single operation, but instead is computed from the throughput. However, the inverse is informative: ops/second. This is what is plotted in the HTML charts.
