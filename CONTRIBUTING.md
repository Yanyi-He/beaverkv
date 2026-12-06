# Contributing

BeaverKV has a hand-written fixed-membership Raft core. Work in small, reviewable
changes with explicit invariants and failure evidence. Do not substitute local
reads for consensus or count online members as log replication evidence.

```sh
make fmt
make check
make bench # optional; local state machine measurements only
```

For a correctness change, describe the invariant, include a failing scenario,
and explain why the fix preserves the relevant Raft rules. Keep failed event
histories replayable. Never infer commit from a timer or an online-node count.
For a new dependency, explain why the standard library is insufficient.

Use a branch and a pull request for subsequent work. The CI workflow checks
formatting, vet, race tests, real-process crash/recovery, builds, container volume
recovery, browser behavior, fuzz smoke campaigns, and known vulnerabilities.

Protocol baseline: [Raft paper, Figure 2 and sections 5–7](https://raft.github.io/raft.pdf).
