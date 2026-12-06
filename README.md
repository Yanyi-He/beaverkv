# BeaverKV

[![CI](https://github.com/Yanyi-He/beaverkv/actions/workflows/ci.yml/badge.svg)](https://github.com/Yanyi-He/beaverkv/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8)](https://go.dev/)
[![MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A fixed-membership Raft key-value service for configuration and control-plane
coordination. The consensus core is written in Go without an existing Raft library.

**v0.2 is a deployment candidate, not a production-proven database.** It now runs
real independent members with durable state, majority replication, logged reads,
snapshots, authenticated transport, and crash/recovery tests. Independent review,
extended fault campaigns, capacity testing, and an operating history remain
release gates; see [production readiness](docs/PRODUCTION.md).

## Implemented

| Capability | Behavior |
| --- | --- |
| KV | Put / Get / Delete / versioned CompareAndSwap |
| Election | Randomized timeout, durable voting, log freshness, higher-term step-down, check-quorum |
| Replication | Prefix matching, conflict repair, per-peer nextIndex / matchIndex, bounded batches |
| Commit / reads | Current-term majority rule; all fresh GETs pass through commit and ordered apply |
| Persistence | fsynced CRC32C WAL, checksummed frame headers, exclusive directory lock, identity binding |
| Recovery | Durable commit boundary, torn-tail repair, visible checksum failure, snapshot restoration |
| Snapshots | Atomic checkpoint/compaction, InstallSnapshot, retained suffix, versions and retry sessions |
| Client | Configured-endpoint failover with identical request identity; typed errors and deadlines |
| Security | TLS 1.3, peer mTLS with node identity, separate API/peer tokens, strict configuration |
| Operations | Status/readiness, Prometheus metrics, consistent backup, offline verify, new-cluster restore |
| UI | Embedded read-only cluster page with real peer observations and stale/error states |
| Deployment | Nonroot image, isolated three-member Compose, independent persistent volumes |

Membership is fixed. There is no Lease, Watch, dynamic reconfiguration, ReadIndex,
multi-key transaction, RBAC, or automatic session expiration. These are explicit
scope limits rather than placeholder implementations. Go runtime code is
standard-library-only; Node/Playwright are optional UI test dependencies.

## Start a secure local cluster

Requires Go 1.26+, `make`, and Linux or macOS. Use a current patched toolchain.

```sh
make build
./bin/beaverkv-operator init -out data/secure -cluster-id beaverkv-local
```

Start one command in each of three terminals:

```sh
./bin/beaverkv-server -config data/secure/node-1.json
./bin/beaverkv-server -config data/secure/node-2.json
./bin/beaverkv-server -config data/secure/node-3.json
```

`init` generates a private local CA, node certificates, owner-only secret files,
and node configs. Its certificates expire after three months and cover local
addresses. Use your organization's PKI and host SANs for a remote deployment.
The output directory must be empty. Keys and runtime data are Git-ignored.

In another terminal:

```sh
./bin/beaverkv-client \
  -endpoints=https://127.0.0.1:7071,https://127.0.0.1:7072,https://127.0.0.1:7073 \
  -ca=data/secure/ca.crt -token-file=data/secure/client.token \
  put config/quality 1080p
```

Use the same flags with `get config/quality`, `cas config/quality <returned-version>
720p`, `delete config/quality`, or `status`. Versions are log indexes, so the first
write is not necessarily version 1. CAS version 0 means create-if-absent.

Open [the local operations page](https://127.0.0.1:7071/ui/) after trusting the
generated CA in your development browser. Paste the client token when prompted.
The UI keeps credentials in memory only. Status is observational, not a
linearizable KV read or a proof of quorum from online-member counts.

## Three containers

```sh
make docker-up
./bin/beaverkv-client -endpoints=http://127.0.0.1:7071,http://127.0.0.1:7072,http://127.0.0.1:7073 put quality 1080p
make docker-down
```

Compose is an explicitly **insecure development** configuration: client ports
bind to loopback, peer ports stay on a private Docker network, and each member
owns a named volume. `down` preserves data. See [deployment](deploy/README.md)
for TLS deployment, failure controls, and the distinction between stopping and
deliberately deleting volumes.

The original memory-only mode remains available with `make run`; it is neither
replicated nor durable and is labeled accordingly.

## Retry identities

Every command carries a stable `client_id` and an increasing `request_id`.
Retries reuse both IDs and the identical payload. `client.NewCluster` retries
transient failures only against configured origins; `client.New` makes a single
attempt. A timeout may have an unknown outcome.

The state machine retains the latest command digest/result per client, including
reads and failed CAS, through snapshots and restart. Older IDs are rejected;
latest-ID payload changes conflict. A retried GET returns its original result;
use a new ID for a fresh read. Keep one logical request in flight per client ID.
Sessions are bounded and never silently evicted; use a stable, bounded set of
long-lived client IDs. See [the API contract](docs/API.md) for resource admission
and client lifecycle limitations.

## Verify

```sh
make check                              # fmt, vet, race tests, builds, real-process TLS test
go test ./internal/storage -run '^$' -fuzz FuzzWALRecovery -fuzztime 10s
go test ./internal/statemachine -run '^$' -fuzz FuzzDeterministicSnapshotReplay -fuzztime 10s
python3 scripts/docker_smoke.py          # disposable Compose crash/recovery test
cd visualizer && npm ci && npx playwright install chromium && npm test
```

The real-process test SIGKILLs members, checks minority-read rejection and full
restart recovery, validates a bounded concurrent history against an independent
sequential model, and restores a checksummed backup into a new TLS cluster. This
is substantial test evidence, not a proof of all possible schedules.

`make bench` measures the state machine only, excluding replication, networking,
and fsync. Do not describe that microbenchmark as database throughput.

## Layout and operations

`cmd/` contains server, client, and operator. `internal/raft` owns consensus;
`storage` owns durability; `statemachine` owns deterministic execution;
`transport` owns peer HTTP RPC; `server` owns the API. `visualizer/` is embedded
directly into the binary. `proto/` records an unused gRPC migration sketch, not
the active transport.

Read [architecture](docs/ARCHITECTURE.md), [operations and recovery](docs/OPERATIONS.md),
[production gates](docs/PRODUCTION.md), [中文实现进度](docs/ROADMAP.md), and
[COAN integration](docs/COAN.md). MIT licensed.

Protocol references: [Raft paper](https://raft.github.io/raft.pdf),
[Ongaro dissertation](https://github.com/ongardie/dissertation/blob/master/online.pdf).
