# BeaverKV

[![CI](https://github.com/Yanyi-He/beaverkv/actions/workflows/ci.yml/badge.svg)](https://github.com/Yanyi-He/beaverkv/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A Go learning project for a hand-written Raft key-value database, with a future
focus on distributed configuration and control-plane coordination.

**v0.1.0 is a runnable scaffold: one process, in-memory data, no Raft or durable
storage yet.** Election, replication, commit, WAL, and snapshot code are explicit
TODOs. No existing Raft library is used. The owner will implement these modules
incrementally against failure tests and the [original paper](https://raft.github.io/raft.pdf).

中文说明：第一版先打通 KV 接口、客户端、确定性状态机、测试和部署。Raft 核心留给你亲手实现，
具体顺序和每阶段验收条件见 [中文开发路线](docs/ROADMAP.md)。

## What works today

| Area | v0.1.0 status |
| --- | --- |
| `Put`, `Get`, `Delete`, `CompareAndSwap` | Working in the standalone memory adapter |
| Versions / retry identities | Monotonic local apply indexes; latest-request deduplication per client |
| HTTP API, Go SDK, CLI | Working; all commands share the proposer path |
| Verification | Deterministic replay, API/CLI tests, race detector, concurrent CAS |
| Development | Makefile, nonroot Docker image, one-process Compose, GitHub Actions |
| Raft / peer RPC | Types, interfaces, `.proto` draft, error-returning stubs |
| WAL / recovery / snapshots | Contracts and implementation milestones only |
| Visualizer / operator / COAN integration | Design notes only |

Restarting the server loses both values and retry sessions. There is no
multi-node consistency, crash recovery, lease, watch, fencing, TLS, or auth in
this version. Use this scaffold for local experiments with noncritical data.

## Run locally

Requirements: Go 1.26+; `make` for the convenience commands. Runtime code uses
only the standard library, so there is intentionally no `go.sum`.

```sh
git clone https://github.com/Yanyi-He/beaverkv.git
cd beaverkv
make check
make run
```

In another terminal, from the repository root:

```sh
./bin/beaverkv-client put stream/max_resolution 1080p
./bin/beaverkv-client get stream/max_resolution
./bin/beaverkv-client cas stream/max_resolution 1 720p
./bin/beaverkv-client delete stream/max_resolution
curl http://127.0.0.1:7070/healthz
```

The CAS example assumes a fresh process and the exact preceding commands. In
general, pass the version returned by `Put` or `Get`. Version `0` creates a key
only if it is absent. Empty values are valid; inspect `found` to detect presence.

The server requires an explicit `-mode=standalone`. `-mode=raft` fails instead
of starting an imitation cluster. `/healthz` reports the actual capability:

```json
{"status":"ok","version":"0.1.0","mode":"standalone-memory","raft":false,"durable":false}
```

## Retry a logical request

```sh
./bin/beaverkv-client -client-id=demo -request-id=1 put flags/recommendations enabled
./bin/beaverkv-client -client-id=demo -request-id=1 put flags/recommendations enabled
./bin/beaverkv-client -client-id=demo -request-id=2 get flags/recommendations
```

The second command returns the original result without changing the value or
its version. Keep one request in flight per client ID. Only the latest result
per client is cached: reusing an ID with different content returns
`request_conflict`; retrying an older ID returns `stale_request`. Replayed GETs
return their original observation; a fresh read needs a new request ID.

Without `-client-id`, each CLI invocation creates a new random ID. On an ambiguous
transport error the CLI prints its identity so that the same command can be
retried explicitly. The SDK does not retry automatically.

## Docker

```sh
make docker-up
docker compose -f deploy/compose.yml exec standalone /usr/local/bin/beaverkv-client put quality 1080p
make docker-down
```

Compose publishes port 7070 on loopback and starts one ephemeral process. See
[deployment notes](deploy/README.md). It is not a three-node cluster.

## Architecture

```text
CLI / Go SDK
     │ HTTP/JSON: all four commands, including GET
     ▼
HTTP handler ──▶ Proposer ──▶ Standalone (v0.1)
                                │ serialized local apply index
                                ▼
                         deterministic KV machine
                         values + versions + sessions

Future proposer: hand-written Raft ──▶ durable WAL + peer RPC
                                      │ majority commit, ordered apply
                                      ▼
                               the same KV machine
```

The future Raft proposer must acknowledge a command only after commit and
application. New reads initially go through the log as well. There is no local
follower-read endpoint. Full boundaries and invariants are in
[architecture](docs/ARCHITECTURE.md).

## Repository layout

```text
api/                    Shared command/result contract and validation
cmd/server/             HTTP process, explicit mode, graceful shutdown
cmd/client/             CLI for Put/Get/Delete/CAS
client/                 Go SDK with explicit client/request IDs
internal/raft/          State/RPC types; election/replication/commit/snapshot TODOs
internal/storage/       WAL and recovery contracts; no disk implementation
internal/statemachine/  Deterministic KV, versions, request deduplication
internal/server/        HTTP handler and serialized standalone adapter
proto/                  Draft peer RPC schema; no generated service
operator/               Future cluster operations boundary
deploy/                 Dockerfile and standalone Compose
tests/                  API integration tests and future failure-test checklist
benchmarks/             Local state machine microbenchmark
visualizer/             Teaching/live visualizer plan; no UI yet
docs/                   API, architecture, implementation roadmap, COAN plan
```

## Development path

1. **M0 — scaffold (this version):** runnable command boundary and tests.
2. **M1 — election:** term, votes, randomized timeouts, heartbeat, fake clock/network.
3. **M2 — persistence:** durable term/vote/log and crash recovery.
4. **M3 — replication:** AppendEntries, conflict repair, nextIndex/matchIndex.
5. **M4 — commit and reads:** current-term quorum rule, ordered apply, logged GET,
   real three-process failover tests and linearizability histories.
6. **M5 — snapshots:** durable compaction, InstallSnapshot, session restoration.
7. **M6 — tooling:** live visualizer and experimental COAN configuration adapter.

Run `make check` before committing. `make bench` measures only local state machine
operations, excluding replication, fsync, and HTTP. Read
[CONTRIBUTING](CONTRIBUTING.md), [API](docs/API.md), and
[COAN integration notes](docs/COAN.md) for the next step.

## References

- [Raft website and original paper](https://raft.github.io/)
- [Raft dissertation, client interaction and snapshots](https://github.com/ongardie/dissertation/blob/master/online.pdf)

MIT licensed. This is an educational implementation in progress; its current
feature table is the source of truth for what has actually been built.
