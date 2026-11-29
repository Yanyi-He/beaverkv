package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/server"
)

func TestCLIThroughHTTP(t *testing.T) {
	httpServer := httptest.NewServer(server.NewHandler(server.NewStandalone()))
	defer httpServer.Close()
	for _, command := range [][]string{{"put", "quality", "1080p"}, {"get", "quality"}, {"cas", "quality", "1", "720p"}, {"delete", "quality"}} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"-addr", httpServer.URL}, command...)
		if err := run(context.Background(), args, &stdout, &stderr); err != nil {
			t.Fatalf("%v: %v; %s", command, err, stderr.String())
		}
		if !bytes.Contains(stdout.Bytes(), []byte(`"code":"ok"`)) {
			t.Fatalf("unexpected output: %s", stdout.String())
		}
	}
}

func TestRejectsInvalidCLIArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"put", "key"}, {"get"}, {"cas", "key", "-1", "value"}, {"cas", "key", "abc", "value"}, {"unknown", "key"}} {
		if _, err := parseCommand(args, api.Request{ClientID: "test", RequestID: 1}); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
