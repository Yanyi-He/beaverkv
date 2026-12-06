package transport

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/pki"
	"github.com/Yanyi-He/beaverkv/internal/raft"
	"github.com/Yanyi-He/beaverkv/internal/security"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
	"github.com/Yanyi-He/beaverkv/internal/storage"
)

func TestPeerTransportRequiresCertificateIdentityTokenAndCluster(t *testing.T) {
	root := filepath.Join(t.TempDir(), "secure")
	paths, err := pki.Init(root, 3, "transport-test", 7070, 9070)
	if err != nil {
		t.Fatal(err)
	}
	cfg1, _ := config.Load(paths[0])
	rc1, _ := cfg1.Raft()
	cfg2, _ := config.Load(paths[1])
	rc2, _ := cfg2.Raft()
	token, _ := security.TokenFile(cfg1.PeerTokenFile)
	wal, err := storage.OpenWAL(cfg1.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	outgoing := New(rc1, token, nil)
	defer outgoing.Close()
	node, err := raft.NewNode(rc1, raft.Dependencies{Storage: wal, Machine: statemachine.New(), Transport: outgoing})
	if err != nil {
		t.Fatal(err)
	}
	if err = node.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer node.Stop()
	tls1, err := security.TLS(cfg1.CAFile, cfg1.CertFile, cfg1.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	tls1.ClientAuth = tls.RequireAndVerifyClientCert
	server := httptest.NewUnstartedServer(Handler(node, rc1, token, true))
	server.TLS = tls1
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()
	for i := range rc2.Peers {
		if rc2.Peers[i].ID == 1 {
			rc2.Peers[i].Address = server.URL
		}
	}
	tls2, _ := security.TLS(cfg2.CAFile, cfg2.CertFile, cfg2.KeyFile)
	wire := New(rc2, token, tls2)
	defer wire.Close()
	response, err := wire.RequestVote(context.Background(), 1, raft.RequestVoteRequest{Term: 5, CandidateID: 2})
	if err != nil || !response.VoteGranted {
		t.Fatalf("valid authenticated peer failed: %+v %v", response, err)
	}
	tests := []struct {
		name   string
		config raft.Config
		token  string
		tls    *tls.Config
	}{{"wrong token", rc2, "wrong", tls2}, {"missing certificate", rc2, token, func() *tls.Config { c, _ := security.TLS(cfg2.CAFile, "", ""); return c }()}, {"wrong node certificate", rc2, token, func() *tls.Config {
		cfg3, _ := config.Load(paths[2])
		c, _ := security.TLS(cfg3.CAFile, cfg3.CertFile, cfg3.KeyFile)
		return c
	}()}, {"wrong cluster", func() raft.Config { c := rc2; c.ClusterID = "other"; return c }(), token, tls2}}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			peer := New(test.config, test.token, test.tls)
			defer peer.Close()
			if _, err := peer.RequestVote(context.Background(), 1, raft.RequestVoteRequest{Term: 6, CandidateID: 2}); err == nil {
				t.Fatal("unauthorized peer accepted")
			}
			if node.Status().Term != 5 {
				t.Fatal("unauthenticated request changed durable term")
			}
		})
	}
}
