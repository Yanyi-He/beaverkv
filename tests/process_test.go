//go:build process

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/client"
	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/maintenance"
	"github.com/Yanyi-He/beaverkv/internal/pki"
	"github.com/Yanyi-He/beaverkv/internal/security"
)

type processMember struct {
	configPath, logPath, binary string
	cfg                         config.File
	cmd                         *exec.Cmd
	done                        chan error
	client                      *client.Client
}

func (m *processMember) start(t *testing.T) {
	t.Helper()
	log, err := os.OpenFile(m.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	m.cmd = exec.Command(m.binary, "-config", m.configPath)
	m.cmd.Stdout = log
	m.cmd.Stderr = log
	if err = m.cmd.Start(); err != nil {
		_ = log.Close()
		t.Fatal(err)
	}
	m.done = make(chan error, 1)
	cmd := m.cmd
	done := m.done
	go func() { err := cmd.Wait(); _ = log.Close(); done <- err }()
}
func (m *processMember) crash() {
	if m.cmd == nil {
		return
	}
	_ = m.cmd.Process.Kill()
	<-m.done
	m.cmd = nil
}
func eventually(t *testing.T, description string, fn func() bool) {
	t.Helper()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	for {
		if fn() {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("timeout: %s", description)
		case <-tick.C:
		}
	}
}
func status(m *processMember) (api.NodeStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	return m.client.Status(ctx)
}
func leader(t *testing.T, members []*processMember) *processMember {
	t.Helper()
	var result *processMember
	eventually(t, "elect a ready leader", func() bool {
		for _, m := range members {
			if m.cmd == nil {
				continue
			}
			if s, err := status(m); err == nil && s.Ready {
				result = m
				return true
			}
		}
		return false
	})
	return result
}
func makeProcesses(t *testing.T, binary, root, clusterID string) ([]*processMember, *client.Client) {
	t.Helper()
	paths, err := pki.Init(root, 3, clusterID, 7070, 9070)
	if err != nil {
		t.Fatal(err)
	}
	// Reserve all six ports together so the test never accidentally selects the
	// same ephemeral port twice. Release only after every config is written.
	var reservations []net.Listener
	for range 6 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		reservations = append(reservations, l)
	}
	defer func() {
		for _, l := range reservations {
			_ = l.Close()
		}
	}()
	members := make([]*processMember, 3)
	var endpoints []string
	var configs []config.File
	for _, path := range paths {
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		configs = append(configs, cfg)
	}
	fixed := configs[0].Members
	for i := range fixed {
		fixed[i].ClientAddress = "https://" + reservations[i*2].Addr().String()
		fixed[i].Address = "https://" + reservations[i*2+1].Addr().String()
		endpoints = append(endpoints, fixed[i].ClientAddress)
	}
	tlsConfig, err := security.TLS(filepath.Join(root, "ca.crt"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	token, err := security.TokenFile(filepath.Join(root, "client.token"))
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range paths {
		cfg := configs[i]
		cfg.Members = fixed
		cfg.Listen = reservations[i*2].Addr().String()
		cfg.PeerListen = reservations[i*2+1].Addr().String()
		cfg.SnapshotThreshold = 8
		data, _ := json.Marshal(cfg)
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		sdk, err := client.New(endpoints[i], client.WithTLSConfig(tlsConfig), client.WithBearerToken(token))
		if err != nil {
			t.Fatal(err)
		}
		m := &processMember{configPath: path, logPath: filepath.Join(root, fmt.Sprintf("node-%d.log", i+1)), binary: binary, cfg: cfg, client: sdk}
		members[i] = m
		t.Cleanup(func() { m.crash(); m.client.Close() })
	}
	sdk, err := client.NewCluster(endpoints, client.WithTLSConfig(tlsConfig), client.WithBearerToken(token))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sdk.Close)
	t.Cleanup(func() {
		if t.Failed() {
			for _, m := range members {
				data, _ := os.ReadFile(m.logPath)
				t.Logf("%s:\n%s", m.logPath, data)
			}
		}
	})
	return members, sdk
}
func clusterCall(t *testing.T, sdk *client.Client, c api.Command) api.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := sdk.Do(ctx, c)
	if err != nil {
		t.Fatalf("command %+v: %v", c, err)
	}
	return r
}
func TestProcessSecureClusterCrashRecoveryAndRestore(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "beaverkv-server")
	build := exec.Command("go", "build", "-race", "-o", binary, "../cmd/server")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	members, sdk := makeProcesses(t, binary, filepath.Join(t.TempDir(), "original"), "process-original")
	for _, m := range members {
		m.start(t)
	}
	firstLeader := leader(t, members)
	// The externally exposed API is inaccessible without its bearer credential.
	tlsConfig, _ := security.TLS(members[0].cfg.CAFile, "", "")
	unauthenticated, _ := client.New(members[0].cfg.Members[0].ClientAddress, client.WithTLSConfig(tlsConfig))
	defer unauthenticated.Close()
	if _, err := unauthenticated.Status(context.Background()); err == nil {
		t.Fatal("unauthenticated status succeeded")
	}
	var laggard *processMember
	for _, m := range members {
		if m != firstLeader {
			laggard = m
			break
		}
	}
	laggard.crash()
	var original api.Result
	var lastCommand api.Command
	for id := uint64(1); id <= 20; id++ {
		lastCommand = api.Command{Request: api.Request{ClientID: "durable-writer", RequestID: id}, Operation: api.Put, Key: "durable", Value: fmt.Sprint(id)}
		original = clusterCall(t, sdk, lastCommand)
	}
	laggard.start(t)
	eventually(t, "lagging process installs snapshot and catches up", func() bool {
		s, e := status(laggard)
		return e == nil && s.SnapshotIndex > 0 && s.LastApplied >= original.Version
	})
	// Six overlapping operations are checked against an independent sequential
	// register model while the leader is SIGKILLed. Retries preserve identities.
	current := leader(t, members)
	checkConcurrentHistory(t, sdk, current.crash)
	if got := clusterCall(t, sdk, lastCommand); got != original {
		t.Fatalf("retry after failover changed result: %+v vs %+v", got, original)
	}
	current.start(t)
	leader(t, members)
	survivors := []*processMember{}
	for _, m := range members {
		if m != current {
			survivors = append(survivors, m)
		}
	}
	current.crash()
	survivors[0].crash()
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	_, err := sdk.Get(ctx, api.Request{ClientID: "minority-read", RequestID: 1}, "durable")
	cancel()
	if err == nil {
		t.Fatal("minority acknowledged a fresh read")
	}
	current.start(t)
	survivors[0].start(t)
	leader(t, members)
	for _, m := range members {
		m.crash()
	}
	for _, m := range members {
		if _, err := maintenance.Verify(m.cfg); err != nil {
			t.Fatalf("offline verify: %v", err)
		}
		m.start(t)
	}
	leader(t, members)
	read := api.Command{Request: api.Request{ClientID: "post-restart", RequestID: 1}, Operation: api.Get, Key: "durable"}
	if got := clusterCall(t, sdk, read); got.Value != "20" || got.Version != original.Version {
		t.Fatalf("full restart lost acknowledged state: %+v", got)
	}
	backup, err := sdk.Backup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err = backup.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		m.crash()
	}
	restored, newSDK := makeProcesses(t, binary, filepath.Join(t.TempDir(), "restored"), "process-restored")
	for _, m := range restored {
		if err = maintenance.Restore(m.cfg, backup); err != nil {
			t.Fatal(err)
		}
		m.start(t)
	}
	leader(t, restored)
	if got := clusterCall(t, newSDK, lastCommand); got != original {
		t.Fatalf("disaster restore lost sessions/versions: %+v vs %+v", got, original)
	}
	read.ClientID = "restored-reader"
	if got := clusterCall(t, newSDK, read); got.Value != "20" {
		t.Fatalf("restore lost data: %+v", got)
	}
}

