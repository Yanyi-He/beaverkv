package raft

import (
	"context"

	"github.com/Yanyi-He/beaverkv/api"
)

func (n *Node) Propose(ctx context.Context, command api.Command) (api.Result, error) {
	// TODO(M3/M4): reject nonleaders, persist, replicate, wait for commit and
	// ordered apply. GET must use this path too until ReadIndex is implemented.
	return api.Result{}, ErrNotImplemented
}

func (n *Node) AppendEntries(ctx context.Context, request AppendEntriesRequest) (AppendEntriesResponse, error) {
	// TODO(M3): check prevLogIndex/prevLogTerm, repair only conflicting suffixes,
	// persist BEFORE success, update commitIndex, and apply in order.
	return AppendEntriesResponse{}, ErrNotImplemented
}
