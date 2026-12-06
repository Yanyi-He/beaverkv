// Package server exposes authenticated HTTP commands over a serialized proposer.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Yanyi-He/beaverkv/internal/raft"
	"github.com/Yanyi-He/beaverkv/internal/security"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/visualizer"
)

const Version = "0.2.0"

// MaxBodyBytes permits JSON escaping of the maximum 1 MiB value plus metadata.
const MaxBodyBytes = 8 << 20

type Proposer interface {
	Propose(context.Context, api.Command) (api.Result, error)
}
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code != 0 {
		return
	}
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *statusWriter) Write(data []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(data)
}

// Options connects the durable node or leaves it nil for explicit standalone mode.
type Options struct {
	Node           *raft.Node
	Token          string
	RequestTimeout time.Duration
	MaxConcurrent  int
	ClusterStatus  func(context.Context) []api.MemberStatus
}

func NewHandler(proposer Proposer, options ...Options) http.Handler {
	var option Options
	if len(options) > 0 {
		option = options[0]
	}
	if option.RequestTimeout <= 0 {
		option.RequestTimeout = 5 * time.Second
	}
	if option.MaxConcurrent <= 0 {
		option.MaxConcurrent = 64
	}
	capacity := make(chan struct{}, option.MaxConcurrent)
	backupCapacity := make(chan struct{}, 1)
	var requests, failures, elapsedNanos atomic.Uint64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.Handle("GET /ui/", http.StripPrefix("/ui/", http.FileServer(http.FS(visualizer.Files))))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ui/", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("GET /v1/cluster", func(w http.ResponseWriter, r *http.Request) {
		if option.ClusterStatus == nil {
			writeJSON(w, 200, map[string]any{"members": []api.MemberStatus{}, "sampled_at": time.Now().UTC()})
			return
		}
		writeJSON(w, 200, map[string]any{"members": option.ClusterStatus(r.Context()), "sampled_at": time.Now().UTC()})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusOK
		health := "ok"
		if option.Node != nil && !option.Node.Status().Running {
			code = 503
			health = "failed"
		}
		writeJSON(w, code, struct {
			Status  string `json:"status"`
			Version string `json:"version"`
			Mode    string `json:"mode"`
			Raft    bool   `json:"raft"`
			Durable bool   `json:"durable"`
		}{Status: health, Version: Version, Mode: func() string {
			if option.Node != nil {
				return "raft"
			}
			return "standalone-memory"
		}(), Raft: option.Node != nil, Durable: option.Node != nil})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		status := 200
		ready := true
		if option.Node != nil {
			ready = option.Node.Status().Ready
		}
		if !ready {
			status = 503
		}
		writeJSON(w, status, map[string]bool{"ready": ready})
	})
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) {
		if option.Node == nil {
			writeJSON(w, 200, map[string]string{"mode": "standalone-memory"})
			return
		}
		writeJSON(w, 200, option.Node.Status())
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprintf(w, "# TYPE beaverkv_http_requests_total counter\nbeaverkv_http_requests_total %d\n# TYPE beaverkv_http_failures_total counter\nbeaverkv_http_failures_total %d\n", requests.Load(), failures.Load())
		_, _ = fmt.Fprintf(w, "# TYPE beaverkv_http_request_duration_seconds summary\nbeaverkv_http_request_duration_seconds_sum %.9f\nbeaverkv_http_request_duration_seconds_count %d\n", float64(elapsedNanos.Load())/1e9, requests.Load())
		if option.Node != nil {
			s := option.Node.Status()
			leader := 0
			if s.Role == raft.Leader {
				leader = 1
			}
			_, _ = fmt.Fprintf(w, "beaverkv_raft_leader %d\nbeaverkv_raft_term %d\nbeaverkv_raft_commit_index %d\nbeaverkv_raft_applied_index %d\nbeaverkv_raft_snapshot_index %d\nbeaverkv_raft_pending %d\nbeaverkv_raft_elections_total %d\nbeaverkv_raft_rpc_errors_total %d\n", leader, s.Term, s.CommitIndex, s.LastApplied, s.SnapshotIndex, s.Pending, s.Elections, s.RPCErrors)
		}
	})
	mux.HandleFunc("POST /v1/backup", func(w http.ResponseWriter, r *http.Request) {
		if option.Node == nil {
			writeJSON(w, 503, api.Result{Code: api.Unavailable, Message: "backup requires durable Raft mode"})
			return
		}
		select {
		case backupCapacity <- struct{}{}:
			defer func() { <-backupCapacity }()
		default:
			writeJSON(w, 429, api.Result{Code: api.ResourceExhausted, Message: "backup already running"})
			return
		}
		snapshot, err := option.Node.Backup(r.Context())
		if err != nil {
			writeProposalError(w, err, option.Node)
			return
		}
		backup := api.Backup{Format: 1, ClusterID: option.Node.Status().ClusterID, Snapshot: api.Snapshot{LastIncludedIndex: snapshot.LastIncludedIndex, LastIncludedTerm: snapshot.LastIncludedTerm, Data: snapshot.Data}}
		backup.Checksum = backup.Digest()
		writeJSON(w, 200, backup)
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
			writeProposalError(w, err, option.Node)
			return
		}
		writeJSON(w, resultStatus(result.Code), result)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusWriter{ResponseWriter: w}
		w = recorder
		defer func() {
			requests.Add(1)
			elapsedNanos.Add(uint64(time.Since(started)))
			if recorder.code >= 400 {
				failures.Add(1)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		public := r.URL.Path == "/healthz" || r.URL.Path == "/favicon.ico" || r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/ui/")
		if !public && !security.Bearer(r, option.Token) {
			writeJSON(w, 401, api.Result{Code: api.Unauthorized, Message: "valid bearer token required"})
			return
		}
		select {
		case capacity <- struct{}{}:
			defer func() { <-capacity }()
		default:
			writeJSON(w, 429, api.Result{Code: api.ResourceExhausted, Message: "HTTP request capacity exceeded"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), option.RequestTimeout)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
func writeProposalError(w http.ResponseWriter, err error, node *raft.Node) {
	var notLeader *raft.NotLeaderError
	if errors.As(err, &notLeader) {
		result := api.Result{Code: api.NotLeader, LeaderID: notLeader.LeaderID, Message: "send the same logical request to a configured leader endpoint"}
		if node != nil {
			result.LeaderAddress = node.LeaderAddress(notLeader.LeaderID)
		}
		writeJSON(w, 503, result)
		return
	}
	if errors.Is(err, raft.ErrOverloaded) {
		writeJSON(w, 429, api.Result{Code: api.ResourceExhausted, Message: err.Error()})
		return
	}
	status := 503
	if errors.Is(err, context.DeadlineExceeded) {
		status = 504
	}
	writeJSON(w, status, api.Result{Code: api.Unavailable, Message: "outcome may be unknown; retry with identical request identity and payload"})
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
	case api.ResourceExhausted:
		return http.StatusTooManyRequests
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
