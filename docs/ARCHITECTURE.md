# Architecture and correctness boundaries

## Current executable path

`cmd/server` → HTTP validation → `server.Proposer` → `server.Standalone` →
`statemachine.Machine.Apply(localIndex, command)` → JSON response.

The standalone mutex serializes all operations, including reads. The machine
uses deterministic map operations and never consults wall-clock time, randomness,
disk, or the network. It owns values, positive versions, client sessions, and
`lastApplied`. The caller owns scheduling and must supply contiguous indexes.

An invalid command or out-of-order index is a caller error and does not advance
the machine. A valid command advances `lastApplied` even if it produces a missing
key, failed CAS, stale identity, or cached result. Every replica must make the
same decision for the same committed input. Consensus no-op entries will need an
explicit index-advance path when the M4 apply loop is implemented.

This is useful scaffolding for testing a future replicated state machine. It
currently provides no replication or durability. The standalone mutex is not a
distributed lock, and restarting the process resets its indexes and sessions.

## Planned replicated path

```text
client command (including GET)
  → leader checks request / proposes an entry
  → leader durably appends, sends AppendEntries to configured members
  → followers validate prefix and durably append before acknowledging
  → leader applies the current-term majority commit rule
  → committed entries are applied in order
  → the matching state machine result reaches the waiting client
```

This follows the [Raft paper, Figure 2 and section 5](https://raft.github.io/raft.pdf).
The actual implementation is deliberately absent. In particular, counting online
processes is not a replacement for a quorum of matching durable log entries.

## Module contracts

| Module | Owns | Must not own |
| --- | --- | --- |
| `api` | Serializable commands, results, structural validation | Consensus decisions |
| `client` | Context/deadline, wire calls, typed response errors | Hidden retries with new identities |
| `internal/server` | HTTP boundary; temporary standalone proposer | Follower read shortcuts |
| `internal/raft` | Terms, voting, role transitions, log matching, commit/apply scheduling | HTTP or KV business logic |
| `internal/storage` | Atomic durable batches, corruption policy, recovery | Guessing that appended means committed |
| `internal/statemachine` | Ordered deterministic KV execution and deduplication | Timeouts, peer RPCs, disk IO |
| `proto` / transport adapter | Encode and carry peer messages | Vote or commit decisions |

The Raft node currently has immutable configuration and error-returning stubs.
Its constructor does not start a consensus group. RPC types and `.proto` are
contracts only; no listeners or generated gRPC bindings are installed.

## Invariants for subsequent milestones

- **Election:** term never decreases; at most one durable vote per term; a
  candidate's log must satisfy the freshness rule; a higher term forces step-down.
- **Persistence:** recover `currentTerm`, `votedFor`, and the durable log. A success
  reply follows stable storage. Torn tails and checksum corruption need explicit,
  different recovery policies; acknowledged data must not be silently discarded.
- **Replication:** matching index/term prefixes agree; repair only conflicting
  uncommitted suffixes. Never truncate a committed entry.
- **Commit:** count fixed membership. Advance a leader's commit index from quorum
  evidence only when the candidate index belongs to its current term. This also
  commits earlier entries; an older-term entry alone is insufficient.
- **Apply:** ordered, once per log index; return a proposal's result after apply.
  Invalid committed inputs are fatal bugs, not requests to silently skip.
- **Reads:** fresh GETs initially use the same log/commit/apply path. ReadIndex is
  a separate future optimization requiring a current-term leadership barrier.
- **Retries:** identify logical commands by client/request IDs and payload;
  preserve original results. Snapshot sessions together with values and versions.
- **Recovery:** log tail is not `commitIndex`. Restore a valid snapshot and learn
  commit progress through the protocol before replaying an uncommitted suffix.
- **Compaction:** install or write a complete durable snapshot before discarding
  the log prefix needed to reconstruct state.

Client session behavior is based on the discussion of duplicate suppression in
[the Raft dissertation, section 6.3](https://github.com/ongardie/dissertation/blob/master/online.pdf),
with an explicit latest-only cache and stale-ID rejection in this scaffold.

## Initial scope decisions

Use Go's standard library and HTTP/JSON for the runnable client boundary. This
keeps core work independent of code generators. Reserve a protobuf peer contract
without selecting a production transport yet. Membership stays fixed. Values
stay UTF-8 strings. Sessions stay unbounded until expiration semantics are designed.

WAL, snapshots, watches, leases, fencing, dynamic membership, TLS/auth, production
operations, and ReadIndex are separate milestones. Add each capability only with
its failure scenarios and update the README/status flags at the same time.
