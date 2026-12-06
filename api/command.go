// Package api defines the versioned command contract shared by the client and
// deterministic state machine. It does not promise a consensus implementation.
package api

import (
	"fmt"
	"unicode/utf8"
)

type Operation string

const (
	Put              Operation = "put"
	Get              Operation = "get"
	Delete           Operation = "delete"
	CompareAndSwap   Operation = "cas"
	MaxKeyBytes                = 4096
	MaxValueBytes              = 1 << 20
	MaxClientIDBytes           = 128
)

// Request identifies a logical request. Retries must reuse BOTH fields and the
// same command payload. One client ID may have only one request in flight.
type Request struct {
	ClientID  string `json:"client_id"`
	RequestID uint64 `json:"request_id"`
}

type Command struct {
	Request
	Operation       Operation `json:"operation"`
	Key             string    `json:"key"`
	Value           string    `json:"value,omitempty"`
	ExpectedVersion uint64    `json:"expected_version,omitempty"`
}

func (c Command) Validate() error {
	if len(c.ClientID) == 0 || len(c.ClientID) > MaxClientIDBytes || !utf8.ValidString(c.ClientID) {
		return fmt.Errorf("client_id must contain 1..%d UTF-8 bytes", MaxClientIDBytes)
	}
	if c.RequestID == 0 {
		return fmt.Errorf("request_id must be positive")
	}
	if len(c.Key) == 0 || len(c.Key) > MaxKeyBytes || !utf8.ValidString(c.Key) {
		return fmt.Errorf("key must contain 1..%d UTF-8 bytes", MaxKeyBytes)
	}
	if len(c.Value) > MaxValueBytes || !utf8.ValidString(c.Value) {
		return fmt.Errorf("value must contain at most %d UTF-8 bytes", MaxValueBytes)
	}
	switch c.Operation {
	case Put, Get, Delete, CompareAndSwap:
	default:
		return fmt.Errorf("unknown operation %q", c.Operation)
	}
	if c.Operation != CompareAndSwap && c.ExpectedVersion != 0 {
		return fmt.Errorf("expected_version is only valid for cas")
	}
	if (c.Operation == Get || c.Operation == Delete) && c.Value != "" {
		return fmt.Errorf("value is only valid for put and cas")
	}
	return nil
}

type Code string

const (
	OK                Code = "ok"
	NotFound          Code = "not_found"
	VersionMismatch   Code = "version_mismatch"
	RequestConflict   Code = "request_conflict"
	StaleRequest      Code = "stale_request"
	InvalidRequest    Code = "invalid_request"
	Unavailable       Code = "unavailable"
	NotLeader         Code = "not_leader"
	ResourceExhausted Code = "resource_exhausted"
	Unauthorized      Code = "unauthorized"
)

// Result describes the original request outcome, including on a deduplicated
// retry. A successful mutation's version is its applied log index; zero means
// that the key is absent. Deletion returns its deletion index with Found=false.
type Result struct {
	Code          Code   `json:"code"`
	Key           string `json:"key,omitempty"`
	Value         string `json:"value,omitempty"`
	Version       uint64 `json:"version"`
	Found         bool   `json:"found"`
	Modified      bool   `json:"modified"`
	Message       string `json:"message,omitempty"`
	LeaderID      uint64 `json:"leader_id,omitempty"`
	LeaderAddress string `json:"leader_address,omitempty"`
}