type historyOp struct {
	start, end uint64
	command    api.Command
	result     api.Result
}

func checkConcurrentHistory(t *testing.T, sdk *client.Client, crash func()) {
	t.Helper()
	var clock atomic.Uint64
	var mu sync.Mutex
	var history []historyOp
	start := make(chan struct{})
	firstWrite := make(chan struct{}, 1)
	var workers sync.WaitGroup
	for id := range 3 {
		workers.Go(func() {
			<-start
			for requestID := uint64(1); requestID <= 2; requestID++ {
				command := api.Command{Request: api.Request{ClientID: fmt.Sprintf("history-%d", id), RequestID: requestID}, Key: "history"}
				if requestID == 1 {
					command.Operation = api.Put
					command.Value = fmt.Sprint(id)
				} else {
					command.Operation = api.Get
				}
				op := historyOp{start: clock.Add(1), command: command}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				result, err := sdk.Do(ctx, command)
				cancel()
				op.end = clock.Add(1)
				op.result = result
				if err != nil {
					t.Errorf("history operation: %v", err)
					return
				}
				mu.Lock()
				history = append(history, op)
				mu.Unlock()
				if requestID == 1 {
					select {
					case firstWrite <- struct{}{}:
					default:
					}
				}
			}
		})
	}
	close(start)
	select {
	case <-firstWrite:
		crash()
	case <-time.After(12 * time.Second):
		t.Error("no history write completed")
	}
	workers.Wait()
	if t.Failed() {
		return
	}
	if !linearizable(history, 0, "", 0) {
		data, _ := json.MarshalIndent(history, "", "  ")
		t.Fatalf("history has no sequential explanation: %s", data)
	}
}

// The model uses result versions as opaque, monotonically increasing write
// revisions; it knows nothing about Raft indexes, terms, storage, or snapshots.
func linearizable(history []historyOp, done uint64, value string, version uint64) bool {
	if done == (uint64(1)<<len(history))-1 {
		return true
	}
	for i, op := range history {
		if done&(1<<i) != 0 {
			continue
		}
		eligible := true
		for j, other := range history {
			if other.end < op.start && done&(1<<j) == 0 {
				eligible = false
				break
			}
		}
		if !eligible {
			continue
		}
		nextValue, nextVersion := value, version
		r := op.result
		if op.command.Operation == api.Put {
			if r.Code != api.OK || r.Value != op.command.Value || r.Version <= version || !r.Modified {
				continue
			}
			nextValue, nextVersion = r.Value, r.Version
		} else if r.Code != api.OK || !r.Found || r.Modified || r.Value != value || r.Version != version {
			continue
		}
		if linearizable(history, done|1<<i, nextValue, nextVersion) {
			return true
		}
	}
	return false
}
