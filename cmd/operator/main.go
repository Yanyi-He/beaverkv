package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Yanyi-He/beaverkv/client"
	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/maintenance"
	"github.com/Yanyi-He/beaverkv/internal/pki"
	"github.com/Yanyi-He/beaverkv/internal/security"
)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: beaverkv-operator <init|backup|verify|restore> [flags]")
	}
	flags := flag.NewFlagSet("beaverkv-operator "+args[0], flag.ContinueOnError)
	out := flags.String("out", "", "new output path (must not exist)")
	cfgPath := flags.String("config", "", "node configuration")
	backupPath := flags.String("backup", "", "checksummed backup file")
	cluster := flags.String("cluster-id", "beaverkv-local", "new cluster identity")
	nodes := flags.Int("nodes", 3, "fixed cluster size")
	clientBase := flags.Int("client-base", 7070, "first client port minus one")
	peerBase := flags.Int("peer-base", 9070, "first peer port minus one")
	endpoints := flags.String("endpoints", "https://127.0.0.1:7071,https://127.0.0.1:7072,https://127.0.0.1:7073", "configured cluster origins")
	ca := flags.String("ca", "", "CA file")
	tokenFile := flags.String("token-file", "", "client bearer token file")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	switch args[0] {
	case "init":
		if *out == "" {
			return errors.New("-out required")
		}
		paths, err := pki.Init(*out, *nodes, *cluster, *clientBase, *peerBase)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(paths)
	case "backup":
		if *out == "" {
			return errors.New("-out required")
		}
		token, err := security.TokenFile(*tokenFile)
		if err != nil {
			return err
		}
		options := []client.Option{client.WithBearerToken(token)}
		if *ca != "" {
			config, err := security.TLS(*ca, "", "")
			if err != nil {
				return err
			}
			options = append(options, client.WithTLSConfig(config))
		}
		kv, err := client.NewCluster(strings.Split(*endpoints, ","), options...)
		if err != nil {
			return err
		}
		defer kv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		backup, err := kv.Backup(ctx)
		if err != nil {
			return err
		}
		return maintenance.WriteBackup(*out, backup)
	case "verify", "restore":
		if *cfgPath == "" {
			return errors.New("-config required")
		}
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			return err
		}
		if args[0] == "verify" {
			status, err := maintenance.Verify(cfg)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(status)
		}
		backup, err := maintenance.ReadBackup(*backupPath)
		if err != nil {
			return err
		}
		return maintenance.Restore(cfg, backup)
	default:
		return fmt.Errorf("unknown operator command %q", args[0])
	}
}
