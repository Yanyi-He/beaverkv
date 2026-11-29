// Package client provides an HTTP SDK with explicit retry identities. It does
// not retry automatically: a transport error may represent an applied command.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yanyi-He/beaverkv/api"
)

type Client struct {
	endpoint string
	http     *http.Client
}

func New(endpoint string) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("endpoint must be an http(s) origin, for example http://127.0.0.1:7070")
	}
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: &http.Client{
		Timeout: 5 * time.Second,
		// Leader routing is a future feature. Do not silently follow redirects
		// that could turn a command POST into a GET or change the destination.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type ResponseError struct {
	StatusCode int
	Result     api.Result
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("beaverkv: HTTP %d: %s %s", e.StatusCode, e.Result.Code, e.Result.Message)
}

func (c *Client) Do(ctx context.Context, command api.Command) (api.Result, error) {
	if err := command.Validate(); err != nil {
		return api.Result{}, err
	}
	body, err := json.Marshal(command)
	if err != nil {
		return api.Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/v1/command", bytes.NewReader(body))
	if err != nil {
		return api.Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return api.Result{}, fmt.Errorf("beaverkv: transport error (outcome may be unknown; retry with the same request identity): %w", err)
	}
	defer response.Body.Close()
	var result api.Result
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&result); err != nil {
		return api.Result{}, fmt.Errorf("beaverkv: decode HTTP %d response: %w", response.StatusCode, err)
	}
	if response.StatusCode != http.StatusOK {
		return result, &ResponseError{StatusCode: response.StatusCode, Result: result}
	}
	if result.Code != api.OK {
		return result, fmt.Errorf("beaverkv: unexpected result code %q on HTTP 200", result.Code)
	}
	return result, nil
}

func (c *Client) Put(ctx context.Context, request api.Request, key, value string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: request, Operation: api.Put, Key: key, Value: value})
}

func (c *Client) Get(ctx context.Context, request api.Request, key string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: request, Operation: api.Get, Key: key})
}

func (c *Client) Delete(ctx context.Context, request api.Request, key string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: request, Operation: api.Delete, Key: key})
}

func (c *Client) CompareAndSwap(ctx context.Context, request api.Request, key string, expectedVersion uint64, value string) (api.Result, error) {
	return c.Do(ctx, api.Command{Request: request, Operation: api.CompareAndSwap, Key: key, ExpectedVersion: expectedVersion, Value: value})
}
