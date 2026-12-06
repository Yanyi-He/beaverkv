package maintenance

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/pki"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
)

func TestRestoreRejectsUnsafeTargetsAndCorruptBackups(t *testing.T) {
	paths, err := pki.Init(filepath.Join(t.TempDir(), "secure"), 1, "new-cluster", 7070, 9070)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	machine := statemachine.New()
	_, err = machine.Apply(1, api.Command{Request: api.Request{ClientID: "source", RequestID: 1}, Operation: api.Put, Key: "k", Value: "v"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := machine.Snapshot()
	backup := api.Backup{Format: 1, ClusterID: "old-cluster", Snapshot: api.Snapshot{LastIncludedIndex: 1, LastIncludedTerm: 2, Data: data}}
	backup.Checksum = backup.Digest()
	same := cfg
	same.ClusterID = backup.ClusterID
	if err = Restore(same, backup); err == nil {
		t.Fatal("restored into old cluster identity")
	}
	corrupt := backup
	corrupt.Checksum = "bad"
	if err = Restore(cfg, corrupt); err == nil {
		t.Fatal("accepted corrupt backup")
	}
	if err = Restore(cfg, backup); err != nil {
		t.Fatal(err)
	}
	if err = Restore(cfg, backup); err == nil {
		t.Fatal("overwrote a populated data directory")
	}
	status, err := Verify(cfg)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(status)
	if status["last_applied"] != uint64(1) {
		t.Fatalf("restore replay: %s", encoded)
	}
}
