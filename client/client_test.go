package client

import (
	"context"
	"errors"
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
