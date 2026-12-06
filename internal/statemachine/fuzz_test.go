package statemachine

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
)

func FuzzDeterministicSnapshotReplay(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 2, 0, 1, 3, 0, 2})
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 256 {
			return
		}
		left, right := New(), New()
		operations := []api.Operation{api.Put, api.Get, api.Delete, api.CompareAndSwap}
		for i, b := range input {
			command := api.Command{Request: api.Request{ClientID: "fuzz", RequestID: uint64(i + 1)}, Operation: operations[b%4], Key: "key"}
			if command.Operation == api.Put || command.Operation == api.CompareAndSwap {
				command.Value = hex.EncodeToString([]byte{b})
			}
			if command.Operation == api.CompareAndSwap {
				command.ExpectedVersion = uint64(b / 4)
			}
			a, err := left.Apply(uint64(i+1), command)
			if err != nil {
				t.Fatal(err)
			}
			b, err := right.Apply(uint64(i+1), command)
			if err != nil || a != b {
				t.Fatal("nondeterministic result")
			}
		}
		a, _ := left.Snapshot()
		b, _ := right.Snapshot()
		if !bytes.Equal(a, b) {
			t.Fatal("nondeterministic snapshot")
		}
		restored := New()
		if err := restored.Restore(a); err != nil {
			t.Fatal(err)
		}
		roundTrip, _ := restored.Snapshot()
		if !bytes.Equal(a, roundTrip) {
			t.Fatal("snapshot roundtrip changed state")
		}
	})
}
