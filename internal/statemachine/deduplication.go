package statemachine

import "github.com/Yanyi-He/beaverkv/api"

type session struct {
	command api.Command
	result  api.Result
}

// Only the latest result per client is retained. Older IDs are rejected rather
// than re-executed. Sessions must eventually be included in persisted snapshots.
func (m *Machine) previous(c api.Command) (api.Result, bool) {
	last, exists := m.sessions[c.ClientID]
	if !exists || c.RequestID > last.command.RequestID {
		return api.Result{}, false
	}
	if c.RequestID < last.command.RequestID {
		return api.Result{Code: api.StaleRequest, Key: c.Key, Message: "request_id is older than the latest request for this client"}, true
	}
	if c != last.command {
		return api.Result{Code: api.RequestConflict, Key: c.Key, Message: "request identity was reused with a different command"}, true
	}
	return last.result, true
}
