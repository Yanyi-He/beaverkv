// Package transport carries authenticated Raft messages over HTTP/JSON. It does
// not make consensus decisions. TLS mode authenticates peer certificates, node
// IDs, cluster fingerprint, and a separate shared peer token.
package transport

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/raft"
	"github.com/Yanyi-He/beaverkv/internal/security"
)

type HTTP struct {
	config raft.Config
	token  string
	client *http.Client
}

func New(config raft.Config, token string, tlsConfig *tls.Config) *HTTP {
	return &HTTP{config: config, token: token, client: &http.Client{Transport: &http.Transport{TLSClientConfig: tlsConfig, MaxIdleConns: 64, MaxIdleConnsPerHost: 2, MaxConnsPerHost: 4, IdleConnTimeout: 90 * time.Second, ResponseHeaderTimeout: 30 * time.Second, DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (t *HTTP) Close() { t.client.CloseIdleConnections() }
func (t *HTTP) Status(ctx context.Context, id uint64) (status api.NodeStatus, err error) {
	err = t.call(ctx, id, "/raft/status", struct{}{}, &status)
	return
}
func (t *HTTP) call(ctx context.Context, id uint64, path string, request, response any) error {
	address := ""
	for _, p := range t.config.Peers {
		if p.ID == id {
			address = p.Address
			break
		}
	}
	if address == "" {
		return errors.New("target outside configured membership")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BeaverKV-Cluster", t.config.Fingerprint())
	req.Header.Set("X-BeaverKV-Node-ID", strconv.FormatUint(t.config.ID, 10))
	if t.token != "" {
		req.Header.Set("Authorization", "Bearer "+t.token)
	}
	res, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("peer %d: HTTP %d", id, res.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if err = decoder.Decode(response); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("invalid peer response framing")
	}
	return nil
}
func (t *HTTP) RequestVote(ctx context.Context, id uint64, r raft.RequestVoteRequest) (res raft.RequestVoteResponse, err error) {
	err = t.call(ctx, id, "/raft/vote", r, &res)
	return
}
func (t *HTTP) AppendEntries(ctx context.Context, id uint64, r raft.AppendEntriesRequest) (res raft.AppendEntriesResponse, err error) {
	err = t.call(ctx, id, "/raft/append", r, &res)
	return
}
func (t *HTTP) InstallSnapshot(ctx context.Context, id uint64, r raft.InstallSnapshotRequest) (res raft.InstallSnapshotResponse, err error) {
	err = t.call(ctx, id, "/raft/snapshot", r, &res)
	return
}

func Handler(node *raft.Node, config raft.Config, token string, requireMTLS bool) http.Handler {
	mux := http.NewServeMux()
	handle := func(path string, limit int64, fn func(context.Context, uint64, []byte) (any, error)) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			sender, err := strconv.ParseUint(r.Header.Get("X-BeaverKV-Node-ID"), 10, 64)
			known := false
			for _, p := range config.Peers {
				if p.ID == sender {
					known = true
					break
				}
			}
			if err != nil || !known || !security.Bearer(r, token) || r.Header.Get("X-BeaverKV-Cluster") != config.Fingerprint() || (requireMTLS && !security.PeerIdentity(r, sender)) {
				http.Error(w, "peer authentication failed", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "JSON required", 415)
				return
			}
			defer r.Body.Close()
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "invalid peer body", 413)
				return
			}
			response, err := fn(r.Context(), sender, body)
			if err != nil {
				http.Error(w, "peer command rejected", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(response)
		})
	}
	handle("/raft/vote", 64<<10, func(ctx context.Context, sender uint64, body []byte) (any, error) {
		var r raft.RequestVoteRequest
		if err := decode(body, &r); err != nil {
			return nil, err
		}
		if r.CandidateID != sender {
			return nil, errors.New("sender mismatch")
		}
		return node.RequestVote(ctx, r)
	})
	handle("/raft/append", 8<<20, func(ctx context.Context, sender uint64, body []byte) (any, error) {
		var r raft.AppendEntriesRequest
		if err := decode(body, &r); err != nil {
			return nil, err
		}
		if r.LeaderID != sender {
			return nil, errors.New("sender mismatch")
		}
		return node.AppendEntries(ctx, r)
	})
	handle("/raft/snapshot", raft.MaxSnapshotBytes*4/3+1<<20, func(ctx context.Context, sender uint64, body []byte) (any, error) {
		var r raft.InstallSnapshotRequest
		if err := decode(body, &r); err != nil {
			return nil, err
		}
		if r.LeaderID != sender {
			return nil, errors.New("sender mismatch")
		}
		return node.InstallSnapshot(ctx, r)
	})
	handle("/raft/status", 64<<10, func(ctx context.Context, sender uint64, body []byte) (any, error) {
		var empty struct{}
		if err := decode(body, &empty); err != nil {
			return nil, err
		}
		return node.Status(), nil
	})
	return mux
}
func decode(body []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("trailing peer data")
	}
	return nil
}
