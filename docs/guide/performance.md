# Performance and I/O

OpenSync streams media by default and keeps a bounded audio working set in memory. Persistent analysis caching is an explicit choice. Long recordings are divided into fingerprint work blocks so CPU work can be distributed across cores.

Storage scheduling and CPU scheduling address different bottlenecks. Concurrent reads can reduce throughput on a mechanical disk, while separate drives can operate independently. SSDs may benefit from concurrency. The best policy depends on measured throughput, source format, and workload.

## Choosing fingerprint readers

Use **Measure and adapt** for mixed media. During uncached fingerprinting, the automatic probe measures useful decoded audio per second. A long first file gives it a two-second single-reader baseline. It then tries two readers. If their combined rate over a 20-second comparison falls below 95% of the baseline, the scheduler admits one reader at a time as current files finish. Short jobs can finish before a comparison is possible.

**One reader** can help on an external drive shared with an editor. **Up to two readers** permits concurrent work where available. Physical disk scheduling still applies. Multiple partitions on a single detected HDD share the same source-read limit. Separate HDDs can work independently. CPU workers analyze buffered data while new audio arrives.

For performance investigations, record stage times, decoder starts, bytes read, memory use, storage type, cache state, candidate coverage, and final timing results. Optimizations should preserve the evidence and output expected by callers.

An experimental Windows shared-library FFmpeg audio backend is under development. It is build-tagged and opt-in. Its initial small-file parity and decoder timing results do not establish large-project speed or default-release readiness. The Windows package uses the normal executable-based FFmpeg path for compressed media operations.

See [Benchmarks](../BENCHMARKS.md) and [Native Go migration](../NATIVE-GO-MIGRATION.md).
