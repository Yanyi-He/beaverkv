# Contributing

BeaverKV is a learning project with a hand-written Raft implementation planned.
The initial version intentionally supplies a working KV boundary and contracts
without implementing consensus. Please work one roadmap milestone at a time.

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
formatting, vet, race tests, binary builds, and the Docker development image.

Protocol baseline: [Raft paper, Figure 2 and sections 5–7](https://raft.github.io/raft.pdf).
