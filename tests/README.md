# Test boundary

Current tests cover a deterministic machine, the HTTP API, CLI, explicit retry
identities, and concurrent CAS in one process. `go test -race ./...` checks the
development adapter's locking; it does not establish Raft safety.

Add a deterministic transport and injected clock before implementing consensus.
The future harness must be able to drop, duplicate, delay, and reorder messages,
partition specific links, crash a process without graceful shutdown, and restart
it using the same data directory. Seeds and failing event histories must be
replayable. Avoid assertions based on arbitrary real-time sleeps.

Required acceptance scenarios, in implementation order:

1. One vote per term, stale-log candidate rejected, higher-term leader steps down.
2. Term/vote survive restart; incomplete WAL tail follows the documented policy;
   checksum corruption fails visibly; no committed entry is truncated.
3. Conflicting suffixes converge after healing a partition; duplicates are safe.
4. No minority partition acknowledges writes or new reads; old-term entries are
   committed only through the current-term rule; acknowledged writes survive
   leader crash; delayed retries return original outcomes.
5. A lagging follower installs a snapshot and catches up; deduplication survives
   snapshot/restart; deleted/recreated keys reject stale positive CAS versions.
6. Collect invocation/response histories across a real three-process cluster and
   check them against a sequential KV specification, including overlapping reads,
   failed CAS, retries, timeouts with unknown outcomes, and failovers.

These scenarios are a checklist, not skipped tests pretending to be completed.
