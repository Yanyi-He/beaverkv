// Package config loads strict, versioned node configuration. File paths are
// relative to the configuration file, never the caller's working directory.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yanyi-He/beaverkv/internal/raft"
)

type File struct {
	ID                uint64      `json:"id"`
	ClusterID         string      `json:"cluster_id"`
	Listen            string      `json:"listen"`
	PeerListen        string      `json:"peer_listen"`
	DataDir           string      `json:"data_dir"`
	Members           []raft.Peer `json:"members"`
	InsecureDev       bool        `json:"insecure_dev"`
	CAFile            string      `json:"ca_file"`
	CertFile          string      `json:"cert_file"`
	KeyFile           string      `json:"key_file"`
	ClientTokenFile   string      `json:"client_token_file"`
	PeerTokenFile     string      `json:"peer_token_file"`
	Heartbeat         string      `json:"heartbeat,omitempty"`
	ElectionMin       string      `json:"election_min,omitempty"`
	ElectionMax       string      `json:"election_max,omitempty"`
	RPCTimeout        string      `json:"rpc_timeout,omitempty"`
	RequestTimeout    string      `json:"request_timeout,omitempty"`
	SnapshotThreshold uint64      `json:"snapshot_threshold,omitempty"`
	MaxPending        int         `json:"max_pending,omitempty"`
	MaxUncommitted    int         `json:"max_uncommitted,omitempty"`
	MaxStateBytes     int         `json:"max_state_bytes,omitempty"`
	MaxSessions       int         `json:"max_sessions,omitempty"`
}

func Load(path string) (File, error) {
	var c File
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return c, err
	}
	if info.Size() > 1<<20 {
		return c, errors.New("configuration exceeds 1 MiB")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 1<<20))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&c); err != nil {
		return c, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return c, errors.New("trailing configuration data")
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return c, err
	}
	for _, p := range []*string{&c.DataDir, &c.CAFile, &c.CertFile, &c.KeyFile, &c.ClientTokenFile, &c.PeerTokenFile} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	if _, err = c.Raft(); err != nil {
		return c, err
	}
	return c, nil
}
func duration(raw string, fallback time.Duration) (time.Duration, error) {
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid positive duration %q", raw)
	}
	return d, nil
}
func (c File) Timeout() (time.Duration, error) { return duration(c.RequestTimeout, 5*time.Second) }
func (c File) Raft() (raft.Config, error) {
	r := raft.Config{ID: c.ID, ClusterID: c.ClusterID, SnapshotThreshold: c.SnapshotThreshold, MaxPending: c.MaxPending, MaxUncommitted: c.MaxUncommitted, MaxStateBytes: c.MaxStateBytes, MaxSessions: c.MaxSessions}.WithDefaults()
	var err error
	for _, p := range []struct {
		raw    string
		target *time.Duration
	}{{c.Heartbeat, &r.HeartbeatInterval}, {c.ElectionMin, &r.ElectionTimeoutMin}, {c.ElectionMax, &r.ElectionTimeoutMax}, {c.RPCTimeout, &r.RPCTimeout}} {
		*p.target, err = duration(p.raw, *p.target)
		if err != nil {
			return r, err
		}
	}
	if c.Listen == "" || c.PeerListen == "" || c.Listen == c.PeerListen || c.DataDir == "" || len(c.Members) < 1 || len(c.Members) > 9 {
		return r, errors.New("distinct client/peer listeners, data_dir, and 1..9 fixed members required")
	}
	self := false
	addresses := map[string]bool{}
	ids := map[uint64]bool{}
	for _, p := range c.Members {
		if p.ID == 0 || ids[p.ID] || !raft.ValidOrigin(p.Address) || !raft.ValidOrigin(p.ClientAddress) || addresses[p.Address] || addresses[p.ClientAddress] || p.Address == p.ClientAddress {
			return r, errors.New("members require unique IDs and valid distinct peer/client origins")
		}
		ids[p.ID] = true
		addresses[p.Address] = true
		addresses[p.ClientAddress] = true
		scheme := "https://"
		if c.InsecureDev {
			scheme = "http://"
		}
		if !strings.HasPrefix(p.Address, scheme) || !strings.HasPrefix(p.ClientAddress, scheme) {
			return r, errors.New("member scheme must match TLS/insecure_dev mode")
		}
		if p.ID == c.ID {
			self = true
		} else {
			r.Peers = append(r.Peers, p)
		}
	}
	if !self {
		return r, errors.New("self ID missing from members")
	}
	if !c.InsecureDev && (c.CAFile == "" || c.CertFile == "" || c.KeyFile == "" || c.ClientTokenFile == "" || c.PeerTokenFile == "") {
		return r, errors.New("TLS cert/key/CA and distinct client/peer token files required; insecure_dev is for disposable networks only")
	}
	if _, err = c.Timeout(); err != nil {
		return r, err
	}
	return r, r.Validate()
}
