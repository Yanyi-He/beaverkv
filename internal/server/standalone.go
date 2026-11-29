package server

import (
	"context"
	"sync"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
)

// Standalone is an explicitly ephemeral, single-process development adapter.
// Local serialization is NOT Raft, replicated storage, or crash durability.
type Standalone struct {
	mu      sync.Mutex
	machine *statemachine.Machine
}

func NewStandalone() *Standalone {
	return &Standalone{machine: statemachine.New()}
}

func (s *Standalone) Propose(ctx context.Context, command api.Command) (api.Result, error) {
	if err := command.Validate(); err != nil {
		return api.Result{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return api.Result{}, err
	}
	return s.machine.Apply(s.machine.LastApplied()+1, command)
}
