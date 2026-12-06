package raft

import (
	"context"
	"testing"
	"time"
)

func TestHeartbeatOnlyCommitsProvenPrefixAndDuplicatesDoNotTruncate(t *testing.T) {
	net, _ := cluster(t)
	n := net.nodes[1]
	ctx := context.Background()
	first := Entry{Index: 1, Term: 2, Kind: EntryCommand, Command: put("writer", 1, "first")}
	second := Entry{Index: 2, Term: 2, Kind: EntryCommand, Command: put("writer", 2, "second")}
	send := func(r AppendEntriesRequest) {
		t.Helper()
		response, err := n.AppendEntries(ctx, r)
		if err != nil || !response.Success {
			t.Fatalf("append: %+v %v", response, err)
		}
	}
	send(AppendEntriesRequest{Term: 2, LeaderID: 2, Entries: []Entry{first, second}})
	send(AppendEntriesRequest{Term: 2, LeaderID: 2, PrevLogIndex: 1, PrevLogTerm: 2, LeaderCommit: 100})
	if s := n.Status(); s.CommitIndex != 1 || s.LastLogIndex != 2 {
		t.Fatalf("heartbeat committed an unproven suffix: %+v", s)
	}
	send(AppendEntriesRequest{Term: 2, LeaderID: 2, PrevLogIndex: 1, PrevLogTerm: 2, Entries: []Entry{second}, LeaderCommit: 2})
	for range 5 {
		send(AppendEntriesRequest{Term: 2, LeaderID: 2, Entries: []Entry{first}})
	}
	if s := n.Status(); s.CommitIndex != 2 || s.LastApplied != 2 || s.LastLogIndex != 2 {
		t.Fatalf("delayed duplicate truncated or reapplied: %+v", s)
	}
	response, err := n.RequestVote(ctx, RequestVoteRequest{Term: 3, CandidateID: 3, LastLogIndex: 100, LastLogTerm: 1})
	if err != nil || response.VoteGranted {
		t.Fatal("voted for stale log with larger index")
	}
	if n.Status().Term != 3 {
		t.Fatal("did not persist higher term on denied vote")
	}
}
func TestInjectedClockTriggersElectionOnlyAfterTimeout(t *testing.T) {
	net, clock := cluster(t)
	node := net.nodes[1]
	node.tick(clock.advance(10 * time.Millisecond))
	if node.Status().Role != Follower {
		t.Fatal("election before timeout")
	}
	node.tick(clock.advance(time.Second))
	wait(t, func() bool { return node.Status().Ready })
}
func TestCheckQuorumStepsDownWithoutConfirmingFreshReads(t *testing.T) {
	net, clock := cluster(t)
	elect(t, net, clock, 1)
	net.isolate(1, true)
	net.nodes[1].tick(clock.advance(time.Second))
	if net.nodes[1].Status().Role != Follower || net.nodes[1].Status().Ready {
		t.Fatal("isolated leader retained readiness after election window")
	}
}
