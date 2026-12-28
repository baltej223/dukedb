package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baltej223/dukedb/internal/node"
	"github.com/baltej223/dukedb/internal/storing"
)

func TestHTTPValidation(t *testing.T) {
	storing.InitialiseKV()
	s := NewServer("", node.Initialise("A", "a", nil, 0, 1, nil))
	for _, tc := range []struct {
		handler            http.HandlerFunc
		method, path, body string
		status             int
		want               string
	}{
		{s.handleHealth, "GET", "/health", "", 200, "OK"},
		{s.handlePut, "GET", "/put", "", 405, "method not allowed"},
		{s.handlePut, "POST", "/put", `{"key":"k","value":42}`, 400, "invalid json"},
		{s.handlePut, "POST", "/put", "{", 400, "invalid json"},
		{s.handleGet, "POST", "/get", "", 405, "method not allowed"},
		{s.handleGet, "GET", "/get?key=", "", 400, "missing key"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.handler(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.want {
				t.Fatalf("got %d %q, want %d %q", w.Code, w.Body, tc.status, tc.want)
			}
			if storing.Count() != 0 {
				t.Fatal("unexpected write")
			}
		})
	}
}

func TestLocalHTTPReadWrite(t *testing.T) {
	storing.InitialiseKV()
	s := NewServer("", node.Initialise("A", "a", nil, 0, 1, nil))
	call := func(handler http.HandlerFunc, method, path, body string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}
	get := func() map[string]any { return call(s.handleGet, "GET", "/get?key=a%2Bb", "") }
	if r := get(); r["found"] != false || r["error"] != node.KeyNotExists.Error() {
		t.Fatalf("missing: %v", r)
	}
	for _, value := range []string{"first", "雪\nsecond"} {
		body, err := json.Marshal(PutRequest{Key: "a+b", Value: value})
		if err != nil {
			t.Fatal(err)
		}
		if r := call(s.handlePut, "POST", "/put", string(body)); r["success"] != true || r["error"] != nil {
			t.Fatalf("PUT: %v", r)
		}
		if r := get(); r["found"] != true || r["value"] != value || r["error"] != nil {
			t.Fatalf("GET: %v", r)
		}
	}
}
