# BeaverKV

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go database and CLI; an embedded HTML/CSS/JavaScript operations page with no build
toolchain or remote assets. The page is supplementary to the database service.

## Users

Distributed systems and infrastructure engineers building, evaluating, and
operating a small fixed-membership coordination/configuration cluster.

## Product Purpose

Execute versioned KV commands through a hand-written Raft replicated state
machine, recover acknowledged state after crashes, and make failures observable.

## Operating Context

Independent processes, local data directories, Docker Compose, TLS, command-line
diagnostics, crash/restart tests, and a browser for observing the cluster.

## Capabilities and Constraints

The current implementation has fixed membership, logged reads, explicit retry
identities, checksummed persistence, snapshots, and backup/restore. Deployment
claims must follow test evidence. Dynamic membership, watches, leases, ReadIndex,
and a production operating history are not established capabilities.

## Surface Assumptions

Pending optional user preference, the initial operations page is read-only and
prioritizes incident diagnosis over a teaching simulator. The UI must not invent
quorum availability from online counts or claim a status sample is linearizable.

## Product Principles

- Acknowledgements follow durable majority commit and ordered application.
- Failure is visible; uncertain outcomes retain their retry identity.
- Observation and destructive operations remain distinct workflows.
- State the evidence and the remaining limits of every capability claim.
