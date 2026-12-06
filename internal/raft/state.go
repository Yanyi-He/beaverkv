// Package raft implements fixed-membership Raft. Protocol state, durable IO,
// and deterministic application are serialized by Node.mu. Network IO never
// runs under that lock. One worker per peer bounds replication concurrency.
package raft

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

var (
	ErrStopped    = errors.New("raft node stopped")
	ErrOverloaded = errors.New("raft proposal capacity exceeded")
)

type NotLeaderError struct{ LeaderID uint64 }

func (e *NotLeaderError) Error() string { return fmt.Sprintf("not leader (leader_id=%d)", e.LeaderID) }

type Role = string

const (
	Follower  Role = "follower"
	Candidate Role = "candidate"
	Leader    Role = "leader"
)

type HardState struct {
	CurrentTerm uint64 `json:"term"`
	VotedFor    uint64 `json:"voted_for"`
	CommitIndex uint64 `json:"commit_index"`
}
type EntryKind uint8

const (
	EntryCommand EntryKind = 1
	EntryNoop    EntryKind = 2
)

type Entry struct {
	Index   uint64      `json:"index"`
	Term    uint64      `json:"term"`
	Kind    EntryKind   `json:"kind"`
	Command api.Command `json:"command"`
}
type Snapshot struct {
	LastIncludedIndex uint64 `json:"last_included_index"`
	LastIncludedTerm  uint64 `json:"last_included_term"`
	Data              []byte `json:"data"`
}
type RecoveryState struct {
	HardState HardState `json:"hard_state"`
	Entries   []Entry   `json:"entries"`
	Snapshot  *Snapshot `json:"snapshot,omitempty"`
}
type Storage interface {
	Load() (RecoveryState, error)
	Save(HardState, []Entry) error
	Compact(Snapshot, HardState, []Entry) error
}
type StateMachine interface {
	Apply(uint64, api.Command) (api.Result, error)
	ApplyNoop(uint64) error
	LastApplied() uint64
	Snapshot() ([]byte, error)
	ValidateSnapshot([]byte, uint64) error
	Restore([]byte) error
}
type Peer struct {
	ID            uint64 `json:"id"`
	Address       string `json:"address"`
	ClientAddress string `json:"client_address"`
}
type Config struct {
	ID                 uint64
	ClusterID          string
	Peers              []Peer // excludes self; offline members still count toward quorum
	HeartbeatInterval  time.Duration
	ElectionTimeoutMin time.Duration
	ElectionTimeoutMax time.Duration
	RPCTimeout         time.Duration
	SnapshotThreshold  uint64
	MaxPending         int
	MaxUncommitted     int
	MaxStateBytes      int
	MaxSessions        int
}

func (c Config) WithDefaults() Config {
	if c.HeartbeatInterval == 0 {
		c.HeartbeatInterval = 100 * time.Millisecond
	}
	if c.ElectionTimeoutMin == 0 {
		c.ElectionTimeoutMin = 800 * time.Millisecond
	}
	if c.ElectionTimeoutMax == 0 {
		c.ElectionTimeoutMax = 1500 * time.Millisecond
	}
	if c.RPCTimeout == 0 {
		c.RPCTimeout = 500 * time.Millisecond
	}
	if c.SnapshotThreshold == 0 {
		c.SnapshotThreshold = 256
	}
	if c.MaxPending == 0 {
		c.MaxPending = 256
	}
	if c.MaxUncommitted == 0 {
		c.MaxUncommitted = 512
	}
	if c.MaxStateBytes == 0 {
		c.MaxStateBytes = 16 << 20
	}
	if c.MaxSessions == 0 {
		c.MaxSessions = 10000
	}
	return c
}
func (c Config) Validate() error {
	if c.ID == 0 || c.ClusterID == "" || len(c.ClusterID) > 128 {
		return errors.New("positive node ID and cluster ID (1..128 bytes) required")
	}
	if c.HeartbeatInterval <= 0 || c.ElectionTimeoutMin < 3*c.HeartbeatInterval || c.ElectionTimeoutMax <= c.ElectionTimeoutMin || c.RPCTimeout <= 0 {
		return errors.New("require heartbeat > 0, election-min >= 3*heartbeat, election-max > election-min, rpc-timeout > 0")
	}
	if c.MaxPending < 1 || c.MaxUncommitted < c.MaxPending || c.MaxStateBytes < 1<<20 || c.MaxStateBytes > 16<<20 || c.MaxSessions < 1 || c.MaxSessions > 100000 {
		return errors.New("invalid resource limits (state budget 1..16 MiB)")
	}
	seen := map[uint64]bool{c.ID: true}
	addresses := map[string]bool{}
	for _, p := range c.Peers {
		if p.ID == 0 || seen[p.ID] || !ValidOrigin(p.Address) || !ValidOrigin(p.ClientAddress) || addresses[p.Address] {
			return fmt.Errorf("invalid or duplicate peer %d", p.ID)
		}
		seen[p.ID] = true
		addresses[p.Address] = true
	}
	return nil
}
func ValidOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.RawPath == "" && (u.Path == "" || u.Path == "/")
}
func (c Config) Quorum() int { return (len(c.Peers)+1)/2 + 1 }

