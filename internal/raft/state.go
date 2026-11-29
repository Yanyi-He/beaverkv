// Package raft defines the hand-written Raft core's contracts. The algorithms
// are deliberately left as exercises; every executable stub fails explicitly.
package raft

import (
	"errors"
	"fmt"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

var ErrNotImplemented = errors.New("raft core is not implemented")

type Role string

const (
	Follower  Role = "follower"
	Candidate Role = "candidate"
	Leader    Role = "leader"
)

// HardState must reach durable storage before acknowledging an RPC or vote.
// VotedFor=0 means no vote in CurrentTerm; real node IDs must be positive.
type HardState struct {
	CurrentTerm uint64
	VotedFor    uint64
}

type EntryKind uint8

const (
	EntryCommand EntryKind = 1
	EntryNoop    EntryKind = 2
)

type Entry struct {
	Index   uint64
	Term    uint64
	Kind    EntryKind
	Command api.Command // ignored for EntryNoop
}

// VolatileState is rebuilt after restart. nextIndex/matchIndex exist only on a
// leader and are NOT substitutes for durable log storage.
type VolatileState struct {
	Role        Role
	LeaderID    uint64
	CommitIndex uint64
	LastApplied uint64
	NextIndex   map[uint64]uint64
	MatchIndex  map[uint64]uint64
}

type Peer struct {
	ID      uint64
	Address string
}

// Config describes fixed membership. Dynamic membership is outside v0.1 scope.
type Config struct {
	ID                 uint64
	Peers              []Peer // excludes self
	HeartbeatInterval  time.Duration
	ElectionTimeoutMin time.Duration
	ElectionTimeoutMax time.Duration
}

func (c Config) Validate() error {
	if c.ID == 0 {
		return fmt.Errorf("node ID must be positive")
	}
	if c.HeartbeatInterval <= 0 || c.ElectionTimeoutMin <= c.HeartbeatInterval || c.ElectionTimeoutMax <= c.ElectionTimeoutMin {
		return fmt.Errorf("require 0 < heartbeat < election-min < election-max")
	}
	seen := map[uint64]bool{c.ID: true}
	for _, peer := range c.Peers {
		if peer.ID == 0 || seen[peer.ID] || peer.Address == "" {
			return fmt.Errorf("peers need unique positive IDs excluding self, and nonempty addresses")
		}
		seen[peer.ID] = true
	}
	return nil
}

func (c Config) Quorum() int { return (len(c.Peers)+1)/2 + 1 }

type Node struct {
	config Config
}

func NewNode(config Config) (*Node, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	config.Peers = append([]Peer(nil), config.Peers...)
	return &Node{config: config}, nil
}
