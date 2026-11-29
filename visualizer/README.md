# Cluster visualizer — planned

The future visualizer will have two clearly labeled modes:

- **Teaching simulator:** five virtual nodes, kill/reset controls, and fixed
  majority arithmetic. Online nodes are assumed mutually reachable; this mode
  makes no claim to simulate real elections, terms, or log freshness.
- **Live cluster view:** poll real node status and display term, role, leader,
  commitIndex, lastApplied, and per-peer replication progress. Fault controls
  must act on a disposable local cluster through an operator adapter.

Neither UI exists in v0.1. The real mode depends on Raft, peer RPCs, observability,
and failure tests; see [M6](../docs/ROADMAP.md). The standalone server does not
invent leader identities or report a quorum that it never contacted.
