package statemachine

import (
	"crypto/sha256"
	"encoding/json"

	"github.com/Yanyi-He/beaverkv/api"
)

type session struct {
	RequestID uint64     `json:"request_id"`
	Digest    [32]byte   `json:"digest"`
	Result    api.Result `json:"result"`
}

func digest(c api.Command) [32]byte { b, _ := json.Marshal(c); return sha256.Sum256(b) }

// Only the latest result per client is retained. Older IDs are rejected rather
// than re-executed. Sessions must eventually be included in persisted snapshots.
func (m *Machine) previous(c api.Command) (api.Result, bool) {
	last, exists := m.sessions[c.ClientID]
	if !exists || c.RequestID > last.RequestID {
		return api.Result{}, false
	}
	if c.RequestID < last.RequestID {
		return api.Result{Code: api.StaleRequest, Key: c.Key, Message: "request_id is older than the latest request for this client"}, true
	}
	if digest(c) != last.Digest {
		return api.Result{Code: api.RequestConflict, Key: c.Key, Message: "request identity was reused with a different command"}, true
	}
	return last.Result, true
}
