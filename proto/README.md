# RPC contract

`raft.proto` reserves a versioned peer protocol corresponding to the Go types in
`internal/raft/transport.go`. It is a design artifact, not a working gRPC service.
The runnable client and peer interfaces use HTTP/JSON; see [API](../docs/API.md).
Peer routes are `/raft/vote`, `/raft/append`, `/raft/snapshot`, and `/raft/status`,
with strict typed bodies, sender identity, fingerprint, and peer authentication.

For a future gRPC migration, select and pin a protobuf compiler and Go generators, generate bindings,
implement explicit type conversions, and test the adapter with the fake network
before enabling real peer RPCs. Snapshot transfer is initially whole-message;
chunking and transfer limits need a separate design before large snapshots.
