# Architecture

## Request and commit path

```text
Go SDK / CLI
  → authenticated HTTP command
  → leader validates, bounds admission, and fsyncs a new entry
  → one replication worker per peer sends AppendEntries
  → followers check the prefix and fsync before acknowledging
  → leader commits a majority-replicated index from its current term
  → durable commit boundary is saved, then entries are applied in order
  → the original deterministic result is returned to the caller
```

GET follows the same path. A new leader first appends a current-term no-op.
Follower APIs return a typed `not_leader` result with a routing hint. The SDK
uses that hint only when it matches a configured origin. It never forwards
credentials to an arbitrary URL or follows HTTP redirects.

## Ownership and concurrency

`raft.Node.mu` serializes protocol transitions, storage writes, and application.
Network IO runs outside the lock. Per-peer replication workers bound outstanding
AppendEntries to one per member. Election RPCs are deadline-bound; replies are
ignored when their campaign/term is stale. Higher-term replies force a durable
step-down. Check-quorum steps down a leader that has lost recent majority contact.

The deliberately simple synchronous apply path favors auditable ordering over
throughput. Large snapshot serialization or a slow fsync can delay protocol work;
timeouts must account for disk and network latency. There is no pre-vote, group
commit, pipelined replication, or ReadIndex optimization in this release.

## Durable storage

Each process exclusively locks one data directory. `identity.json` binds that
directory to its node ID and the hash of cluster ID, voting member IDs, protocol
version, and deterministic state-machine limits. Changing those in place fails
startup. Addresses and timing parameters are operational configuration; they
do not change voting membership.

The `wal` file starts with `BKVWAL02`. A frame contains a 32-bit payload length,
payload CRC32C, header CRC32C, and a JSON batch of HardState and a log suffix.
HardState persists term, vote, and commitIndex. A successful Save includes fsync.
Log replacement must retain committed entries, and recovered commitIndex cannot
exceed the validated durable log. Recovery never equates log tail with commit.

An incomplete final header/payload is truncated to the last complete frame and
fsynced. A complete bad header, checksum, or invalid state fails startup. Header
checksums prevent a corrupt length field from masquerading as a partial tail.
This assumes a local filesystem honoring fsync and atomic same-directory rename;
filesystem/device data loss and Byzantine disk behavior are outside the model.

Storage errors poison the writer and stop the node. The process supervisor exits
on the reported fatal error; it does not continue serving acknowledgements from
memory after losing durability.

## Snapshots

After the configured committed-index threshold, the node serializes values,
versions, latest client request digests/results, and lastApplied. A temporary
checkpoint contains that snapshot plus the retained uncommitted suffix. It is
fsynced, atomically renamed, and followed by directory fsync before the old WAL
is closed. The old and new files each describe a recoverable state.

A lagging follower receives InstallSnapshot over authenticated peer RPC. It
validates the state and metadata before durable installation, retains a compatible
suffix only when the boundary term matches, and restores the machine atomically.
An older snapshot cannot roll back an already committed state. Snapshot payloads
are bounded; transfer is whole-message, not chunked.

## Deterministic KV and sessions

The state machine has no clock, randomness, IO, or internal concurrency. Apply
requires contiguous indexes. No-ops advance indexes explicitly. Successful writes
use their apply index as a global positive version; delete/recreate cannot reuse
an earlier positive version.

Sessions retain a SHA-256 digest of the latest full command and its result. Equal
identity/payload returns that result, lower IDs are stale, and altered latest
payload conflicts. Failed CAS and reads are cached too. Snapshot/recovery preserve
these semantics. One client may have one logical request in flight.

A logical byte budget and session-count limit bound replicated state admission.
An unregistered client rejected at admission receives no session and causes no KV
side effect; it may retry after capacity is available. An admitted command that
would exceed the state budget is rolled back and its rejection is cached when
reserved capacity permits. Limits are deterministic and bound into cluster identity.
They are logical accounting, not an exact Go heap limit.

## Security and observations

Client and peer listeners are separate. Secure mode requires TLS 1.3, a CA,
node-specific certificate/key, and distinct owner-only client/peer token files.
Peer mTLS CommonName must match `beaverkv-node-<sender-id>`; membership, sender
fields, and cluster fingerprint are checked before protocol mutation. HTTP
insecure development mode must be selected explicitly in configuration.

`/healthz` reports process capability/health. `/readyz` reports leader readiness
from a current-term commit and recent majority contact. Neither replaces the
proposal path for a linearizable read. `/v1/cluster` samples peers through the
authenticated RPC transport and may legitimately contain mixed-time observations.
The browser renders those observations, failures, and stale data honestly.

## Scope

The failure model is crash/recovery and unreliable networks with authenticated,
non-Byzantine members. Fixed membership, UTF-8 string values, bounded long-lived
clients, and control-plane workloads are intentional constraints. See
[production gates](PRODUCTION.md) for what the current tests do not establish.
