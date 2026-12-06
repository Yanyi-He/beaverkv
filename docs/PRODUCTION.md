# Production readiness

This release implements a deployable fixed-membership service and exercises its
critical paths. It has not accumulated the independent review and operating
evidence of etcd, Consul, or another established coordination database. The terms
below describe the actual release boundary, not a certification.

## Evidence supplied by the repository

- Real three-process TLS/mTLS execution with separate directories and fsynced WALs.
- Election, durable voting, freshness checks, quorum loss, current-term commit,
  conflicting suffix repair, duplicate/delayed messages, and snapshot catch-up tests.
- SIGKILL during concurrent operations, leader failover, minority-read rejection,
  all-member restart, and backup/restore to a distinct cluster identity.
- A bounded independent sequential-model check for completed concurrent histories.
- Storage corruption/torn-tail/locking/checkpoint tests and timed fuzz targets.
- Certificate/sender/cluster/token rejection tests, context deadlines, bounded
  admission, no arbitrary credential-bearing redirects, and vulnerability scanning.
- Nonroot three-container volume recovery and real-data browser state tests.

## Gates before critical production use

1. An independent Raft/storage review covering every Figure 2 rule, crash boundary,
   RPC reordering, lost replies, snapshots, and commit/result waiter interaction.
2. Long deterministic fault schedules and randomized multi-process campaigns with
   replayable histories; a general linearizability checker covering failed and
   unknown outcomes, not only the bounded completed histories in this suite.
3. Power-cut/partial-write/disk-full/rename/fsync fault injection on the actual
   filesystem and devices, including crashes inside checkpoint replacement.
4. Multi-day soak under intended payload sizes, client/session cardinality, disk
   latency, packet loss, partitions, process pauses, and restart frequency.
5. Capacity and p50/p95/p99 latency measurements on the target topology, including
   saturation, snapshot pauses, and degraded-majority operation. Define SLOs and
   resource headroom from these measurements, not a local map microbenchmark.
6. Operational backup/restore drills, restricted network design, secrets/PKI
   ownership, expiry monitoring, rotation procedures, alerts, and on-call runbooks.
7. Application-level validation of fallback behavior and the permitted consistency
   of cached configuration. Fence external side effects separately if coordinating jobs.

## Current constraints

- Only crash/recovery and non-Byzantine members are modeled. Compromised peers or
  storage devices violating fsync are outside the safety assumptions.
- Membership is fixed; no rolling add/remove or joint consensus exists. Do not
  edit voting IDs or start duplicate copies of a member to expand the cluster.
- The machine is an in-memory map with durable log/snapshot reconstruction, not
  an arbitrarily large on-disk database. Default logical state is 16 MiB.
- Session cardinality is bounded (default 10,000); no silent eviction or expiry
  occurs. A bounded pool of long-lived identities is required. An application with
  unlimited short-lived clients needs a separate registration/expiry protocol first.
- Whole-message snapshots, synchronous apply/fsync, and serialized transitions
  trade throughput and pause latency for a small auditable implementation.
- No pre-vote, ReadIndex, lease/fencing, watch, multi-key transaction, RBAC, audit
  trail, at-rest encryption, or live token/certificate reload is provided.
- A client token grants the whole authenticated API, including backups. The web
  page is read-only by behavior, not a separate least-privilege token scope.
- Linux/macOS local filesystems are supported. Windows and shared/network data
  directories are not supported by this persistence implementation.

Use the service first for noncritical control-plane experiments. Keep sensitive
identity and transactional application data in a mature database until these
gates and the application's own requirements have been met.
