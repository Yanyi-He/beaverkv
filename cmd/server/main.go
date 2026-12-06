package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/raft"
	"github.com/Yanyi-He/beaverkv/internal/security"
	"github.com/Yanyi-He/beaverkv/internal/server"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
	"github.com/Yanyi-He/beaverkv/internal/storage"
	"github.com/Yanyi-He/beaverkv/internal/transport"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("beaverkv-server", flag.ContinueOnError)
	listen := flags.String("listen", "127.0.0.1:7070", "standalone HTTP listen address")
	mode := flags.String("mode", "", "standalone for memory-only development, or raft with -config")
	path := flags.String("config", "", "strict JSON node configuration (durable Raft mode)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *path != "" {
		if *mode != "" && *mode != "raft" {
			return errors.New("-config requires Raft mode")
		}
		cfg, err := config.Load(*path)
		if err != nil {
			return err
		}
		return runRaft(ctx, cfg)
	}
	if *mode != "standalone" {
		return errors.New("use -config for durable Raft mode, or explicitly -mode=standalone for ephemeral development")
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	slog.Warn("ephemeral standalone server", "listen", listener.Addr().String(), "version", server.Version, "raft", false, "durable", false)
	return serve(ctx, []listenerServer{{listener: listener, server: httpServer(server.NewHandler(server.NewStandalone()), 10*time.Second)}})
}

type listenerServer struct {
	listener net.Listener
	server   *http.Server
}

func httpServer(handler http.Handler, timeout time.Duration) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: timeout, WriteTimeout: timeout, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
}
func runRaft(ctx context.Context, cfg config.File) error {
	raftConfig, err := cfg.Raft()
	if err != nil {
		return err
	}
	requestTimeout, _ := cfg.Timeout()
	clientToken, err := security.TokenFile(cfg.ClientTokenFile)
	if err != nil {
		return err
	}
	peerToken, err := security.TokenFile(cfg.PeerTokenFile)
	if err != nil {
		return err
	}
	if !cfg.InsecureDev && (clientToken == "" || peerToken == "" || clientToken == peerToken) {
		return errors.New("secure mode requires distinct, nonempty client and peer tokens")
	}
	var peerTLS, clientTLS *tls.Config
	if !cfg.InsecureDev {
		peerTLS, err = security.TLS(cfg.CAFile, cfg.CertFile, cfg.KeyFile)
		if err != nil {
			return err
		}
		certificate, err := x509.ParseCertificate(peerTLS.Certificates[0].Certificate[0])
		if err != nil {
			return err
		}
		if certificate.Subject.CommonName != fmt.Sprintf("beaverkv-node-%d", cfg.ID) {
			return errors.New("TLS certificate node identity mismatch")
		}
		clientTLS = peerTLS.Clone()
	}
	wal, err := storage.OpenWAL(cfg.DataDir)
	if err != nil {
		return err
	}
	defer wal.Close()
	if err = wal.Bind(fmt.Sprintf("%s/node/%d", raftConfig.Fingerprint(), cfg.ID)); err != nil {
		return err
	}
	peerTransport := transport.New(raftConfig, peerToken, peerTLS)
	defer peerTransport.Close()
	node, err := raft.NewNode(raftConfig, raft.Dependencies{Storage: wal, Machine: statemachine.NewWithLimits(raftConfig.MaxStateBytes, raftConfig.MaxSessions), Transport: peerTransport})
	if err != nil {
		return err
	}
	clientListener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	defer clientListener.Close()
	peerListener, err := net.Listen("tcp", cfg.PeerListen)
	if err != nil {
		return err
	}
	defer peerListener.Close()
	if peerTLS != nil {
		acceptTLS := peerTLS.Clone()
		acceptTLS.ClientAuth = tls.RequireAndVerifyClientCert
		peerListener = tls.NewListener(peerListener, acceptTLS)
		clientListener = tls.NewListener(clientListener, clientTLS)
	}
	if err = node.Start(ctx); err != nil {
		return err
	}
	defer node.Stop()
	slog.Info("Raft member started", "id", cfg.ID, "cluster", cfg.ClusterID, "client", cfg.Listen, "peer", cfg.PeerListen, "members", len(cfg.Members), "version", server.Version, "insecure_dev", cfg.InsecureDev)
	clusterStatus := func(ctx context.Context) []api.MemberStatus {
		members := make([]api.MemberStatus, len(cfg.Members))
		var workers sync.WaitGroup
		for i, member := range cfg.Members {
			members[i] = api.MemberStatus{ID: member.ID, Address: member.ClientAddress}
			if member.ID == cfg.ID {
				s := node.Status()
				members[i].State = &s
				continue
			}
			workers.Go(func() {
				callCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
				defer cancel()
				s, err := peerTransport.Status(callCtx, member.ID)
				if err != nil {
					members[i].Error = "unreachable"
				} else {
					members[i].State = &s
				}
			})
		}
		workers.Wait()
		return members
	}
	apiServer := httpServer(server.NewHandler(node, server.Options{Node: node, Token: clientToken, RequestTimeout: requestTimeout, ClusterStatus: clusterStatus}), requestTimeout+5*time.Second)
	rpcServer := httpServer(transport.Handler(node, raftConfig, peerToken, !cfg.InsecureDev), 35*time.Second)
	// Stop the whole process on a poisoned WAL/apply invariant. A supervisor may
	// restart it, but health/readiness must never hide the storage failure.
	monitorCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	fatal := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-monitorCtx.Done():
				return
			case <-ticker.C:
				s := node.Status()
				if s.Error != "" {
					fatal <- errors.New(s.Error)
					cancel()
					return
				}
			}
		}
	}()
	err = serve(monitorCtx, []listenerServer{{clientListener, apiServer}, {peerListener, rpcServer}})
	select {
	case failure := <-fatal:
		return failure
	default:
		return err
	}
}
func serve(ctx context.Context, servers []listenerServer) error {
	result := make(chan error, len(servers))
	for _, s := range servers {
		go func(s listenerServer) { result <- s.server.Serve(s.listener) }(s)
	}
	var cause error
	select {
	case cause = <-result:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.server.Shutdown(shutdown); err != nil {
			_ = s.server.Close()
			cause = errors.Join(cause, err)
		}
	}
	if errors.Is(cause, http.ErrServerClosed) {
		return nil
	}
	return cause
}
