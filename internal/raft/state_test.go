package raft

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

func validConfig() Config {
	return Config{ID: 1, HeartbeatInterval: 100 * time.Millisecond, ElectionTimeoutMin: 500 * time.Millisecond, ElectionTimeoutMax: 900 * time.Millisecond}
}

func TestConfigValidationAndQuorum(t *testing.T) {
	for size := 1; size <= 5; size++ {
		c := validConfig()
		for id := 2; id <= size; id++ {
			c.Peers = append(c.Peers, Peer{ID: uint64(id), Address: "localhost:9000"})
		}
		if err := c.Validate(); err != nil || c.Quorum() != size/2+1 {
			t.Fatalf("size=%d, quorum=%d, err=%v", size, c.Quorum(), err)
		}
	}
	for _, mutate := range []func(*Config){
		func(c *Config) { c.ID = 0 },
		func(c *Config) { c.ElectionTimeoutMin = c.HeartbeatInterval },
		func(c *Config) { c.ElectionTimeoutMax = c.ElectionTimeoutMin },
		func(c *Config) { c.Peers = []Peer{{ID: 1, Address: "localhost:9000"}} },
		func(c *Config) { c.Peers = []Peer{{ID: 2}} },
	} {
		config := validConfig()
		mutate(&config)
		if _, err := NewNode(config); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}

func TestScaffoldFailsExplicitly(t *testing.T) {
	node, err := NewNode(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, voteErr := node.RequestVote(ctx, RequestVoteRequest{})
	_, appendErr := node.AppendEntries(ctx, AppendEntriesRequest{})
	_, proposalErr := node.Propose(ctx, api.Command{})
	_, snapshotErr := node.InstallSnapshot(ctx, InstallSnapshotRequest{})
	for _, err := range []error{node.Start(ctx), voteErr, appendErr, proposalErr, snapshotErr} {
		if !errors.Is(err, ErrNotImplemented) {
			t.Fatalf("scaffold must not acknowledge consensus: %v", err)
		}
	}
}
