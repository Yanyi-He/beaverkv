package storage

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/raft"
)

func entry(index, term uint64) raft.Entry {
	return raft.Entry{Index: index, Term: term, Kind: raft.EntryCommand, Command: api.Command{Request: api.Request{ClientID: "writer", RequestID: index}, Operation: api.Put, Key: "key", Value: "value"}}
}
func open(t *testing.T, dir string) WAL {
	t.Helper()
	w, err := OpenWAL(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}
func TestWALRecoveryCommitAndSuffix(t *testing.T) {
	dir := t.TempDir()
	w := open(t, dir)
	if err := w.Bind("node-1/cluster-a"); err != nil {
		t.Fatal(err)
	}
	for _, b := range []batch{{HardState: raft.HardState{CurrentTerm: 1, VotedFor: 1}, Entries: []raft.Entry{entry(1, 1), entry(2, 1)}}, {HardState: raft.HardState{CurrentTerm: 2, VotedFor: 2, CommitIndex: 1}, Entries: []raft.Entry{entry(2, 2)}}} {
		if err := w.Save(b.HardState, b.Entries); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := w.Load()
	_ = w.Close()
	reopened := open(t, dir)
	after, err := reopened.Load()
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("recovery: %+v, %v", after, err)
	}
	if err = reopened.Bind("other-node"); err == nil {
		t.Fatal("adopted another identity")
	}
	if err = reopened.Save(raft.HardState{CurrentTerm: 2, VotedFor: 1, CommitIndex: 1}, nil); err == nil {
		t.Fatal("changed same-term vote")
	}
	if err = reopened.Save(raft.HardState{CurrentTerm: 3, CommitIndex: 1}, []raft.Entry{entry(1, 3)}); err == nil {
		t.Fatal("overwrote committed entry")
	}
}
func TestWALLockAndTornTail(t *testing.T) {
	dir := t.TempDir()
	w := open(t, dir)
	if _, err := OpenWAL(dir); err == nil {
		t.Fatal("directory acquired twice")
	}
	if err := w.Save(raft.HardState{CurrentTerm: 1}, []raft.Entry{entry(1, 1)}); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	path := filepath.Join(dir, "wal")
	before, _ := os.Stat(path)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte{0, 1, 2, 3, 4})
	_ = f.Close()
	reopened := open(t, dir)
	got, _ := reopened.Load()
	if len(got.Entries) != 1 {
		t.Fatal("lost complete frame")
	}
	after, _ := os.Stat(path)
	if after.Size() != before.Size() {
		t.Fatal("torn tail not truncated")
	}
}
func TestWALCorruptionFailsClosed(t *testing.T) {
	for _, offset := range []int64{8, 12, 24} {
		t.Run(string(rune('a'+offset)), func(t *testing.T) {
			dir := t.TempDir()
			w := open(t, dir)
			_ = w.Save(raft.HardState{CurrentTerm: 1}, []raft.Entry{entry(1, 1)})
			_ = w.Close()
			path := filepath.Join(dir, "wal")
			data, _ := os.ReadFile(path)
			data[offset] ^= 0x20
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenWAL(dir); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("expected corruption at %d, got %v", offset, err)
			}
		})
	}
}
func TestAtomicCheckpointAndRetainedSuffix(t *testing.T) {
	dir := t.TempDir()
	w := open(t, dir)
	hard := raft.HardState{CurrentTerm: 3, VotedFor: 1, CommitIndex: 2}
	if err := w.Save(hard, []raft.Entry{entry(1, 1), entry(2, 2), entry(3, 3)}); err != nil {
		t.Fatal(err)
	}
	snapshot := raft.Snapshot{LastIncludedIndex: 1, LastIncludedTerm: 1, Data: []byte("opaque state")}
	if err := w.Compact(snapshot, hard, []raft.Entry{entry(2, 2), entry(3, 3)}); err != nil {
		t.Fatal(err)
	}
	before, _ := w.Load()
	_ = w.Close()
	after, err := open(t, dir).Load()
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("checkpoint recovery: %+v %v", after, err)
	}
}
