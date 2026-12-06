package raft

import (
	"context"
	"errors"
)

const MaxSnapshotBytes = 128 << 20

func (n *Node) maybeSnapshotLocked() {
	index := n.machine.LastApplied()
	if index-n.snapshot.LastIncludedIndex < n.config.SnapshotThreshold {
		return
	}
	data, err := n.machine.Snapshot()
	if err != nil {
		n.failLocked(err)
		return
	}
	if len(data) > MaxSnapshotBytes {
		n.failLocked(errors.New("snapshot exceeds size limit"))
		return
	}
	term, _ := n.term(index)
	snapshot := Snapshot{index, term, data}
	suffix := append([]Entry(nil), n.log[index-n.snapshot.LastIncludedIndex:]...)
	if err = n.store.Compact(snapshot, n.hard, suffix); err != nil {
		n.failLocked(err)
		return
	}
	n.snapshot = snapshot
	n.log = suffix
}
func (n *Node) InstallSnapshot(ctx context.Context, r InstallSnapshotRequest) (InstallSnapshotResponse, error) {
	if err := ctx.Err(); err != nil {
		return InstallSnapshotResponse{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	response := InstallSnapshotResponse{Term: n.hard.CurrentTerm}
	if err := n.availableLocked(); err != nil {
		return response, err
	}
	if !n.member(r.LeaderID) || r.LeaderID == n.config.ID || r.Term == 0 || r.Snapshot.LastIncludedTerm > r.Term || r.Snapshot.LastIncludedIndex == 0 || len(r.Snapshot.Data) > MaxSnapshotBytes {
		return response, errors.New("invalid snapshot request")
	}
	if r.Term < n.hard.CurrentTerm {
		return response, nil
	}
	if err := n.stepDownLocked(r.Term, r.LeaderID); err != nil {
		return response, err
	}
	response.Term = n.hard.CurrentTerm
	n.resetDeadline(n.clock.Now())
	if r.Snapshot.LastIncludedIndex <= n.hard.CommitIndex {
		return response, nil
	}
	if err := n.machine.ValidateSnapshot(r.Snapshot.Data, r.Snapshot.LastIncludedIndex); err != nil {
		return response, err
	}
	var suffix []Entry
	if term, ok := n.term(r.Snapshot.LastIncludedIndex); ok && term == r.Snapshot.LastIncludedTerm {
		suffix = append(suffix, n.log[r.Snapshot.LastIncludedIndex-n.snapshot.LastIncludedIndex:]...)
	}
	hard := n.hard
	hard.CommitIndex = r.Snapshot.LastIncludedIndex
	if err := n.store.Compact(r.Snapshot, hard, suffix); err != nil {
		return response, n.failLocked(err)
	}
	if err := n.machine.Restore(r.Snapshot.Data); err != nil {
		return response, n.failLocked(err)
	}
	n.hard = hard
	n.log = suffix
	n.snapshot = r.Snapshot
	return response, nil
}

// Backup establishes a fresh majority barrier, then copies one applied state.
// The file is independent of uncommitted suffixes and preserves retry sessions.
func (n *Node) Backup(ctx context.Context) (Snapshot, error) {
	if _, err := n.propose(ctx, Entry{Kind: EntryNoop}); err != nil {
		return Snapshot{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.availableLocked(); err != nil {
		return Snapshot{}, err
	}
	index := n.machine.LastApplied()
	term, _ := n.term(index)
	data, err := n.machine.Snapshot()
	return Snapshot{index, term, data}, err
}
