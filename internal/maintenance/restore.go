package maintenance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/raft"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
	"github.com/Yanyi-He/beaverkv/internal/storage"
)

func Restore(cfg config.File, backup api.Backup) error {
	if err := backup.Validate(); err != nil {
		return err
	}
	if cfg.ClusterID == backup.ClusterID {
		return errors.New("disaster restore requires a NEW cluster ID")
	}
	rc, err := cfg.Raft()
	if err != nil {
		return err
	}
	if entries, err := os.ReadDir(cfg.DataDir); err == nil && len(entries) > 0 {
		return errors.New("restore destination must be empty")
	}
	machine := statemachine.NewWithLimits(rc.MaxStateBytes, rc.MaxSessions)
	if err = machine.ValidateSnapshot(backup.Snapshot.Data, backup.Snapshot.LastIncludedIndex); err != nil {
		return err
	}
	wal, err := storage.OpenWAL(cfg.DataDir)
	if err != nil {
		return err
	}
	defer wal.Close()
	if err = wal.Bind(fmt.Sprintf("%s/node/%d", rc.Fingerprint(), rc.ID)); err != nil {
		return err
	}
	snapshot := raft.Snapshot{LastIncludedIndex: backup.Snapshot.LastIncludedIndex, LastIncludedTerm: backup.Snapshot.LastIncludedTerm, Data: backup.Snapshot.Data}
	return wal.Compact(snapshot, raft.HardState{CurrentTerm: snapshot.LastIncludedTerm, CommitIndex: snapshot.LastIncludedIndex}, nil)
}
func ReadBackup(path string) (api.Backup, error) {
	var backup api.Backup
	info, err := os.Stat(path)
	if err != nil {
		return backup, err
	}
	if info.Size() > 180<<20 {
		return backup, errors.New("backup file too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return backup, err
	}
	if err = json.Unmarshal(data, &backup); err != nil {
		return backup, err
	}
	return backup, backup.Validate()
}
func Verify(cfg config.File) (map[string]any, error) {
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "identity.json")); err != nil {
		return nil, fmt.Errorf("verify requires an existing initialized directory: %w", err)
	}
	rc, err := cfg.Raft()
	if err != nil {
		return nil, err
	}
	wal, err := storage.OpenWAL(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	defer wal.Close()
	if err = wal.Bind(fmt.Sprintf("%s/node/%d", rc.Fingerprint(), rc.ID)); err != nil {
		return nil, err
	}
	state, err := wal.Load()
	if err != nil {
		return nil, err
	}
	machine := statemachine.NewWithLimits(rc.MaxStateBytes, rc.MaxSessions)
	if state.Snapshot != nil {
		if err = machine.ValidateSnapshot(state.Snapshot.Data, state.Snapshot.LastIncludedIndex); err != nil {
			return nil, err
		}
		if err = machine.Restore(state.Snapshot.Data); err != nil {
			return nil, err
		}
	}
	for _, e := range state.Entries {
		if e.Index > state.HardState.CommitIndex {
			break
		}
		if e.Kind == raft.EntryNoop {
			err = machine.ApplyNoop(e.Index)
		} else {
			_, err = machine.Apply(e.Index, e.Command)
		}
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"verified": true, "node_id": rc.ID, "term": state.HardState.CurrentTerm, "commit_index": state.HardState.CommitIndex, "last_applied": machine.LastApplied(), "retained_entries": len(state.Entries)}, nil
}
func WriteBackup(path string, backup api.Backup) error {
	if err := backup.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".beaverkv-backup-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	data, err := json.Marshal(backup)
	if err != nil {
		return err
	}
	if _, err = temp.Write(append(data, '\n')); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = os.Link(temp.Name(), path); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
