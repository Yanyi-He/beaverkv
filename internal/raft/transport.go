package raft

import "context"

type RequestVoteRequest struct {
	Term         uint64
	CandidateID  uint64
	LastLogIndex uint64
	LastLogTerm  uint64
}

type RequestVoteResponse struct {
	Term        uint64
	VoteGranted bool
}

type AppendEntriesRequest struct {
	Term         uint64
	LeaderID     uint64
	PrevLogIndex uint64
	PrevLogTerm  uint64
	Entries      []Entry
	LeaderCommit uint64
}

type AppendEntriesResponse struct {
	Term          uint64
	Success       bool
	ConflictIndex uint64
	ConflictTerm  uint64
}

type InstallSnapshotRequest struct {
	Term     uint64
	LeaderID uint64
	Snapshot Snapshot
}

type InstallSnapshotResponse struct{ Term uint64 }

// Transport carries messages only. Term transitions, quorum decisions, and
// retry policy belong to the core. A future fake will inject drops/delays.
type Transport interface {
	RequestVote(context.Context, uint64, RequestVoteRequest) (RequestVoteResponse, error)
	AppendEntries(context.Context, uint64, AppendEntriesRequest) (AppendEntriesResponse, error)
	InstallSnapshot(context.Context, uint64, InstallSnapshotRequest) (InstallSnapshotResponse, error)
}
