package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yanyi-He/beaverkv/internal/raft"
)

func FuzzWALRecovery(f *testing.F) {
	var valid bytes.Buffer
	valid.WriteString(magic)
	_ = writeBatch(&valid, batch{HardState: raft.HardState{CurrentTerm: 1}, Entries: []raft.Entry{entry(1, 1)}})
	f.Add(valid.Bytes())
	f.Add([]byte(magic))
	f.Add([]byte("corrupt"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "wal"), data, 0600); err != nil {
			t.Fatal(err)
		}
		wal, err := OpenWAL(dir)
		if err == nil {
			defer wal.Close()
			state, err := wal.Load()
			if err != nil {
				t.Fatal(err)
			}
			if err = validate(state); err != nil {
				t.Fatalf("loaded invalid state: %v", err)
			}
		}
	})
}
