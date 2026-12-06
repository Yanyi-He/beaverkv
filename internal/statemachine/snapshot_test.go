package statemachine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
)

func TestSnapshotRestoresVersionsSessionsAndFailedCAS(t *testing.T) {
	machine := New()
	first := apply(t, machine, command("writer", 1, api.Put, "owner-1", 0))
	cas := command("contender", 1, api.CompareAndSwap, "owner-2", 0)
	rejected := apply(t, machine, cas)
	apply(t, machine, command("writer", 2, api.Delete, "", 0))
	if err := machine.ApplyNoop(4); err != nil {
		t.Fatal(err)
	}
	data, err := machine.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored := New()
	if err = restored.ValidateSnapshot(data, 4); err != nil {
		t.Fatal(err)
	}
	if err = restored.Restore(data); err != nil {
		t.Fatal(err)
	}
	if got := apply(t, restored, cas); got != rejected || got.Version != first.Version {
		t.Fatalf("lost original failed outcome: %+v", got)
	}
	created := apply(t, restored, command("writer", 3, api.Put, "owner-3", 0))
	if created.Version <= first.Version {
		t.Fatal("restored revision reused")
	}
	if err = restored.ValidateSnapshot(data, 2); err == nil {
		t.Fatal("accepted wrong applied index")
	}
	before, _ := restored.Snapshot()
	if err = restored.Restore([]byte(`{"format":2}`)); err == nil {
		t.Fatal("accepted incomplete snapshot")
	}
	after, _ := restored.Snapshot()
	if string(before) != string(after) {
		t.Fatal("failed restore changed live machine")
	}
}
func TestResourceRejectionCannotMutateAndIsCached(t *testing.T) {
	machine := NewWithLimits(2048, 2)
	created := apply(t, machine, command("a", 1, api.Put, "small", 0))
	huge := command("a", 2, api.Put, strings.Repeat("x", 2000), 0)
	rejected := apply(t, machine, huge)
	if rejected.Code != api.ResourceExhausted {
		t.Fatalf("oversized state admitted: %+v", rejected)
	}
	if got := apply(t, machine, huge); got != rejected {
		t.Fatal("budget failure not cached")
	}
	got := apply(t, machine, command("b", 1, api.Get, "", 0))
	if got.Value != "small" || got.Version != created.Version {
		t.Fatal("budget failure modified state")
	}
	if got := apply(t, machine, command("c", 1, api.Put, "intruder", 0)); got.Code != api.ResourceExhausted {
		t.Fatal("session limit ignored")
	}
	snapshot, _ := machine.Snapshot()
	var decoded map[string]any
	if err := json.Unmarshal(snapshot, &decoded); err != nil {
		t.Fatal(err)
	}
	if machine.logicalBytes > machine.maxBytes {
		t.Fatal("logical byte budget exceeded")
	}
}
