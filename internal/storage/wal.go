// Package storage defines persistence boundaries. No disk implementation is
// provided in the scaffold; the HTTP development server is memory-only.
package storage

import (
	"errors"

	"github.com/Yanyi-He/beaverkv/internal/raft"
)

var ErrNotImplemented = errors.New("durable WAL is not implemented")

// WAL.Save must durably save HardState and entries as one recoverable batch.
// Nonempty entries replace the suffix starting at entries[0].Index. Never
// overwrite a committed entry. Empty entries update only HardState.
// Successful return must mean fsync has completed, not merely buffered writes.
type WAL interface {
	Load() (RecoveryState, error)
	Save(raft.HardState, []raft.Entry) error
	Close() error
}

func OpenWAL(path string) (WAL, error) {
	// TODO(M2): framed records, lengths/checksums, atomic batches, fsync,
	// exclusive directory ownership, and a documented torn-tail policy.
	return nil, ErrNotImplemented
}
