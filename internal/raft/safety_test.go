package raft

import (
	"context"
	"sync"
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

type heldAppendReply struct {
	Transport
	held    chan uint64
	release chan struct{}
	once    sync.Once
}

func (d *heldAppendReply) AppendEntries(ctx context.Context, to uint64, request AppendEntriesRequest) (AppendEntriesResponse, error) {
	response, err := d.Transport.AppendEntries(ctx, to, request)
	if err != nil {
		return response, err
	}
	if to == 2 && len(request.Entries) > 0 && request.Entries[len(request.Entries)-1].Index >= 2 {
		d.once.Do(func() {
			d.held <- request.Entries[len(request.Entries)-1].Index
			select {
			case <-d.release:
			case <-ctx.Done():
				err = ctx.Err()
			}
		})
	}
	return response, err
}
func TestDelayedReplyCannotRenewExpiredQuorumContact(t *testing.T) {
	held := make(chan uint64, 1)
	release := make(chan struct{})
	net, clock := cluster(t, func(id uint64, base Transport) Transport {
		if id == 1 {
			return &heldAppendReply{Transport: base, held: held, release: release}
		}
		return base
	})
	elect(t, net, clock, 1)
	propose(t, net.nodes[1], put("delayed", 1, "value"))
	var index uint64
	select {
	case index = <-held:
	case <-time.After(time.Second):
		t.Fatal("reply was not held")
	}
	net.isolate(1, true)
	now := clock.advance(time.Second)
	close(release)
	wait(t, func() bool { n := net.nodes[1]; n.mu.Lock(); defer n.mu.Unlock(); return n.match[2] >= index })
	net.nodes[1].tick(now)
	if status := net.nodes[1].Status(); status.Role != Follower || status.Ready {
		t.Fatalf("old reply renewed expired majority contact: %+v", status)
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
