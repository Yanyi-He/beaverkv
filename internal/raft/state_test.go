package raft

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
)

type memoryStore struct {
	state RecoveryState
	fail  bool
}

func (s *memoryStore) Load() (RecoveryState, error) { return s.state, nil }
func (s *memoryStore) Save(h HardState, e []Entry) error {
	if s.fail {
		return errors.New("injected fsync failure")
	}
	s.state.HardState = h
	if len(e) > 0 {
		base := uint64(0)
		if s.state.Snapshot != nil {
			base = s.state.Snapshot.LastIncludedIndex
		}
		prefix := e[0].Index - base - 1
		s.state.Entries = append(append([]Entry(nil), s.state.Entries[:prefix]...), e...)
	}
	return nil
}
func (s *memoryStore) Compact(snapshot Snapshot, h HardState, e []Entry) error {
	if s.fail {
		return errors.New("injected checkpoint failure")
	}
	s.state = RecoveryState{HardState: h, Entries: append([]Entry(nil), e...), Snapshot: &snapshot}
	return nil
}

type manualTicker struct{ ch chan time.Time }

func (t manualTicker) Chan() <-chan time.Time { return t.ch }
func (t manualTicker) Stop()                  {}

type manualClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *manualClock) Now() time.Time                 { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *manualClock) NewTicker(time.Duration) Ticker { return manualTicker{make(chan time.Time)} }
func (c *manualClock) advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return c.now
}

type network struct {
	mu        sync.Mutex
	nodes     map[uint64]*Node
	blocked   map[[2]uint64]bool
	snapshots int
}
type wire struct {
	net  *network
	from uint64
}

