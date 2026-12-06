package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

type NodeStatus struct {
	ID            uint64            `json:"id"`
	ClusterID     string            `json:"cluster_id"`
	Role          string            `json:"role"`
	LeaderID      uint64            `json:"leader_id"`
	Term          uint64            `json:"term"`
	CommitIndex   uint64            `json:"commit_index"`
	LastApplied   uint64            `json:"last_applied"`
	LastLogIndex  uint64            `json:"last_log_index"`
	SnapshotIndex uint64            `json:"snapshot_index"`
	Running       bool              `json:"running"`
	Ready         bool              `json:"ready"`
	Error         string            `json:"error,omitempty"`
	Members       int               `json:"members"`
	Quorum        int               `json:"quorum"`
	Pending       int               `json:"pending"`
	MatchIndex    map[uint64]uint64 `json:"match_index,omitempty"`
	Elections     uint64            `json:"elections"`
	Commits       uint64            `json:"commits"`
	RPCErrors     uint64            `json:"rpc_errors"`
}
type Snapshot struct {
	LastIncludedIndex uint64 `json:"last_included_index"`
	LastIncludedTerm  uint64 `json:"last_included_term"`
	Data              []byte `json:"data"`
}
type MemberStatus struct {
	ID      uint64      `json:"id"`
	Address string      `json:"address"`
	State   *NodeStatus `json:"state,omitempty"`
	Error   string      `json:"error,omitempty"`
}
type Backup struct {
	Format    int      `json:"format"`
	ClusterID string   `json:"cluster_id"`
	Snapshot  Snapshot `json:"snapshot"`
	Checksum  string   `json:"checksum"`
}

func (b Backup) Digest() string {
	payload, _ := json.Marshal(b.Snapshot)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
func (b Backup) Validate() error {
	if b.Format != 1 || b.ClusterID == "" || b.Snapshot.LastIncludedIndex == 0 || b.Snapshot.LastIncludedTerm == 0 || len(b.Snapshot.Data) > 128<<20 || b.Checksum != b.Digest() {
		return errors.New("invalid backup metadata or checksum")
	}
	return nil
}
