# Ordpage

Ordpage is an exact ordered set for integer IDs and a drop-in alternative to [`github.com/google/btree`](https://github.com/google/btree) v1.1.3. Instead of comparing keys at every level of a tree, it uses a bitmap for nearby IDs and a prefix directory for widely dispersed IDs. Custom comparators and other key types keep the upstream B-tree.

On an Apple M3, a full insert, lookup, delete, and ordered-scan cycle was **16.27× faster on clustered IDs, 11.49× on multiplicatively spaced IDs, and 7.23× on random 64-bit IDs** than the fastest tested upstream degree. Those are workload medians, not a universal 10× claim. [Timings and raw data](#measured-result) · [Compatibility checks](evidence/verification.md) · [Apache 2.0 license](LICENSE)

## Try it

In a Go 1.24+ module that already uses `github.com/google/btree`:

```sh
go mod edit -replace=github.com/google/btree=github.com/jonbaldie/ordpage@v0.1.0
go mod tidy
go test ./...
```

Keep importing `github.com/google/btree`; only module resolution changes. To switch back, run `go mod edit -dropreplace=github.com/google/btree` and `go mod tidy`. Ordpage is independent of the upstream project.

## Index layout

`NewOrderedG` specializes the built-in signed and unsigned integer types. The first insert into an empty set selects an aligned band of 2²⁰ keys. Signed keys are sign-extended and have their sign bit flipped so unsigned order is the caller's order. The upper eight bits of the band offset select one of 256 page pointers. Each allocated page holds 4,096 membership bits and a 64-bit mask of occupied words. The remaining offset bits select a word and bit. Out-of-band keys start in one ordinary B-tree. Once it holds at least 512 keys and inserts have visited at least four of the 16 high-nibble regions, it promotes to a directory indexed by the top 18 bits. Each prefix stores the two smallest suffixes locally and any further keys in a shared spill B-tree. A bitmap marks occupied slots. Scans visit prefixes in order, merging their local and spilled keys on either side of the band.

In-band point operations do a bounded number of memory accesses regardless of set size. Scans inspect at most 256 page slots, then only occupied words within the requested interval. After promotion, a non-spilling prefix also supports bounded lookup. Spilled keys still need O(log n) operations, and a range with many spilling prefixes may do many B-tree seeks. The band stays fixed until the tree empties. An unrepresentative first insert, widely spaced IDs, very small trees, repeated cloning, or a long-running workload whose IDs shift out of the band can remove the advantage.

`NewG`, explicit freelists, defined types such as `type ID uint64`, floats, strings and the legacy `Item` interface use the original algorithm. True aliases such as `type ID = uint64` use the integer path. `Clone` shares the bitmap directory and pages without copying them. The first write detaches its directory and only the page it touches. Promoted directories share groups until a write detaches one; ordinary and spill trees use upstream copy-on-write. Each allocated prefix group has 16,384 eight-byte slots, so sparse occupancy or clone-heavy writes can cost memory. `Clear(true)` recycles exclusively owned bitmap pages into a bounded, synchronized pool and returns owned overflow nodes to their shared freelist. `Clear(false)` drops the index without walking it. Synchronization rules are unchanged: readers may share a tree; synchronize writes and creation of a clone. After `Clone`, use the two trees independently. Do not use shallow copies as snapshots. Tree values remain comparable, but equality reflects private state, not set contents. Code that relies on the timing of a B-tree root split changing `==` should keep the upstream implementation; bitmap pages do not split like B-tree nodes. The public types keep their original Go package path. The external client test reads a gob value written by the upstream build. This is not binary compatibility with an already compiled program.

## Verification

```sh
go vet ./...
go test -race -count=1 ./...
go test -run='^$' -fuzz=FuzzIndex -fuzztime=10s
python3 check_upstream.py
python3 measure.py > samples.tsv
```

`check_upstream.py` checks that `internal/reference/` matches Google's tagged source and license byte for byte. It runs the upstream tests and examples as an external client, first against the release and then against Ordpage with only a `go.mod` override. Production dispatch lives in `btree.go`, derived from that same source under the Apache 2.0 license. `internal/reference/` is used only by tests and benchmarks. The registry download needs a network connection or a populated module cache. Local differential tests cover all ten specialized types, signed and unsigned extremes, both bounds and scan directions, stop callbacks across partitions, clone isolation and empty-tree copies. `TestBenchmarkAnswers` also checks each benchmark probe against a Go map and every scan item against a separately sorted slice.

## Measured result

Apple M3, macOS/arm64, Go 1.26.3, `-cpu=1`. Times are milliseconds per whole cycle, median [min, max] over seven samples.

| Input | Fastest Google degree | Google | Ordpage | Google / Ordpage |
|---|---:|---:|---:|---:|
| Clustered | 128 | 49.402 [48.578, 50.173] | 3.037 [2.994, 3.156] | **16.27×** |
| Sparse (multiplicative) | 64 | 48.374 [48.171, 50.849] | 4.210 [4.056, 6.729] | **11.49×** |
| Random 64-bit | 64 | 50.007 [48.334, 50.630] | 6.915 [6.751, 7.018] | **7.23×** |

The median exceeds 10× on this machine for both original workloads. Not every round reached 10×: the sparse workload reached it in six of seven. The independently generated random keys did not reach 10× by median. Neither result implies a universal 10× improvement. For example, an exact one-item scan must invoke its callback once: with a callback that waits 20 ms, both implementations took about 21 ms, and even an index with zero overhead cannot finish in 2.1 ms. The [callback-floor measurements](evidence/callback-floor.txt) illustrate that limit; they are not part of the workload scores.

## Benchmark protocol

One cycle constructs a fresh `uint64` set, inserts 131,072 random unique keys, issues 262,144 shuffled membership probes (half hits), deletes 16,384 keys, and scans all 114,688 survivors in ascending order. The timings include construction, allocations, mutation, queries and iteration. Input generation is excluded. Counts and an order-sensitive digest are checked in every timed cycle. Clustered input spans 262,144 consecutive IDs near 2⁴⁰. The original sparse trace maps exactly the same logical IDs across the full 64-bit domain with an invertible multiply. This spreads them more evenly among prefixes than independently sampled keys. The random64 control instead samples distinct keys from a separate seeded PCG stream and preserves the logical operation order. Seeds and order are fixed. These are synthetic workloads, not application traces.

`measure.py` takes seven samples per shape and implementation. Each sample averages three complete cycles in a fresh single-core Go benchmark process. The order of implementations reverses between rounds. The comparison uses the lowest median among ten Google B-tree degrees (2 through 1,024, powers of two). Ordpage uses degree 32 for its overflow trees. Raw measurements are in [evidence/samples.tsv](evidence/samples.tsv). Historical clustered CPU profiles from before the prefix index are [Google, degree 128](evidence/profile-google.txt) and [Ordpage](evidence/profile-ordpage.txt). The profiles are not part of the timed samples.
