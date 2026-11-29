# BeaverKV development instructions

- Preserve the learning goal: the owner intends to hand-write Raft. Unless the
  user explicitly asks for a particular core algorithm, limit changes to
  contracts, test harnesses, deployment, documentation, or review. Do not fill
  all Election/Replication/Commit/Persistence TODOs in one pass or replace them
  with HashiCorp Raft/etcd raft.
- v0.1 is an ephemeral single-process scaffold. Keep its limitations visible in
  README, startup output, deployment examples, and `/healthz` until real cluster
  tests justify capability changes. Stubs return explicit errors.
- Route all KV commands through Proposer; do not add a follower/local read bypass
  while claiming linearizability. Deduplication must be deterministic and include
  the request payload and original result, including failed CAS and reads.
- Keep the Go core small and standard-library-only until a concrete transport or
  storage requirement justifies a dependency. Peer membership is fixed for now.
- Read `docs/ARCHITECTURE.md` and the relevant roadmap milestone before changing
  core contracts. Update the corresponding API documentation when semantics change.
- Before committing code, run `make check`. Validate the Docker image when changing
  deployment. Add failure scenarios as the related core behavior is implemented;
  do not count skipped or placeholder tests as correctness evidence.
