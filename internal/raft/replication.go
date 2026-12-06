package raft

import (
	"context"
	"errors"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

func (n *Node) Propose(ctx context.Context, command api.Command) (api.Result, error) {
	if err := command.Validate(); err != nil {
		return api.Result{}, err
	}
	return n.propose(ctx, Entry{Kind: EntryCommand, Command: command})
}
func (n *Node) propose(ctx context.Context, entry Entry) (api.Result, error) {
	if err := ctx.Err(); err != nil {
		return api.Result{}, err
	}
	n.mu.Lock()
	if err := n.availableLocked(); err != nil {
		n.mu.Unlock()
		return api.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		n.mu.Unlock()
		return api.Result{}, err
	}
	if n.role != Leader {
		err := &NotLeaderError{n.leaderID}
		n.mu.Unlock()
		return api.Result{}, err
	}
	if len(n.pending) >= n.config.MaxPending || n.lastIndex()-n.hard.CommitIndex >= uint64(n.config.MaxUncommitted) {
		n.mu.Unlock()
		return api.Result{}, ErrOverloaded
	}
	entry.Index = n.lastIndex() + 1
	entry.Term = n.hard.CurrentTerm
	if err := n.saveLocked(n.hard, []Entry{entry}); err != nil {
		n.mu.Unlock()
		return api.Result{}, err
	}
	n.log = append(n.log, entry)
	ch := make(chan proposalResult, 1)
	n.pending[entry.Index] = ch
	n.advanceCommitLocked()
	n.wakePeersLocked()
	n.mu.Unlock()
	select {
	case response := <-ch:
		return response.result, response.err
	case <-ctx.Done():
		n.mu.Lock()
		delete(n.pending, entry.Index)
		n.mu.Unlock()
		return api.Result{}, ctx.Err()
	}
}
func (n *Node) AppendEntries(ctx context.Context, r AppendEntriesRequest) (AppendEntriesResponse, error) {
	if err := ctx.Err(); err != nil {
		return AppendEntriesResponse{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	response := AppendEntriesResponse{Term: n.hard.CurrentTerm}
	if err := n.availableLocked(); err != nil {
		return response, err
	}
	if !n.member(r.LeaderID) || r.LeaderID == n.config.ID || r.Term == 0 || r.PrevLogTerm > r.Term || (r.PrevLogIndex == 0) != (r.PrevLogTerm == 0) || len(r.Entries) > 32 {
		return response, errors.New("invalid append request")
	}
	index, term := r.PrevLogIndex, r.PrevLogTerm
	for _, e := range r.Entries {
		if e.Index != index+1 || e.Term < term || e.Term > r.Term || e.Term == 0 {
			return response, errors.New("invalid entry order/term")
		}
		if e.Kind == EntryCommand {
			if err := e.Command.Validate(); err != nil {
				return response, err
			}
		} else if e.Kind != EntryNoop {
			return response, errors.New("invalid entry kind")
		}
		index, term = e.Index, e.Term
	}
	if r.Term < n.hard.CurrentTerm {
		return response, nil
	}
	if err := n.stepDownLocked(r.Term, r.LeaderID); err != nil {
		return response, err
	}
	response.Term = n.hard.CurrentTerm
	n.resetDeadline(n.clock.Now())
	localTerm, ok := n.term(r.PrevLogIndex)
	if !ok {
		if r.PrevLogIndex < n.snapshot.LastIncludedIndex {
			response.ConflictIndex = n.snapshot.LastIncludedIndex + 1
		} else {
			response.ConflictIndex = n.lastIndex() + 1
		}
		return response, nil
	}
	if localTerm != r.PrevLogTerm {
		response.ConflictTerm = localTerm
		response.ConflictIndex = r.PrevLogIndex
		for response.ConflictIndex > n.snapshot.LastIncludedIndex {
			t, _ := n.term(response.ConflictIndex - 1)
			if t != localTerm {
				break
			}
			response.ConflictIndex--
		}
		return response, nil
	}
	first := len(r.Entries)
	for i, e := range r.Entries {
		t, exists := n.term(e.Index)
		if !exists || t != e.Term {
			first = i
			break
		}
		if n.entry(e.Index) != e {
			return response, n.failLocked(errors.New("same index/term has different payload"))
		}
	}
	if first < len(r.Entries) {
		suffix := r.Entries[first:]
		if suffix[0].Index <= n.hard.CommitIndex {
			return response, n.failLocked(errors.New("attempt to overwrite committed log"))
		}
		if err := n.saveLocked(n.hard, suffix); err != nil {
			return response, err
		}
		prefix := suffix[0].Index - n.snapshot.LastIncludedIndex - 1
		n.log = append(n.log[:prefix:prefix], suffix...)
	}
	// Only the prefix proven by THIS RPC can become committed. A matching
	// heartbeat must not commit an unrelated local suffix.
	proven := r.PrevLogIndex + uint64(len(r.Entries))
	commit := min(r.LeaderCommit, proven)
	if commit > n.hard.CommitIndex {
		h := n.hard
		h.CommitIndex = commit
		if err := n.saveLocked(h, nil); err != nil {
			return response, err
		}
		if err := n.applyLocked(); err != nil {
			return response, n.failLocked(err)
		}
		n.maybeSnapshotLocked()
	}
	if n.fatal != nil {
		return response, n.fatal
	}
	response.Success = true
	return response, nil
}
func (n *Node) replicator(id uint64, wake <-chan struct{}) {
	defer n.wg.Done()
	for {
		select {
		case <-n.ctx.Done():
			return
		case <-wake:
			for n.replicateOnce(id) {
			}
		}
	}
}
func (n *Node) replicateOnce(id uint64) bool {
	n.mu.Lock()
	if !n.running || n.role != Leader {
		n.mu.Unlock()
		return false
	}
	term := n.hard.CurrentTerm
	next := n.next[id]
	// A delayed response proves contact when this request was sent. Using the
	// receive time could renew readiness after the proven contact has expired.
	sentAt := n.clock.Now()
	if next <= n.snapshot.LastIncludedIndex {
		request := InstallSnapshotRequest{Term: term, LeaderID: n.config.ID, Snapshot: n.snapshot}
		n.mu.Unlock()
		ctx, cancel := context.WithTimeout(n.ctx, 30*time.Second)
		response, err := n.transport.InstallSnapshot(ctx, id, request)
		cancel()
		n.mu.Lock()
		defer n.mu.Unlock()
		if !n.running {
			return false
		}
		if err != nil {
			n.rpcErrors++
			return false
		}
		if response.Term > n.hard.CurrentTerm {
			_ = n.stepDownLocked(response.Term, 0)
			n.resetDeadline(n.clock.Now())
			return false
		}
		if n.role != Leader || n.hard.CurrentTerm != term || response.Term != term {
			return false
		}
		n.contacts[id] = sentAt
		n.match[id] = max(n.match[id], request.Snapshot.LastIncludedIndex)
		n.next[id] = n.match[id] + 1
		n.advanceCommitLocked()
		return n.next[id] <= n.lastIndex()
	}
	previous := next - 1
	previousTerm, _ := n.term(previous)
	request := AppendEntriesRequest{Term: term, LeaderID: n.config.ID, PrevLogIndex: previous, PrevLogTerm: previousTerm, LeaderCommit: n.hard.CommitIndex}
	// Cap encoded payload size as well as entry count (large values are legal).
	bytes := 0
	for i := next; i <= n.lastIndex() && len(request.Entries) < 32; i++ {
		e := n.entry(i)
		cost := len(e.Command.Value) + len(e.Command.Key) + len(e.Command.ClientID) + 256
		if len(request.Entries) > 0 && bytes+cost > 1<<20 {
			break
		}
		request.Entries = append(request.Entries, e)
		bytes += cost
	}
	n.mu.Unlock()
	ctx, cancel := context.WithTimeout(n.ctx, n.config.RPCTimeout)
	response, err := n.transport.AppendEntries(ctx, id, request)
	cancel()
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.running {
		return false
	}
	if err != nil {
		n.rpcErrors++
		return false
	}
	if response.Term > n.hard.CurrentTerm {
		_ = n.stepDownLocked(response.Term, 0)
		n.resetDeadline(n.clock.Now())
		return false
	}
	if n.role != Leader || n.hard.CurrentTerm != term || response.Term != term {
		return false
	}
	n.contacts[id] = sentAt
	if response.Success {
		matched := previous + uint64(len(request.Entries))
		n.match[id] = max(n.match[id], matched)
		n.next[id] = n.match[id] + 1
		n.advanceCommitLocked()
		return n.next[id] <= n.lastIndex()
	}
	candidate := response.ConflictIndex
	if response.ConflictTerm != 0 {
		for i := n.lastIndex(); i > n.snapshot.LastIncludedIndex; i-- {
			t, _ := n.term(i)
			if t == response.ConflictTerm {
				candidate = i + 1
				break
			}
		}
	}
	if candidate == 0 || candidate == next || candidate > n.lastIndex()+1 {
		candidate = max(uint64(1), next-1)
	}
	n.next[id] = candidate
	return true
}
