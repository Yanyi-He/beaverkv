package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRejectsMalformedCommands(t *testing.T) {
	valid := `{"client_id":"test","request_id":1,"operation":"get","key":"k"}`
	cases := []struct {
		name, body, contentType string
		want                    int
	}{
		{"unknown field", strings.TrimSuffix(valid, "}") + `,"surprise":true}`, "application/json", 400},
		{"trailing object", valid + `{}`, "application/json", 400},
		{"trailing scalar", valid + ` null`, "application/json", 400},
		{"missing identity", `{"operation":"put","key":"k"}`, "application/json", 400},
		{"null", `null`, "application/json", 400},
		{"invalid JSON", `{`, "application/json", 400},
		{"wrong media type", valid, "text/plain", 415},
		{"too large", strings.Repeat(" ", MaxBodyBytes+1), "application/json", 413},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/command", strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			recorder := httptest.NewRecorder()
			NewHandler(NewStandalone()).ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("got HTTP %d, want %d: %s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
}

func TestHealthReportsActualCapabilities(t *testing.T) {
	recorder := httptest.NewRecorder()
	NewHandler(NewStandalone()).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var status struct {
		Mode    string `json:"mode"`
		Raft    bool   `json:"raft"`
		Durable bool   `json:"durable"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || status.Mode != "standalone-memory" || status.Raft || status.Durable {
		t.Fatalf("misleading capability report: %+v", status)
	}
}
