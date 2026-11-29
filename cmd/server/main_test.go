package main

import (
	"context"
	"testing"
)

func TestRequiresExplicitStandaloneMode(t *testing.T) {
	for _, args := range [][]string{nil, {"-mode=raft"}} {
		if err := run(context.Background(), args); err == nil {
			t.Fatalf("accepted unsupported/default mode: %v", args)
		}
	}
}

func TestShutdownOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx, []string{"-mode=standalone", "-listen=127.0.0.1:0"}); err != nil {
		t.Fatal(err)
	}
}
