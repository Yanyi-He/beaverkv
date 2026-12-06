package raft

import (
	"fmt"

	"github.com/Yanyi-He/beaverkv/api"
)

func (n *Node) advanceCommitLocked() {
	for index := n.lastIndex(); index > n.hard.CommitIndex; index-- {
		term, _ := n.term(index)
		if term != n.hard.CurrentTerm {
			continue
		}
		count := 1
		for _, p := range n.config.Peers {
			if n.match[p.ID] >= index {
				count++
			}
		}
		if count < n.config.Quorum() {
			continue
		}
		h := n.hard
		h.CommitIndex = index
		if n.saveLocked(h, nil) != nil {
			return
		}
		if err := n.applyLocked(); err != nil {
			n.failLocked(err)
			return
		}
		n.wakePeersLocked()
		n.maybeSnapshotLocked()
		return
	}
}
func (n *Node) applyLocked() error {
	for n.machine.LastApplied() < n.hard.CommitIndex {
		index := n.machine.LastApplied() + 1
		if index <= n.snapshot.LastIncludedIndex || index > n.lastIndex() {
			return fmt.Errorf("apply index %d outside log", index)
		}
		e := n.entry(index)
		var result api.Result
		var err error
		if e.Kind == EntryNoop {
			err = n.machine.ApplyNoop(index)
			result.Code = api.OK
		} else {
			result, err = n.machine.Apply(index, e.Command)
		}
		if err != nil {
			return fmt.Errorf("apply committed index %d: %w", index, err)
		}
		n.commits++
		if ch, ok := n.pending[index]; ok {
			ch <- proposalResult{result: result}
			delete(n.pending, index)
		}
	}
	return nil
}
func (n *Node) wakePeersLocked() {
	for _, ch := range n.wake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
