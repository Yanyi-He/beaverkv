package storage

import (
	"errors"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/raft"
)

func clone(s RecoveryState) RecoveryState {
	s.Entries = append([]raft.Entry(nil), s.Entries...)
	if s.Snapshot != nil {
		copy := *s.Snapshot
		copy.Data = append([]byte(nil), copy.Data...)
		s.Snapshot = &copy
	}
	return s
}
func validateHard(old, next raft.HardState) error {
	if next.CurrentTerm < old.CurrentTerm || next.CommitIndex < old.CommitIndex {
		return errors.New("term/commit regression")
	}
	if next.CurrentTerm == old.CurrentTerm && old.VotedFor != 0 && next.VotedFor != old.VotedFor {
		return errors.New("vote changed within a term")
	}
	return nil
}
func validate(s RecoveryState) error {
	if s.HardState.CurrentTerm == 0 && s.HardState.VotedFor != 0 {
		return errors.New("vote in zero term")
	}
	var index, term uint64
	if s.Snapshot != nil {
		index, term = s.Snapshot.LastIncludedIndex, s.Snapshot.LastIncludedTerm
		if index == 0 || term == 0 || len(s.Snapshot.Data) > raft.MaxSnapshotBytes {
			return errors.New("invalid snapshot metadata")
		}
	}
	base := index
	for _, e := range s.Entries {
		if e.Index != index+1 || e.Term == 0 || e.Term < term || e.Term > s.HardState.CurrentTerm {
			return errors.New("invalid log order/term")
		}
		if e.Kind == raft.EntryCommand {
			if err := e.Command.Validate(); err != nil {
				return err
			}
		} else if e.Kind != raft.EntryNoop || e.Command != (api.Command{}) {
			return errors.New("invalid no-op")
		}
		index, term = e.Index, e.Term
	}
	if s.HardState.CommitIndex < base || s.HardState.CommitIndex > index || s.HardState.CurrentTerm < term {
		return errors.New("commit/term outside durable log")
	}
	return nil
}
func applyBatch(old RecoveryState, b batch, first bool) (RecoveryState, error) {
	if err := validateHard(old.HardState, b.HardState); err != nil {
		return RecoveryState{}, err
	}
	next := old
	next.HardState = b.HardState
	if b.Snapshot != nil {
		if !first {
			return next, errors.New("checkpoint only allowed at file start")
		}
		next.Snapshot = b.Snapshot
		next.Entries = nil
	}
	base := uint64(0)
	if next.Snapshot != nil {
		base = next.Snapshot.LastIncludedIndex
	}
	if len(b.Entries) > 0 {
		start := b.Entries[0].Index
		if start <= base || start > base+uint64(len(next.Entries))+1 {
			return next, errors.New("suffix gap or snapshot overwrite")
		}
		for _, e := range b.Entries {
			if e.Index <= old.HardState.CommitIndex {
				offset := e.Index - base - 1
				if offset >= uint64(len(next.Entries)) || next.Entries[offset] != e {
					return next, errors.New("committed entry overwrite")
				}
			}
		}
		prefix := int(start - base - 1)
		entries := make([]raft.Entry, prefix, len(b.Entries)+prefix)
		copy(entries, next.Entries[:prefix])
		next.Entries = append(entries, b.Entries...)
	}
	if err := validate(next); err != nil {
		return next, err
	}
	return next, nil
}
