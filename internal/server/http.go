// Package server exposes a thin HTTP boundary over a command proposer. A future
// Raft adapter must wait for commit AND state machine application before reply.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/Yanyi-He/beaverkv/api"
)

const Version = "0.1.0"

// MaxBodyBytes permits JSON escaping of the maximum 1 MiB value plus metadata.
const MaxBodyBytes = 8 << 20

type Proposer interface {
	Propose(context.Context, api.Command) (api.Result, error)
}

// NewHandler serves the standalone scaffold. The capability fields must change
// only when those capabilities are implemented and exercised by cluster tests.
func NewHandler(proposer Proposer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			Status  string `json:"status"`
			Version string `json:"version"`
			Mode    string `json:"mode"`
			Raft    bool   `json:"raft"`
			Durable bool   `json:"durable"`
		}{Status: "ok", Version: Version, Mode: "standalone-memory"})
	})
	mux.HandleFunc("POST /v1/command", func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeJSON(w, http.StatusUnsupportedMediaType, api.Result{Code: api.InvalidRequest, Message: "Content-Type must be application/json"})
			return
		}
		defer r.Body.Close()
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var command api.Command
		if err := decoder.Decode(&command); err != nil {
			writeDecodeError(w, err)
			return
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			if err == nil {
				err = errors.New("body must contain exactly one JSON command")
			}
			writeDecodeError(w, err)
			return
		}
		if err := command.Validate(); err != nil {
			writeJSON(w, http.StatusBadRequest, api.Result{Code: api.InvalidRequest, Message: err.Error()})
			return
		}
		result, err := proposer.Propose(r.Context(), command)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, api.Result{Code: api.Unavailable, Message: "command could not be applied"})
			return
		}
		writeJSON(w, resultStatus(result.Code), result)
	})
	return mux
}

func resultStatus(code api.Code) int {
	switch code {
	case api.OK:
		return http.StatusOK
	case api.NotFound:
		return http.StatusNotFound
	case api.VersionMismatch, api.RequestConflict, api.StaleRequest:
		return http.StatusConflict
	case api.InvalidRequest:
		return http.StatusBadRequest
	default:
		return http.StatusServiceUnavailable
	}
}

func writeDecodeError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		status = http.StatusRequestEntityTooLarge
	}
	writeJSON(w, status, api.Result{Code: api.InvalidRequest, Message: err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
