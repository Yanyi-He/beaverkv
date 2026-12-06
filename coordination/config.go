// Package coordination adapts BeaverKV to noncritical application configuration.
// It never turns an authorization or validation failure into a default value,
// and it never retries a write with a new request identity.
package coordination

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/client"
)

type Backend interface {
	Get(context.Context, api.Request, string) (api.Result, error)
	CompareAndSwap(context.Context, api.Request, string, uint64, string) (api.Result, error)
}
type ConfigClient struct {
	backend Backend
	timeout time.Duration
}
type Value struct {
	Value   string
	Version uint64
	Source  string
	Cause   error
}

func New(backend Backend, timeout time.Duration) (*ConfigClient, error) {
	if backend == nil || timeout <= 0 {
		return nil, errors.New("backend and positive timeout required")
	}
	return &ConfigClient{backend, timeout}, nil
}
func (c *ConfigClient) Read(ctx context.Context, request api.Request, key string) (api.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.backend.Get(ctx, request, key)
}
func (c *ConfigClient) CompareAndSwap(ctx context.Context, request api.Request, key string, version uint64, value string) (api.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.backend.CompareAndSwap(ctx, request, key, version, value)
}

// ReadOrDefault explicitly permits a fallback for this noncritical setting.
// Source/Cause tell the application that the value was NOT read from a quorum.
func (c *ConfigClient) ReadOrDefault(ctx context.Context, request api.Request, key, fallback string) (Value, error) {
	result, err := c.Read(ctx, request, key)
	if err == nil {
		return Value{Value: result.Value, Version: result.Version, Source: "quorum"}, nil
	}
	if errors.Is(err, context.Canceled) {
		return Value{}, err
	}
	var response *client.ResponseError
	if errors.As(err, &response) {
		switch response.Result.Code {
		case api.NotFound:
			return Value{Value: fallback, Source: "default_missing", Cause: err}, nil
		case api.Unavailable, api.NotLeader:
			return Value{Value: fallback, Source: "default_unavailable", Cause: err}, nil
		default:
			return Value{}, err
		}
	}
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) {
		return Value{Value: fallback, Source: "default_unavailable", Cause: err}, nil
	}
	return Value{}, err
}
