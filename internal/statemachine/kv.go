// Package statemachine implements deterministic, ordered KV command execution.
// Its caller must serialize Apply and pass only committed entries once Raft is
// connected. The standalone development adapter supplies local indexes instead.
package statemachine

import (
	"errors"
	"fmt"

	"github.com/Yanyi-He/beaverkv/api"
)

var ErrOutOfOrder = errors.New("state machine index must immediately follow lastApplied")

type record struct {
	value   string
	version uint64
}

// Machine has no clock, randomness, disk IO, or network IO. It is intentionally
// not safe for concurrent use; a single apply loop owns it.
type Machine struct {
	values      map[string]record
	sessions    map[string]session
	lastApplied uint64
}

func New() *Machine {
	return &Machine{values: make(map[string]record), sessions: make(map[string]session)}
}

func (m *Machine) LastApplied() uint64 { return m.lastApplied }

// Apply consumes every valid index, even for duplicate requests and failed CAS.
// Structural errors indicate a caller/log bug and leave the machine unchanged.
func (m *Machine) Apply(index uint64, c api.Command) (api.Result, error) {
	if index == 0 || index != m.lastApplied+1 {
		return api.Result{}, fmt.Errorf("%w: got %d, lastApplied=%d", ErrOutOfOrder, index, m.lastApplied)
	}
	if err := c.Validate(); err != nil {
		return api.Result{}, err
	}
	m.lastApplied = index
	if result, found := m.previous(c); found {
		return result, nil
	}
	result := m.execute(index, c)
	m.sessions[c.ClientID] = session{command: c, result: result}
	return result, nil
}

func (m *Machine) execute(index uint64, c api.Command) api.Result {
	current, found := m.values[c.Key]
	result := api.Result{Code: api.OK, Key: c.Key, Value: current.value, Version: current.version, Found: found}
	switch c.Operation {
	case api.Get:
		if !found {
			result.Code = api.NotFound
		}
	case api.Delete:
		if !found {
			result.Code = api.NotFound
			return result
		}
		delete(m.values, c.Key)
		result = api.Result{Code: api.OK, Key: c.Key, Version: index, Modified: true}
	case api.CompareAndSwap:
		// ExpectedVersion=0 is create-if-absent. Global indexes prevent a
		// stale positive version from matching a deleted and recreated key.
		if c.ExpectedVersion != current.version {
			result.Code = api.VersionMismatch
			return result
		}
		fallthrough
	case api.Put:
		m.values[c.Key] = record{value: c.Value, version: index}
		result = api.Result{Code: api.OK, Key: c.Key, Value: c.Value, Version: index, Found: true, Modified: true}
	}
	return result
}
