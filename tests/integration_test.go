// Package tests exercises the real HTTP boundary, SDK, and serialized machine.
// These are single-process tests, not evidence of distributed Raft correctness.
package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/client"
	"github.com/Yanyi-He/beaverkv/internal/server"
)

func newClient(t *testing.T) *client.Client {
	t.Helper()
	httpServer := httptest.NewServer(server.NewHandler(server.NewStandalone()))
	t.Cleanup(httpServer.Close)
	sdk, err := client.New(httpServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	return sdk
}

func TestHTTPKVLifecycleAndRetry(t *testing.T) {
	sdk := newClient(t)
	ctx := context.Background()
	request := api.Request{ClientID: "integration", RequestID: 1}
	put, err := sdk.Put(ctx, request, "stream/max_resolution", "1080p")
	if err != nil || !put.Found || put.Version != 1 {
		t.Fatalf("put: %+v, %v", put, err)
	}
	if retry, err := sdk.Put(ctx, request, "stream/max_resolution", "1080p"); err != nil || retry != put {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	request.RequestID++
	get, err := sdk.Get(ctx, request, put.Key)
	if err != nil || get.Value != "1080p" || get.Version != put.Version {
		t.Fatalf("get: %+v, %v", get, err)
	}
	request.RequestID++
	cas, err := sdk.CompareAndSwap(ctx, request, put.Key, put.Version, "720p")
	if err != nil || cas.Version <= put.Version || cas.Value != "720p" {
		t.Fatalf("CAS: %+v, %v", cas, err)
	}
	request.RequestID++
	deleted, err := sdk.Delete(ctx, request, put.Key)
	if err != nil || deleted.Found || !deleted.Modified {
		t.Fatalf("delete: %+v, %v", deleted, err)
	}
	request.RequestID++
	_, err = sdk.Get(ctx, request, put.Key)
	var responseError *client.ResponseError
	if !errors.As(err, &responseError) || responseError.StatusCode != 404 || responseError.Result.Code != api.NotFound {
		t.Fatalf("expected typed missing-key error, got %v", err)
	}
}

func TestConcurrentCASHasOneWinner(t *testing.T) {
	sdk := newClient(t)
	ctx := context.Background()
	initial, err := sdk.Put(ctx, api.Request{ClientID: "seed", RequestID: 1}, "jobs/video-001/owner", "unclaimed")
	if err != nil {
		t.Fatal(err)
	}
	const contenders = 32
	var winners atomic.Int32
	start := make(chan struct{})
	var workers sync.WaitGroup
	for i := range contenders {
		workers.Go(func() {
			<-start
			id := fmt.Sprintf("worker-%02d", i)
			_, err := sdk.CompareAndSwap(ctx, api.Request{ClientID: id, RequestID: 1}, initial.Key, initial.Version, id)
			if err == nil {
				winners.Add(1)
				return
			}
			var responseError *client.ResponseError
			if !errors.As(err, &responseError) || responseError.Result.Code != api.VersionMismatch {
				t.Errorf("unexpected CAS error: %v", err)
			}
		})
	}
	close(start)
	workers.Wait()
	if got := winners.Load(); got != 1 {
		t.Fatalf("got %d successful owners; want exactly one", got)
	}
}
