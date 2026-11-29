package raft

import "context"

// Snapshot.Data must eventually include the KV map, versions, client sessions,
// and lastApplied. Truncating the log before the snapshot is durable is unsafe.
type Snapshot struct {
	LastIncludedIndex uint64
	LastIncludedTerm  uint64
	Data              []byte
}

func (n *Node) InstallSnapshot(ctx context.Context, request InstallSnapshotRequest) (InstallSnapshotResponse, error) {
	// TODO(M5): implement term checks, atomic snapshot installation, suffix
	// retention rules, and recovery before enabling log compaction.
	return InstallSnapshotResponse{}, ErrNotImplemented
}
