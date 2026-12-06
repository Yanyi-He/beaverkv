package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
)

func TestOperatorBackupRestoreAndOfflineVerify(t *testing.T) {
	machine := statemachine.New()
	_, err := machine.Apply(1, api.Command{Request: api.Request{ClientID: "test", RequestID: 1}, Operation: api.Put, Key: "config/quality", Value: "1080p"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := machine.Snapshot()
	backup := api.Backup{Format: 1, ClusterID: "source", Snapshot: api.Snapshot{LastIncludedIndex: 1, LastIncludedTerm: 2, Data: data}}
	backup.Checksum = backup.Digest()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/backup" {
			t.Error("incorrect backup route")
		}
		_ = json.NewEncoder(w).Encode(backup)
	}))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "backup.json")
	if err = run([]string{"backup", "-endpoints", server.URL, "-out", destination}); err != nil {
		t.Fatal(err)
	}
	if err = run([]string{"backup", "-endpoints", server.URL, "-out", destination}); err == nil {
		t.Fatal("overwrote backup")
	}
	clusterDir := filepath.Join(t.TempDir(), "restored")
	if err = run([]string{"init", "-out", clusterDir, "-cluster-id", "new-cluster", "-nodes", "1"}); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(clusterDir, "node-1.json")
	if err = run([]string{"restore", "-config", cfg, "-backup", destination}); err != nil {
		t.Fatal(err)
	}
	if err = run([]string{"verify", "-config", cfg}); err != nil {
		t.Fatal(err)
	}
}
