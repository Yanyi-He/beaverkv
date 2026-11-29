package storage

import "github.com/Yanyi-He/beaverkv/internal/raft"

// RecoveryState holds durable inputs. commitIndex/lastApplied must not be
// guessed from the log tail: an appended entry may never have been committed.
type RecoveryState struct {
	HardState raft.HardState
	Entries   []raft.Entry
	Snapshot  *raft.Snapshot
}

type SnapshotStore interface {
	Save(raft.Snapshot) error
	Load() (raft.Snapshot, error)
}

// TODO(M2/M5): recover term/vote/log without silently ignoring corruption;
// restore a durable snapshot, then replay only entries known to be committed.
