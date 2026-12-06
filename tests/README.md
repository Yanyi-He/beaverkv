# Verification evidence and limits

`make check` runs formatting, vet, race tests, binary builds, and the tagged
three-process TLS crash/recovery test. There are no placeholder or skipped Raft
tests counted as completed behavior.

The core suite injects time and dropped links to check election, higher-term
step-down, voting persistence, log freshness, majority loss, conflict repair,
current-term commit, delayed/duplicate AppendEntries, and snapshot catch-up.
Storage tests exercise durable batches, vote/commit regression, committed-prefix
protection, torn tails, header/payload corruption, exclusive locks, and checkpoints.
State-machine tests cover CAS/version ABA, request conflicts/staleness, failed CAS
deduplication, budgets, no-ops, and snapshot restoration. TLS transport tests reject
wrong/missing certificates, mismatched node identity, cluster identity, and tokens.

`go test -race -count=1 -tags=process -run TestProcess -timeout=120s ./tests` builds an
instrumented binary without reusing cached test results and launches three independent TLS members with separate
directories. It kills a follower, triggers checkpoint transfer, kills a leader
amid concurrent operations, loses the majority, restarts all members, and performs
a backup/new-cluster restore. A six-operation register history is checked against
an independent sequential model respecting invocation/response order.

That bounded checker covers overlapping successful operations whose transient
failures were resolved by identical-ID retries. It is not a general checker for
arbitrary failed/unknown histories, and it does not prove full linearizability.

`scripts/docker_smoke.py` separately verifies the real container UID/volume path,
CAS, abrupt leader termination, and volume recovery. `visualizer/test.mjs` verifies
the live operations UI against a disposable TLS cluster.

Fuzz targets run seed cases during ordinary Go tests. Run timed campaigns explicitly:

```sh
go test ./internal/storage -run '^$' -fuzz FuzzWALRecovery -fuzztime 10s
go test ./internal/statemachine -run '^$' -fuzz FuzzDeterministicSnapshotReplay -fuzztime 10s
```

Long randomized message histories, power-cut/storage fault injection on target
hardware, multi-day soak, exhaustive invariants, capacity/latency measurements,
and independent protocol review remain [production gates](../docs/PRODUCTION.md).
