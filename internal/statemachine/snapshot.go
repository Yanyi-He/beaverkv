package statemachine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/Yanyi-He/beaverkv/api"
)

type snapshotRecord struct {
	Value   string `json:"value"`
	Version uint64 `json:"version"`
}
type snapshotState struct {
	Format      int                       `json:"format"`
	LastApplied uint64                    `json:"last_applied"`
	Values      map[string]snapshotRecord `json:"values"`
	Sessions    map[string]session        `json:"sessions"`
}

func (m *Machine) Snapshot() ([]byte, error) {
	s := snapshotState{Format: 2, LastApplied: m.lastApplied, Values: map[string]snapshotRecord{}, Sessions: m.sessions}
	for k, v := range m.values {
		s.Values[k] = snapshotRecord{v.value, v.version}
	}
	return json.Marshal(s)
}
func (m *Machine) decodeSnapshot(data []byte) (*Machine, error) {
	if len(data) > 128<<20 {
		return nil, errors.New("snapshot too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var s snapshotState
	if err := decoder.Decode(&s); err != nil {
		return nil, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("trailing snapshot data")
	}
	if s.Format != 2 || s.Values == nil || s.Sessions == nil || len(s.Sessions) > m.maxSessions {
		return nil, errors.New("invalid snapshot format or session count")
	}
	next := NewWithLimits(m.maxBytes, m.maxSessions)
	next.lastApplied = s.LastApplied
	for k, v := range s.Values {
		if len(k) == 0 || len(k) > api.MaxKeyBytes || !utf8.ValidString(k) || !utf8.ValidString(v.Value) || len(v.Value) > api.MaxValueBytes || v.Version == 0 || v.Version > s.LastApplied {
			return nil, errors.New("invalid snapshot value")
		}
		next.values[k] = record{v.Value, v.Version}
		next.logicalBytes += valueCost(k, next.values[k])
	}
	for id, v := range s.Sessions {
		if len(id) == 0 || len(id) > api.MaxClientIDBytes || !utf8.ValidString(id) || v.RequestID == 0 || v.Result.Version > s.LastApplied || len(v.Result.Key) > api.MaxKeyBytes || len(v.Result.Value) > api.MaxValueBytes {
			return nil, errors.New("invalid snapshot session")
		}
		switch v.Result.Code {
		case api.OK, api.NotFound, api.VersionMismatch, api.ResourceExhausted:
		default:
			return nil, errors.New("invalid cached result")
		}
		next.sessions[id] = v
		next.logicalBytes += sessionCost(id, v)
	}
	if next.logicalBytes > m.maxBytes {
		return nil, errors.New("snapshot exceeds state budget")
	}
	return next, nil
}
func (m *Machine) ValidateSnapshot(data []byte, index uint64) error {
	next, err := m.decodeSnapshot(data)
	if err != nil {
		return err
	}
	if next.lastApplied != index {
		return errors.New("snapshot applied index mismatch")
	}
	return nil
}
func (m *Machine) Restore(data []byte) error {
	next, err := m.decodeSnapshot(data)
	if err != nil {
		return err
	}
	*m = *next
	return nil
}