func (w wire) target(to uint64) (*Node, error) {
	w.net.mu.Lock()
	defer w.net.mu.Unlock()
	if w.net.blocked[[2]uint64{w.from, to}] || w.net.blocked[[2]uint64{to, w.from}] || w.net.nodes[to] == nil {
		return nil, errors.New("packet dropped")
	}
	return w.net.nodes[to], nil
}
func (w wire) RequestVote(ctx context.Context, to uint64, r RequestVoteRequest) (RequestVoteResponse, error) {
	n, e := w.target(to)
	if e != nil {
		return RequestVoteResponse{}, e
	}
	return n.RequestVote(ctx, r)
}
func (w wire) AppendEntries(ctx context.Context, to uint64, r AppendEntriesRequest) (AppendEntriesResponse, error) {
	n, e := w.target(to)
	if e != nil {
		return AppendEntriesResponse{}, e
	}
	return n.AppendEntries(ctx, r)
}
func (w wire) InstallSnapshot(ctx context.Context, to uint64, r InstallSnapshotRequest) (InstallSnapshotResponse, error) {
	n, e := w.target(to)
	if e != nil {
		return InstallSnapshotResponse{}, e
	}
	w.net.mu.Lock()
	w.net.snapshots++
	w.net.mu.Unlock()
	return n.InstallSnapshot(ctx, r)
}
func (net *network) isolate(id uint64, on bool) {
	net.mu.Lock()
	defer net.mu.Unlock()
	for other := range net.nodes {
		if other != id {
			net.blocked[[2]uint64{id, other}] = on
			net.blocked[[2]uint64{other, id}] = on
		}
	}
}
func config(id uint64) Config {
	c := Config{ID: id, ClusterID: "test", SnapshotThreshold: 4, HeartbeatInterval: 10 * time.Millisecond, ElectionTimeoutMin: 50 * time.Millisecond, ElectionTimeoutMax: 100 * time.Millisecond}
	for other := uint64(1); other <= 3; other++ {
		if other != id {
			c.Peers = append(c.Peers, Peer{ID: other, Address: fmt.Sprintf("http://node-%d:9090", other), ClientAddress: fmt.Sprintf("http://node-%d:7070", other)})
		}
	}
	return c.WithDefaults()
}
func wait(t *testing.T, condition func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		if condition() {
			return
		}
		runtime.Gosched()
	}
	t.Fatal("condition did not converge")
}
func cluster(t *testing.T, decorators ...func(uint64, Transport) Transport) (*network, *manualClock) {
	t.Helper()
	net := &network{nodes: map[uint64]*Node{}, blocked: map[[2]uint64]bool{}}
	clock := &manualClock{now: time.Unix(100, 0)}
	for id := uint64(1); id <= 3; id++ {
		var transport Transport = wire{net, id}
		for _, decorate := range decorators {
			transport = decorate(id, transport)
		}
		node, err := NewNode(config(id), Dependencies{Storage: &memoryStore{}, Machine: statemachine.New(), Transport: transport, Clock: clock, ElectionDelay: func(min, max time.Duration) time.Duration { return min }})
		if err != nil {
			t.Fatal(err)
		}
		net.nodes[id] = node
		if err = node.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(node.Stop)
	}
	t.Cleanup(func() {
		if t.Failed() {
			for id, n := range net.nodes {
				t.Logf("node %d: %+v", id, n.Status())
			}
		}
	})
	return net, clock
}
func elect(t *testing.T, net *network, clock *manualClock, id uint64) {
	t.Helper()
	// Serialize a synthetic timeout with delivery; otherwise an already in-flight
	// heartbeat can legitimately reset the deadline after advancing the fake clock.
	node := net.nodes[id]
	node.mu.Lock()
	node.campaignLocked(clock.advance(time.Second))
	node.mu.Unlock()
	wait(t, func() bool { return net.nodes[id].Status().Role == Leader && net.nodes[id].Status().Ready })
}
func put(client string, id uint64, value string) api.Command {
	return api.Command{Request: api.Request{ClientID: client, RequestID: id}, Operation: api.Put, Key: "k", Value: value}
}
func propose(t *testing.T, n *Node, c api.Command) api.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r, err := n.Propose(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestElectionReplicationPartitionAndRepair(t *testing.T) {
	net, clock := cluster(t)
	elect(t, net, clock, 1)
	first := propose(t, net.nodes[1], put("a", 1, "before"))
	wait(t, func() bool {
		return net.nodes[2].Status().LastApplied >= first.Version && net.nodes[3].Status().LastApplied >= first.Version
	})
	net.isolate(1, true)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := net.nodes[1].Propose(ctx, put("isolated", 1, "uncommitted"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("minority acknowledged: %v", err)
	}
	elect(t, net, clock, 2)
	second := propose(t, net.nodes[2], put("a", 2, "after"))
	if second.Version <= first.Version {
		t.Fatal("version regressed")
	}
	net.isolate(1, false)
	net.nodes[2].tick(clock.Now())
	wait(t, func() bool {
		return net.nodes[1].Status().LastApplied == net.nodes[2].Status().LastApplied && net.nodes[1].Status().Role == Follower
	})
	get := api.Command{Request: api.Request{ClientID: "reader", RequestID: 1}, Operation: api.Get, Key: "k"}
	if r := propose(t, net.nodes[2], get); r.Value != "after" {
		t.Fatalf("lost committed write: %+v", r)
	}
}
func TestSnapshotCatchesUpLaggingFollower(t *testing.T) {
	net, clock := cluster(t)
	elect(t, net, clock, 1)
	net.isolate(3, true)
	var last api.Result
	for id := uint64(1); id <= 16; id++ {
		last = propose(t, net.nodes[1], put("writer", id, fmt.Sprint(id)))
	}
	if net.nodes[1].Status().SnapshotIndex == 0 {
		t.Fatal("no checkpoint")
	}
	net.isolate(3, false)
	net.nodes[1].tick(clock.Now())
	wait(t, func() bool { return net.nodes[3].Status().LastApplied >= last.Version })
	net.mu.Lock()
	count := net.snapshots
	net.mu.Unlock()
	if count == 0 {
		t.Fatal("lagging follower never installed snapshot")
	}
	elect(t, net, clock, 3)
	if got := propose(t, net.nodes[3], put("writer", 16, "16")); got != last {
		t.Fatalf("snapshot lost retry result: %+v vs %+v", got, last)
	}
}
func TestCurrentTermCommitRule(t *testing.T) {
	net, _ := cluster(t)
	n := net.nodes[1]
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hard = HardState{CurrentTerm: 2, VotedFor: 1}
	n.log = []Entry{{Index: 1, Term: 1, Kind: EntryNoop}}
	n.store.(*memoryStore).state = RecoveryState{HardState: n.hard, Entries: append([]Entry(nil), n.log...)}
	n.role = Leader
	n.match[2] = 1
	n.advanceCommitLocked()
	if n.hard.CommitIndex != 0 {
		t.Fatal("committed old-term entry by counting replicas")
	}
	n.log = append(n.log, Entry{Index: 2, Term: 2, Kind: EntryNoop})
	_ = n.store.Save(n.hard, []Entry{n.log[1]})
	n.match[2] = 2
	n.advanceCommitLocked()
	if n.hard.CommitIndex != 2 {
		t.Fatal("current-term majority did not commit prefix")
	}
}
func TestVoteSurvivesRestartAndStorageFailureStopsNode(t *testing.T) {
	store := &memoryStore{}
	clock := &manualClock{now: time.Unix(100, 0)}
	net := &network{nodes: map[uint64]*Node{}, blocked: map[[2]uint64]bool{}}
	makeNode := func() *Node {
		n, err := NewNode(config(1), Dependencies{Storage: store, Machine: statemachine.New(), Transport: wire{net, 1}, Clock: clock})
		if err != nil {
			t.Fatal(err)
		}
		if err = n.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(n.Stop)
		return n
	}
	n := makeNode()
	response, err := n.RequestVote(context.Background(), RequestVoteRequest{Term: 3, CandidateID: 2})
	if err != nil || !response.VoteGranted {
		t.Fatalf("vote: %+v %v", response, err)
	}
	n.Stop()
	n = makeNode()
	response, err = n.RequestVote(context.Background(), RequestVoteRequest{Term: 3, CandidateID: 3})
	if err != nil || response.VoteGranted {
		t.Fatal("voted twice after restart")
	}
	n.mu.Lock()
	store.fail = true
	n.mu.Unlock()
	response, err = n.RequestVote(context.Background(), RequestVoteRequest{Term: 4, CandidateID: 3})
	if err == nil || response.VoteGranted || n.Status().Running {
		t.Fatal("acknowledged vote despite failed persistence")
	}
}
