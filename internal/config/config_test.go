package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yanyi-He/beaverkv/internal/raft"
)

func TestStrictConfigurationAndRelativePaths(t *testing.T) {
	cfg := File{ID: 1, ClusterID: "config-test", Listen: "127.0.0.1:7071", PeerListen: "127.0.0.1:9091", DataDir: "data", Members: []raft.Peer{{ID: 1, Address: "http://127.0.0.1:9091", ClientAddress: "http://127.0.0.1:7071"}}, InsecureDev: true}
	path := filepath.Join(t.TempDir(), "node.json")
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(cfg)
	write(data)
	loaded, err := Load(path)
	if err != nil || loaded.DataDir != filepath.Join(filepath.Dir(path), "data") {
		t.Fatalf("relative path resolution: %+v %v", loaded, err)
	}
	write(append(data, []byte(" {}")...))
	if _, err = Load(path); err == nil {
		t.Fatal("accepted trailing JSON")
	}
	write([]byte(`{"unknown":true}`))
	if _, err = Load(path); err == nil {
		t.Fatal("accepted unknown configuration")
	}
	for _, mutate := range []func(*File){func(c *File) { c.ID = 2 }, func(c *File) { c.InsecureDev = false }, func(c *File) { c.Heartbeat = "-1s" }, func(c *File) { c.PeerListen = c.Listen }, func(c *File) { c.Members = append(c.Members, c.Members[0]) }} {
		test := cfg
		mutate(&test)
		data, _ = json.Marshal(test)
		write(data)
		if _, err = Load(path); err == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
}