// Fingerprint binds protocol, cluster, membership, and deterministic limits.
// In-place membership and policy changes are deliberately unsupported.
func (c Config) Fingerprint() string {
	ids := []uint64{c.ID}
	for _, p := range c.Peers {
		ids = append(ids, p.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	b, _ := json.Marshal(struct {
		Protocol        int
		Cluster         string
		Members         []uint64
		Bytes, Sessions int
	}{2, c.ClusterID, ids, c.MaxStateBytes, c.MaxSessions})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type Ticker interface {
	Chan() <-chan time.Time
	Stop()
}
type Clock interface {
	Now() time.Time
	NewTicker(time.Duration) Ticker
}
type wallClock struct{}
type wallTicker struct{ *time.Ticker }

func (wallClock) Now() time.Time                   { return time.Now() }
func (wallClock) NewTicker(d time.Duration) Ticker { return wallTicker{time.NewTicker(d)} }
func (t wallTicker) Chan() <-chan time.Time        { return t.C }

type Dependencies struct {
	Storage       Storage
	Machine       StateMachine
	Transport     Transport
	Clock         Clock
	ElectionDelay func(time.Duration, time.Duration) time.Duration
}
type proposalResult struct {
	result api.Result
	err    error
}
type Node struct {
	mu                            sync.Mutex
	config                        Config
	store                         Storage
	machine                       StateMachine
	transport                     Transport
	clock                         Clock
	electionDelay                 func(time.Duration, time.Duration) time.Duration
	hard                          HardState
	log                           []Entry
	snapshot                      Snapshot
	role                          Role
	leaderID                      uint64
	next, match                   map[uint64]uint64
	contacts                      map[uint64]time.Time
	votes                         map[uint64]bool
	deadline, leaderSince         time.Time
	pending                       map[uint64]chan proposalResult
	wake                          map[uint64]chan struct{}
	running                       bool
	started                       bool
	fatal                         error
	ctx                           context.Context
	cancel                        context.CancelFunc
	wg                            sync.WaitGroup
	commits, elections, rpcErrors uint64
}

func NewNode(config Config, deps Dependencies) (*Node, error) {
	config = config.WithDefaults()
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if deps.Storage == nil || deps.Machine == nil || (len(config.Peers) > 0 && deps.Transport == nil) {
		return nil, errors.New("storage, state machine, and peer transport required")
	}
	if deps.Clock == nil {
		deps.Clock = wallClock{}
	}
	if deps.ElectionDelay == nil {
		deps.ElectionDelay = func(min, max time.Duration) time.Duration { return min + time.Duration(rand.Int64N(int64(max-min))) }
	}
	config.Peers = append([]Peer(nil), config.Peers...)
	n := &Node{config: config, store: deps.Storage, machine: deps.Machine, transport: deps.Transport, clock: deps.Clock, electionDelay: deps.ElectionDelay, role: Follower, next: map[uint64]uint64{}, match: map[uint64]uint64{}, contacts: map[uint64]time.Time{}, pending: map[uint64]chan proposalResult{}, wake: map[uint64]chan struct{}{}}
	recovered, err := deps.Storage.Load()
	if err != nil {
		return nil, err
	}
	n.hard = recovered.HardState
	n.log = append([]Entry(nil), recovered.Entries...)
	if recovered.Snapshot != nil {
		n.snapshot = *recovered.Snapshot
		if err = n.machine.ValidateSnapshot(n.snapshot.Data, n.snapshot.LastIncludedIndex); err != nil {
			return nil, err
		}
		if err = n.machine.Restore(n.snapshot.Data); err != nil {
			return nil, err
		}
	}
	if err = n.validateRecovery(); err != nil {
		return nil, err
	}
	if err = n.applyLocked(); err != nil {
		return nil, err
	}
	return n, nil
}
func (n *Node) validateRecovery() error {
	index, term := n.snapshot.LastIncludedIndex, n.snapshot.LastIncludedTerm
	for _, e := range n.log {
		if e.Index != index+1 || e.Term < term || e.Term == 0 || e.Term > n.hard.CurrentTerm {
			return errors.New("invalid recovered log")
		}
		if e.Kind == EntryCommand {
			if err := e.Command.Validate(); err != nil {
				return err
			}
		} else if e.Kind != EntryNoop {
			return errors.New("unknown entry kind")
		}
		index, term = e.Index, e.Term
	}
	if n.hard.CommitIndex < n.snapshot.LastIncludedIndex || n.hard.CommitIndex > index || n.hard.CurrentTerm < term {
		return errors.New("invalid recovered commit/term")
	}
	if n.hard.VotedFor != 0 && !n.member(n.hard.VotedFor) {
		return errors.New("recovered vote outside membership")
	}
	return nil
}
func (n *Node) member(id uint64) bool {
	if id == n.config.ID {
		return true
	}
	for _, p := range n.config.Peers {
		if p.ID == id {
			return true
		}
	}
	return false
}
func (n *Node) lastIndex() uint64 { return n.snapshot.LastIncludedIndex + uint64(len(n.log)) }
func (n *Node) term(index uint64) (uint64, bool) {
	if index == n.snapshot.LastIncludedIndex {
		return n.snapshot.LastIncludedTerm, true
	}
	if index < n.snapshot.LastIncludedIndex || index > n.lastIndex() {
		return 0, false
	}
	return n.log[index-n.snapshot.LastIncludedIndex-1].Term, true
}
func (n *Node) entry(index uint64) Entry { return n.log[index-n.snapshot.LastIncludedIndex-1] }
func (n *Node) resetDeadline(now time.Time) {
	n.deadline = now.Add(n.electionDelay(n.config.ElectionTimeoutMin, n.config.ElectionTimeoutMax))
}
func (n *Node) failLocked(err error) error {
	n.fatal = err
	n.running = false
	n.role = Follower
	n.leaderID = 0
	n.rejectPendingLocked(err)
	if n.cancel != nil {
		n.cancel()
	}
	return err
}
func (n *Node) rejectPendingLocked(err error) {
	for i, ch := range n.pending {
		ch <- proposalResult{err: err}
		delete(n.pending, i)
	}
}
func (n *Node) saveLocked(hard HardState, entries []Entry) error {
	if err := n.store.Save(hard, entries); err != nil {
		return n.failLocked(fmt.Errorf("durable save: %w", err))
	}
	n.hard = hard
	return nil
}
func (n *Node) stepDownLocked(term, leader uint64) error {
	if term > n.hard.CurrentTerm {
		h := n.hard
		h.CurrentTerm = term
		h.VotedFor = 0
		if err := n.saveLocked(h, nil); err != nil {
			return err
		}
	}
	n.role = Follower
	n.leaderID = leader
	n.rejectPendingLocked(&NotLeaderError{leader})
	return nil
}
func (n *Node) availableLocked() error {
	if n.fatal != nil {
		return n.fatal
	}
	if !n.running {
		return ErrStopped
	}
	return nil
}

type Status = api.NodeStatus

func (n *Node) Status() Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	s := Status{ID: n.config.ID, ClusterID: n.config.ClusterID, Role: n.role, LeaderID: n.leaderID, Term: n.hard.CurrentTerm, CommitIndex: n.hard.CommitIndex, LastApplied: n.machine.LastApplied(), LastLogIndex: n.lastIndex(), SnapshotIndex: n.snapshot.LastIncludedIndex, Running: n.running, Members: len(n.config.Peers) + 1, Quorum: n.config.Quorum(), Pending: len(n.pending), Elections: n.elections, Commits: n.commits, RPCErrors: n.rpcErrors}
	committedTerm, _ := n.term(n.hard.CommitIndex)
	s.Ready = n.running && n.role == Leader && n.quorumRecentLocked(n.clock.Now()) && committedTerm == n.hard.CurrentTerm
	if n.fatal != nil {
		s.Error = n.fatal.Error()
	}
	if n.role == Leader {
		s.MatchIndex = map[uint64]uint64{n.config.ID: n.lastIndex()}
		for k, v := range n.match {
			s.MatchIndex[k] = v
		}
	}
	return s
}
func (n *Node) LeaderAddress(id uint64) string {
	for _, p := range n.config.Peers {
		if p.ID == id {
			return p.ClientAddress
		}
	}
	return ""
}
