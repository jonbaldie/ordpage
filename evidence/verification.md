# Verification record

## Prefix index (included in v0.1.0)

The author ran vet, the full race suite, differential fuzzing (four seconds, 500 executions including the corpus), Go 1.24.0 tests, and the external upstream compatibility check. All passed. New regressions exercise spill promotion and refill, early stops, bounds, late dispersion after cloning, and independent concurrent clone writes. Each timed distribution also passed exact per-key map and sorted-survivor checks. The benchmark protocol ran separately on the final code: 231 samples, ten baseline degrees and three distributions. Both original traces cleared 10×; independently generated random keys did not. The new directory targets dispersed integers, not arbitrary comparators.

Codex found no correctness blocker on the first pass, but rejected a universal 10× claim and pointed out the missed late-promotion transition and missing clone assertions. Both issues received code or test changes. Final Codex review: **PASS+NOTES for shipping the bounded result**, **FAIL for a universal 10× claim**. The reviewer independently recomputed all three ratios. Duplicate inserts after cloning can copy a whole group; stale spill markers can incur extra seeks. The original sparse workload cleared 10× in six of seven rounds, not every round. Pi (`xai/grok-4.7`) independently reviewed benchmark design: **PASS+NOTES**, explicitly limited to these workload shapes and operation mix.

## Earlier clustered-only prototype

The author ran `go vet ./...`, `go test -race -count=1 ./...`, a six-second differential fuzz run (1,532 executions including the cached corpus), and `python3 check_upstream.py` on macOS/arm64 with Go 1.26.3. All passed. Go 1.24.0 also passed the module tests. The upstream client wrote a gob fixture and decoded it after switching to the replacement. The exact workload check covers candidate degree 32 and reference degrees 32, 64 and 256.

Independent review was read-only; the author, not the reviewers, ran the release gates.

- Codex (`gpt-6.2-sol`) flagged broken legacy type conversions, empty-tree copies, changed gob type identity, eager clone behavior, recycling, and the populated map-key reproduction. The author kept Google's public types, added lazy copy-on-write and bounded recycling, maintained the outer length, and added client and race regressions. Final re-review: **PASS+NOTES**. Equal cardinality does not guarantee identical Go struct equality across algorithms. Root-split timing is not an ordered-index result.
- A separate Codex (`gpt-6.2-sol`) review of the shared workload, timing boundary, source of the reference, degree sweep, and negative control: **PASS+NOTES**. The author extended the exact comparison to the winning degrees. Pi (`xai/grok-4.7`) independently reviewed the benchmark design and also returned **PASS+NOTES**, restricted to the specified clustered cycle. These methodology reviews preceded the last count-maintenance change. The author reran all 154 timing samples on the final production code, rather than reusing the earlier results.

The 154 original measurements are preserved in [clustered-prototype.tsv](clustered-prototype.tsv); the current `samples.tsv` and `../README.md` describe the prefix-index version. None of these checks establishes a universal speedup.
