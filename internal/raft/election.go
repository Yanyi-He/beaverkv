package raft

import "context"

func (n *Node) Start(ctx context.Context) error {
	// TODO(M1): inject a clock/random source; implement follower/candidate/leader
	// transitions, randomized timeouts, heartbeats, and clean cancellation.
	return ErrNotImplemented
}

func (n *Node) RequestVote(ctx context.Context, request RequestVoteRequest) (RequestVoteResponse, error) {
	// TODO(M1/M2): Figure 2 vote rules, log freshness, higher-term step-down;
	// persist currentTerm/votedFor BEFORE replying with a granted vote.
	return RequestVoteResponse{}, ErrNotImplemented
}
