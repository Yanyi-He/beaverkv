package statemachine

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
)

func command(client string, id uint64, op api.Operation, value string, expected uint64) api.Command {
	return api.Command{Request: api.Request{ClientID: client, RequestID: id}, Operation: op, Key: "jobs/video-001/owner", Value: value, ExpectedVersion: expected}
}

func apply(t *testing.T, m *Machine, c api.Command) api.Result {
	t.Helper()
	result, err := m.Apply(m.LastApplied()+1, c)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestKVLifecycleAndVersions(t *testing.T) {
	m := New()
	if got := apply(t, m, command("a", 1, api.Get, "", 0)); got.Code != api.NotFound || got.Found || got.Version != 0 {
		t.Fatalf("missing: %+v", got)
	}
	created := apply(t, m, command("a", 2, api.CompareAndSwap, "worker-1", 0))
	if created.Code != api.OK || created.Version != 2 || !created.Modified || !created.Found {
		t.Fatalf("create-if-absent: %+v", created)
	}
	if got := apply(t, m, command("a", 3, api.CompareAndSwap, "worker-2", 0)); got.Code != api.VersionMismatch || got.Version != 2 || got.Modified {
		t.Fatalf("failed CAS: %+v", got)
	}
	if got := apply(t, m, command("a", 4, api.Get, "", 0)); got.Value != "worker-1" || got.Version != 2 || got.Modified {
		t.Fatalf("read: %+v", got)
	}
	updated := apply(t, m, command("a", 5, api.CompareAndSwap, "worker-2", created.Version))
	if updated.Code != api.OK || updated.Version != 5 || updated.Value != "worker-2" {
		t.Fatalf("CAS update: %+v", updated)
	}
	deleted := apply(t, m, command("a", 6, api.Delete, "", 0))
	if deleted.Code != api.OK || deleted.Found || !deleted.Modified || deleted.Version != 6 {
		t.Fatalf("delete: %+v", deleted)
	}
	if got := apply(t, m, command("a", 7, api.Delete, "", 0)); got.Code != api.NotFound || got.Modified {
		t.Fatalf("delete absent: %+v", got)
	}
	// Empty values are present values. A recreated key must not reuse versions.
	recreated := apply(t, m, command("a", 8, api.Put, "", 0))
	if !recreated.Found || recreated.Version <= updated.Version {
		t.Fatalf("recreate: %+v", recreated)
	}
	if got := apply(t, m, command("a", 9, api.CompareAndSwap, "stale-owner", updated.Version)); got.Code != api.VersionMismatch {
		t.Fatalf("stale version accepted after delete/recreate: %+v", got)
	}
}

func TestDeduplicationAndSessionOrdering(t *testing.T) {
	m := New()
	put := command("a", 1, api.Put, "worker-1", 0)
	first := apply(t, m, put)
	if retry := apply(t, m, put); retry != first || m.LastApplied() != 2 {
		t.Fatalf("retry must return original result and consume its log index: %+v", retry)
	}
	changed := put
	changed.Value = "different"
	if got := apply(t, m, changed); got.Code != api.RequestConflict {
		t.Fatalf("same identity with different payload: %+v", got)
	}
	read := command("a", 2, api.Get, "", 0)
	oldRead := apply(t, m, read)
	apply(t, m, command("b", 1, api.Put, "worker-2", 0))
	if retry := apply(t, m, read); retry != oldRead || retry.Value != "worker-1" {
		t.Fatalf("read retry must return its original observation: %+v", retry)
	}
	if got := apply(t, m, put); got.Code != api.StaleRequest {
		t.Fatalf("old request reexecuted: %+v", got)
	}
	if got := apply(t, m, command("a", 3, api.Get, "", 0)); got.Value != "worker-2" {
		t.Fatalf("duplicate/conflicting request changed state: %+v", got)
	}
}

func TestFailedCASIsAlsoDeduplicated(t *testing.T) {
	m := New()
	created := apply(t, m, command("writer", 1, api.Put, "worker-1", 0))
	cas := command("a", 1, api.CompareAndSwap, "worker-2", 0)
	failed := apply(t, m, cas)
	apply(t, m, command("writer", 2, api.Delete, "", 0))
	if retry := apply(t, m, cas); retry != failed || retry.Version != created.Version {
		t.Fatalf("failed CAS retry was re-evaluated: %+v", retry)
	}
	if got := apply(t, m, command("reader", 1, api.Get, "", 0)); got.Code != api.NotFound {
		t.Fatalf("retry unexpectedly created key: %+v", got)
	}
}

func TestRejectsMalformedOrOutOfOrderApply(t *testing.T) {
	m := New()
	c := command("a", 1, api.Put, "worker-1", 0)
	for _, index := range []uint64{0, 2} {
		if _, err := m.Apply(index, c); !errors.Is(err, ErrOutOfOrder) || m.LastApplied() != 0 {
			t.Fatalf("index %d: %v, lastApplied=%d", index, err, m.LastApplied())
		}
	}
	invalid := c
	invalid.Key = ""
	if _, err := m.Apply(1, invalid); err == nil || m.LastApplied() != 0 {
		t.Fatal("invalid command consumed an index")
	}
	apply(t, m, c)
	if _, err := m.Apply(1, c); !errors.Is(err, ErrOutOfOrder) {
		t.Fatalf("reapplied same log index: %v", err)
	}
}

func TestReplayIsDeterministic(t *testing.T) {
	a, b := New(), New()
	commands := []api.Command{
		command("a", 1, api.Put, "worker-1", 0),
		command("a", 1, api.Put, "worker-1", 0),
		command("b", 1, api.Get, "", 0),
		command("c", 1, api.CompareAndSwap, "worker-2", 1),
		command("b", 1, api.Get, "", 0),
		command("c", 2, api.Delete, "", 0),
	}
	for _, c := range commands {
		left, right := apply(t, a, c), apply(t, b, c)
		if left != right {
			t.Fatalf("different replay result: %+v vs %+v", left, right)
		}
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("identical command streams produced different states")
	}
}
