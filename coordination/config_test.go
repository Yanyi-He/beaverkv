package coordination

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/client"
)

type backend struct {
	result api.Result
	err    error
	last   api.Request
}

func (b *backend) Get(ctx context.Context, r api.Request, key string) (api.Result, error) {
	b.last = r
	return b.result, b.err
}
func (b *backend) CompareAndSwap(ctx context.Context, r api.Request, key string, v uint64, value string) (api.Result, error) {
	b.last = r
	return b.result, b.err
}
func TestConfigurationFallbackIsExplicitAndNeverHidesAuth(t *testing.T) {
	request := api.Request{ClientID: "coan-config", RequestID: 1}
	cases := []struct {
		code    api.Code
		status  int
		source  string
		wantErr bool
	}{{api.NotFound, 404, "default_missing", false}, {api.Unavailable, 503, "default_unavailable", false}, {api.Unauthorized, 401, "", true}, {api.InvalidRequest, 400, "", true}, {api.VersionMismatch, 409, "", true}}
	for _, test := range cases {
		t.Run(string(test.code), func(t *testing.T) {
			b := &backend{err: &client.ResponseError{StatusCode: test.status, Result: api.Result{Code: test.code}}}
			adapter, _ := New(b, time.Second)
			value, err := adapter.ReadOrDefault(context.Background(), request, "flags/experimental", "off")
			if (err != nil) != test.wantErr || value.Source != test.source {
				t.Fatalf("value=%+v err=%v", value, err)
			}
			if b.last != request {
				t.Fatal("changed retry identity")
			}
		})
	}
}
func TestConfigurationCASPropagatesConflictWithoutRetry(t *testing.T) {
	conflict := &client.ResponseError{StatusCode: 409, Result: api.Result{Code: api.VersionMismatch, Version: 9}}
	b := &backend{err: conflict}
	adapter, _ := New(b, time.Second)
	request := api.Request{ClientID: "writer", RequestID: 42}
	_, err := adapter.CompareAndSwap(context.Background(), request, "config/quality", 8, "720p")
	if !errors.Is(err, conflict) || b.last != request {
		t.Fatal("CAS conflict or retry identity lost")
	}
	b.err = nil
	b.result = api.Result{Code: api.OK, Value: "1080p", Version: 9}
	value, err := adapter.ReadOrDefault(context.Background(), request, "config/quality", "off")
	if err != nil || value.Source != "quorum" || value.Version != 9 {
		t.Fatal("quorum observation mislabeled")
	}
}
