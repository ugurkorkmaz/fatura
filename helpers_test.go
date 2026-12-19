package fatura

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"
)

type recordedRequest struct {
	Method string
	Path   string
	Query  url.Values
	Form   url.Values
	Header http.Header
	Body   []byte
}

type testPortal struct {
	*httptest.Server
	mu        sync.Mutex
	requests  []recordedRequest
	responder func(recordedRequest) (int, string, []byte)
}

func newTestPortal(t *testing.T, responder func(recordedRequest) (int, string, []byte)) (*Client, *testPortal) {
	t.Helper()
	portal := &testPortal{responder: responder}
	portal.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec := recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.Query(),
			Header: r.Header.Clone(),
			Body:   body,
		}
		if r.Method == http.MethodPost {
			if values, err := url.ParseQuery(string(body)); err == nil {
				rec.Form = values
			}
		}
		portal.mu.Lock()
		portal.requests = append(portal.requests, rec)
		portal.mu.Unlock()
		status, contentType, responseBody := portal.responder(rec)
		if status == 0 {
			status = http.StatusOK
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		_, _ = w.Write(responseBody)
	}))
	t.Cleanup(portal.Server.Close)
	client := NewClient(WithBaseURL(portal.Server.URL), WithTimeout(2*time.Second))
	client.setToken("test-token")
	return client, portal
}

func (p *testPortal) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.requests)
}

func (p *testPortal) request(index int) recordedRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.requests[index]
}

func (p *testPortal) last() recordedRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.requests[len(p.requests)-1]
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func dispatchOK(data any) (int, string, []byte) {
	return http.StatusOK, "application/json", mustJSON(map[string]any{
		"data":     data,
		"metadata": map[string]any{},
	})
}

func dispatchError(messages ...any) (int, string, []byte) {
	if messages == nil {
		messages = []any{}
	}
	return http.StatusOK, "application/json", mustJSON(map[string]any{
		"error":    "1",
		"messages": messages,
	})
}

func dispatchForm(t *testing.T, rec recordedRequest) (cmd, page, jp string) {
	t.Helper()
	if rec.Path != pathDispatch {
		t.Fatalf("path = %q, want %q", rec.Path, pathDispatch)
	}
	if rec.Method != http.MethodPost {
		t.Fatalf("method = %q", rec.Method)
	}
	return rec.Form.Get("cmd"), rec.Form.Get("pageName"), rec.Form.Get("jp")
}

func decodeJP(t *testing.T, rec recordedRequest) map[string]any {
	t.Helper()
	jp := rec.Form.Get("jp")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(jp), &parsed); err != nil {
		t.Fatalf("jp is not valid object: %v (%s)", err, jp)
	}
	return parsed
}

func assertEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", label, got, want)
	}
}

func assertKeys(t *testing.T, label string, obj map[string]any, want ...string) {
	t.Helper()
	if len(obj) != len(want) {
		t.Errorf("%s key count = %d, want %d; got %v", label, len(obj), len(want), obj)
		return
	}
	for _, key := range want {
		if _, ok := obj[key]; !ok {
			t.Errorf("%s missing key %q; got %v", label, key, obj)
		}
	}
}
