package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/client"
	"github.com/Yanyi-He/beaverkv/internal/security"
)

const usage = `Usage: beaverkv-client [flags] <command> <args>

Commands:
  put <key> <value>
  get <key>
  delete <key>
  cas <key> <expected-version> <value>
  status

Flags precede the command. CAS version 0 means create-if-absent.
Retries must reuse -client-id and -request-id with the identical payload.
Each invocation generates a new client ID unless -client-id is supplied.
`

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("beaverkv-client", flag.ContinueOnError)
	flags.SetOutput(stderr)
	address := flags.String("addr", "http://127.0.0.1:7070", "server HTTP origin")
	endpoints := flags.String("endpoints", "", "comma-separated configured cluster origins (enables bounded identity-preserving retries)")
	caFile := flags.String("ca", "", "CA PEM file for HTTPS")
	tokenFile := flags.String("token-file", "", "owner-only bearer token file")
	clientID := flags.String("client-id", "", "stable client ID (default: generated per invocation)")
	requestID := flags.Uint64("request-id", 1, "monotonically increasing request ID for this client")
	timeout := flags.Duration("timeout", 5*time.Second, "request timeout")
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	if *clientID == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		*clientID = hex.EncodeToString(id[:])
	}
	token, err := security.TokenFile(*tokenFile)
	if err != nil {
		return err
	}
	options := []client.Option{client.WithBearerToken(token)}
	if *caFile != "" {
		tlsConfig, err := security.TLS(*caFile, "", "")
		if err != nil {
			return err
		}
		options = append(options, client.WithTLSConfig(tlsConfig))
	}
	var sdk *client.Client
	if *endpoints != "" {
		sdk, err = client.NewCluster(strings.Split(*endpoints, ","), options...)
	} else {
		sdk, err = client.New(*address, options...)
	}
	if err != nil {
		return err
	}
	defer sdk.Close()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	if len(flags.Args()) == 1 && flags.Args()[0] == "status" {
		status, err := sdk.Status(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(status)
	}
	command, err := parseCommand(flags.Args(), api.Request{ClientID: *clientID, RequestID: *requestID})
	if err != nil {
		return err
	}
	result, commandError := sdk.Do(ctx, command)
	if result.Code != "" {
		if err := json.NewEncoder(stdout).Encode(result); err != nil {
			return err
		}
	}
	if commandError != nil {
		return fmt.Errorf("%w (client_id=%s request_id=%d)", commandError, command.ClientID, command.RequestID)
	}
	return nil
}

func parseCommand(args []string, request api.Request) (api.Command, error) {
	command := api.Command{Request: request}
	if len(args) == 0 {
		return command, fmt.Errorf("missing command\n%s", usage)
	}
	command.Operation = api.Operation(args[0])
	switch command.Operation {
	case api.Put:
		if len(args) != 3 {
			return command, fmt.Errorf("usage: put <key> <value>")
		}
		command.Key, command.Value = args[1], args[2]
	case api.Get, api.Delete:
		if len(args) != 2 {
			return command, fmt.Errorf("usage: %s <key>", args[0])
		}
		command.Key = args[1]
	case api.CompareAndSwap:
		if len(args) != 4 {
			return command, fmt.Errorf("usage: cas <key> <expected-version> <value>")
		}
		version, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil {
			return command, fmt.Errorf("expected-version must be an unsigned integer: %w", err)
		}
		command.Key, command.ExpectedVersion, command.Value = args[1], version, args[3]
	default:
		return command, fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
	return command, command.Validate()
}
