package raft

import (
	"context"
	"errors"
	"time"
)

func (n *Node) Start(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.started {
		return errors.New("node already started")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	n.ctx, n.cancel = context.WithCancel(ctx)
	n.started = true
	n.running = true
	n.resetDeadline(n.clock.Now())
	for _, p := range n.config.Peers {
		n.wake[p.ID] = make(chan struct{}, 1)
		n.wg.Add(1)
		go n.replicator(p.ID, n.wake[p.ID])
	}
	n.wg.Add(1)
	go n.run()
	return nil
}
func (n *Node) run() {
	defer n.wg.Done()
	ticker := n.clock.NewTicker(n.config.HeartbeatInterval)
	defer ticker.Stop()
	defer func() {
		n.mu.Lock()
		n.running = false
		n.role = Follower
		n.rejectPendingLocked(ErrStopped)
		n.mu.Unlock()
	}()
	for {
		select {
		case <-n.ctx.Done():
			return
		case now := <-ticker.Chan():
			n.tick(now)
		}
	}
}
func (n *Node) Stop() {
	n.mu.Lock()
	n.running = false
	if n.cancel != nil {
		n.cancel()
	}
	n.rejectPendingLocked(ErrStopped)
	n.mu.Unlock()
	n.wg.Wait()
}
func (n *Node) tick(now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.running {
		return
	}
	if n.role == Leader {
		if now.Sub(n.leaderSince) >= n.config.ElectionTimeoutMax && !n.quorumRecentLocked(now) {
			_ = n.stepDownLocked(n.hard.CurrentTerm, 0)
			n.resetDeadline(now)
			return
		}
		n.wakePeersLocked()
		return
	}
	if !now.Before(n.deadline) {
		n.campaignLocked(now)
	}
}
func (n *Node) quorumRecentLocked(now time.Time) bool {
	count := 1
	for _, p := range n.config.Peers {
		if t, ok := n.contacts[p.ID]; ok && now.Sub(t) <= n.config.ElectionTimeoutMin {
			count++
		}
	}
	return count >= n.config.Quorum()
}
func (n *Node) campaignLocked(now time.Time) {
	h := n.hard
	h.CurrentTerm++
	h.VotedFor = n.config.ID
	if n.saveLocked(h, nil) != nil {
		return
	}
	n.elections++
	n.role = Candidate
	n.leaderID = 0
	n.votes = map[uint64]bool{n.config.ID: true}
	n.resetDeadline(now)
	if n.config.Quorum() == 1 {
		n.becomeLeaderLocked(now)
		return
	}
	lastTerm, _ := n.term(n.lastIndex())
	request := RequestVoteRequest{Term: n.hard.CurrentTerm, CandidateID: n.config.ID, LastLogIndex: n.lastIndex(), LastLogTerm: lastTerm}
	for _, peer := range n.config.Peers {
		n.wg.Add(1)
		go func(id uint64) {
			defer n.wg.Done()
			ctx, cancel := context.WithTimeout(n.ctx, n.config.RPCTimeout)
			defer cancel()
			response, err := n.transport.RequestVote(ctx, id, request)
			n.mu.Lock()
			defer n.mu.Unlock()
			if !n.running {
				return
			}
			if err != nil {
				n.rpcErrors++
				return
			}
			if response.Term > n.hard.CurrentTerm {
				_ = n.stepDownLocked(response.Term, 0)
				n.resetDeadline(n.clock.Now())
				return
			}
			if n.role != Candidate || n.hard.CurrentTerm != request.Term || response.Term != request.Term || !response.VoteGranted {
				return
			}
			n.votes[id] = true
			if len(n.votes) >= n.config.Quorum() {
				n.becomeLeaderLocked(n.clock.Now())
			}
		}(peer.ID)
	}
}
func (n *Node) becomeLeaderLocked(now time.Time) {
	n.role = Leader
	n.leaderID = n.config.ID
	n.leaderSince = now
	n.contacts = map[uint64]time.Time{}
	for _, p := range n.config.Peers {
		n.next[p.ID] = n.lastIndex() + 1
		n.match[p.ID] = 0
	}
	// A current-term no-op commits the inherited prefix before fresh reads.
	entry := Entry{Index: n.lastIndex() + 1, Term: n.hard.CurrentTerm, Kind: EntryNoop}
	if n.saveLocked(n.hard, []Entry{entry}) != nil {
		return
	}
	n.log = append(n.log, entry)
	n.advanceCommitLocked()
	n.wakePeersLocked()
}
func (n *Node) RequestVote(ctx context.Context, request RequestVoteRequest) (RequestVoteResponse, error) {
	if err := ctx.Err(); err != nil {
		return RequestVoteResponse{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	response := RequestVoteResponse{Term: n.hard.CurrentTerm}
	if err := n.availableLocked(); err != nil {
		return response, err
	}
	if request.CandidateID == n.config.ID || !n.member(request.CandidateID) || request.Term == 0 || request.LastLogTerm > request.Term || (request.LastLogIndex == 0) != (request.LastLogTerm == 0) {
		return response, errors.New("invalid vote request")
	}
	if request.Term < n.hard.CurrentTerm {
		return response, nil
	}
	if request.Term > n.hard.CurrentTerm {
		if err := n.stepDownLocked(request.Term, 0); err != nil {
			return response, err
		}
	}
	response.Term = n.hard.CurrentTerm
	lastTerm, _ := n.term(n.lastIndex())
	fresh := request.LastLogTerm > lastTerm || (request.LastLogTerm == lastTerm && request.LastLogIndex >= n.lastIndex())
	if fresh && (n.hard.VotedFor == 0 || n.hard.VotedFor == request.CandidateID) {
		if n.hard.VotedFor != request.CandidateID {
			h := n.hard
			h.VotedFor = request.CandidateID
			if err := n.saveLocked(h, nil); err != nil {
				return response, err
			}
		}
		response.VoteGranted = true
		n.resetDeadline(n.clock.Now())
	}
	return response, nil
}
