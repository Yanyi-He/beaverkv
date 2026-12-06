package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
)

func TestRejectsInvalidEndpoints(t *testing.T) {
	for _, endpoint := range []string{"localhost:7070", "ftp://host", "http://", "http://host/path", "http://user:pass@host", "http://host?x=y"} {
		if _, err := New(endpoint); err == nil {
			t.Fatalf("accepted endpoint %q", endpoint)
		}
	}
}
func TestLostReplyThenAdmissionErrorPreservesAmbiguousOutcome(t *testing.T) {
	first, second := make(chan []byte, 1), make(chan []byte, 1)
	dropped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		first <- body
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = connection.Close()
	}))
	defer dropped.Close()
	saturated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		second <- body
		w.WriteHeader(429)
		_ = json.NewEncoder(w).Encode(api.Result{Code: api.ResourceExhausted})
	}))
	defer saturated.Close()
	sdk, err := NewCluster([]string{dropped.URL, saturated.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer sdk.Close()
	_, err = sdk.Put(context.Background(), api.Request{ClientID: "ambiguous", RequestID: 1}, "k", "v")
	var response *ResponseError
	if !errors.As(err, &response) || !response.MayHaveCommitted {
		t.Fatalf("lost ambiguous outcome: %v", err)
	}
	if string(<-first) != string(<-second) {
		t.Fatal("changed payload/identity while retrying")
	}
}
func TestUnconfiguredLeaderHintCannotReceiveCredentials(t *testing.T) {
	unexpected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed an unconfigured leader hint") }))
	defer unexpected.Close()
	follower := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
		_ = json.NewEncoder(w).Encode(api.Result{Code: api.NotLeader, LeaderID: 99, LeaderAddress: unexpected.URL, Message: "transient hint"})
	}))
	defer follower.Close()
	expected := api.Result{Code: api.OK, Key: "k", Value: "v", Version: 9, Found: true, Modified: true}
	leader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(expected) }))
	defer leader.Close()
	sdk, err := NewCluster([]string{follower.URL, leader.URL}, WithBearerToken("unit-test-token"))
	if err != nil {
		t.Fatal(err)
	}
	defer sdk.Close()
	got, err := sdk.Put(context.Background(), api.Request{ClientID: "hint", RequestID: 1}, "k", "v")
	if err != nil || got != expected {
		t.Fatalf("stale hint fields contaminated result: %+v %v", got, err)
	}
}

func TestContextCancellation(t *testing.T) {
	sdk, err := New("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = sdk.Get(ctx, api.Request{ClientID: "test", RequestID: 1}, "key")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestDoesNotFollowRedirects(t *testing.T) {
	unexpected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("client followed a redirect")
	}))
	defer unexpected.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", unexpected.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
		_, _ = w.Write([]byte(`{"code":"unavailable","message":"leader routing not implemented"}`))
	}))
	defer origin.Close()
	sdk, err := New(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sdk.Get(context.Background(), api.Request{ClientID: "test", RequestID: 1}, "key")
	var responseError *ResponseError
	if !errors.As(err, &responseError) || responseError.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("expected redirect error, got %v", err)
	}
}
