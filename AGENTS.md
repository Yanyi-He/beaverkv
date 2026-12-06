# BeaverKV development instructions

- The owner requested completion beyond v0.1. Implement the hand-written core in
  verifiable layers; do not replace it with HashiCorp Raft/etcd raft. Preserve
  previously shipped retry semantics.
- Capability claims must match failure tests. Do not describe the implementation
  as production proven merely because implementation or CI is complete.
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
