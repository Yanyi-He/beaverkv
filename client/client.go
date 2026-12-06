// Package client supports explicit identities and bounded cluster failover. A
// retry always sends the identical logical command to a configured origin;
// arbitrary server-provided URLs are never trusted and redirects are disabled.
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

type Client struct {
	endpoints []string
	http      *http.Client
	token     string
	retry     bool
	preferred atomic.Uint64
}
type Option func(*Client)

func WithBearerToken(token string) Option { return func(c *Client) { c.token = token } }
func WithTLSConfig(config *tls.Config) Option {
	return func(c *Client) {
		c.http.Transport = &http.Transport{TLSClientConfig: config.Clone(), MaxIdleConnsPerHost: 8, IdleConnTimeout: 60 * time.Second, DisableCompression: true}
	}
}
func New(endpoint string, options ...Option) (*Client, error) {
	c, err := NewCluster([]string{endpoint}, options...)
	if c != nil {
		c.retry = false
	}
	return c, err
}
func NewCluster(endpoints []string, options ...Option) (*Client, error) {
	if len(endpoints) == 0 {
		return nil, errors.New("at least one configured endpoint required")
	}
	c := &Client{retry: true, http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	seen := map[string]bool{}
	for _, endpoint := range endpoints {
		u, err := url.Parse(endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") {
			return nil, errors.New("endpoint must be an http(s) origin without userinfo/path/query/fragment")
		}
		endpoint = strings.TrimRight(endpoint, "/")
		if !seen[endpoint] {
			c.endpoints = append(c.endpoints, endpoint)
			seen[endpoint] = true
		}
	}
	for _, option := range options {
		option(c)
	}
	return c, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }

type ResponseError struct {
	StatusCode       int
	Result           api.Result
	MayHaveCommitted bool
}

func (e *ResponseError) Error() string {
	message := fmt.Sprintf("beaverkv: HTTP %d: %s %s", e.StatusCode, e.Result.Code, e.Result.Message)
	if e.MayHaveCommitted {
		message += " (an earlier attempt may have committed; preserve request identity)"
	}
	return message
}
func (c *Client) Do(ctx context.Context, command api.Command) (api.Result, error) {
	if err := command.Validate(); err != nil {
		return api.Result{}, err
	}
	var result api.Result
	err := c.call(ctx, "POST", "/v1/command", command, &result, 8<<20)
	return result, err
}
func (c *Client) Status(ctx context.Context) (api.NodeStatus, error) {
	var status api.NodeStatus
	err := c.call(ctx, "GET", "/v1/status", nil, &status, 1<<20)
	return status, err
}
func (c *Client) Backup(ctx context.Context) (api.Backup, error) {
	var backup api.Backup
	err := c.call(ctx, "POST", "/v1/backup", nil, &backup, 180<<20)
	if err == nil {
		err = backup.Validate()
	}
	return backup, err
}
func (c *Client) call(ctx context.Context, method, path string, input, output any, limit int64) error {
	// A caller deadline governs the whole retry sequence, not each attempt alone.
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	var payload []byte
	var err error
	if input != nil {
		payload, err = json.Marshal(input)
		if err != nil {
			return err
		}
	}
	next := int(c.preferred.Load() % uint64(len(c.endpoints)))
	attempt := 0
	var last error
	ambiguous := false
	for {
		attemptCtx := ctx
		cancel := func() {}
		if c.retry && path != "/v1/backup" {
			attemptCtx, cancel = context.WithTimeout(ctx, time.Second)
		}
		request, err := http.NewRequestWithContext(attemptCtx, method, c.endpoints[next]+path, bytes.NewReader(payload))
		if err != nil {
			cancel()
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		if c.token != "" {
			request.Header.Set("Authorization", "Bearer "+c.token)
		}
		response, err := c.http.Do(request)
		retryable := false
		hint := ""
		if err != nil {
			ambiguous = true
			last = fmt.Errorf("beaverkv: transport error; outcome may be unknown, reuse the same request identity: %w", err)
			retryable = true
		} else {
			body, readErr := io.ReadAll(io.LimitReader(response.Body, limit+1))
			_ = response.Body.Close()
			if readErr != nil || int64(len(body)) > limit {
				ambiguous = true
				last = errors.New("beaverkv: incomplete or oversized response; outcome may be unknown")
				retryable = true
			} else if response.StatusCode == 200 {
				if result, ok := output.(*api.Result); ok {
					*result = api.Result{}
				}
				if err = json.Unmarshal(body, output); err != nil {
					cancel()
					return fmt.Errorf("beaverkv: invalid response, outcome may be unknown: %w", err)
				}
				if r, ok := output.(*api.Result); ok && r.Code != api.OK {
					cancel()
					return fmt.Errorf("unexpected result code %q on HTTP 200", r.Code)
				}
				c.preferred.Store(uint64(next))
				cancel()
				return nil
			} else {
				var result api.Result
				if err = json.Unmarshal(body, &result); err != nil {
					last = fmt.Errorf("beaverkv: decode HTTP %d: %w", response.StatusCode, err)
				} else {
					if response.StatusCode == 504 || response.StatusCode == 502 || (response.StatusCode == 503 && result.Code != api.NotLeader) {
						ambiguous = true
					}
					last = &ResponseError{StatusCode: response.StatusCode, Result: result, MayHaveCommitted: ambiguous}
					if r, ok := output.(*api.Result); ok {
						*r = result
					}
					hint = result.LeaderAddress
				}
				retryable = response.StatusCode == 503 || response.StatusCode == 504 || response.StatusCode == 502
			}
		}
		cancel()
		if !c.retry || !retryable {
			return last
		}
		if err = ctx.Err(); err != nil {
			return errors.Join(err, last)
		}
		next = (next + 1) % len(c.endpoints)
		for i, endpoint := range c.endpoints {
			if hint == endpoint {
				next = i
				break
			}
		}
		attempt++
		delay := time.Duration(min(attempt, 10)) * 20 * time.Millisecond
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(ctx.Err(), last)
		case <-timer.C:
		}
	}
}
func (c *Client) Put(ctx context.Context, r api.Request, key, value string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: r, Operation: api.Put, Key: key, Value: value})
}
func (c *Client) Get(ctx context.Context, r api.Request, key string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: r, Operation: api.Get, Key: key})
}
func (c *Client) Delete(ctx context.Context, r api.Request, key string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: r, Operation: api.Delete, Key: key})
}
func (c *Client) CompareAndSwap(ctx context.Context, r api.Request, key string, version uint64, value string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: r, Operation: api.CompareAndSwap, Key: key, ExpectedVersion: version, Value: value})
}
