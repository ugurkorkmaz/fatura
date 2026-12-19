//go:build integration

package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fixtureRecorder is a local-only integration helper enabled with
// FATURA_INTEGRATION_FIXTURES_DIR. It records dispatch responses so a live
// write run can be turned into reviewed JSON fixtures. Token-like fields are
// redacted, but callers should still review and anonymize captured files
// before committing them.
type fixtureRecorder struct {
	base http.RoundTripper
	dir  string
	mu   sync.Mutex
	seq  int
}

func newFixtureRecorder(base http.RoundTripper, dir string) *fixtureRecorder {
	if base == nil {
		base = http.DefaultTransport
	}
	return &fixtureRecorder{base: base, dir: dir}
}

func (r *fixtureRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil {
		return r.base.RoundTrip(req)
	}
	var requestBody []byte
	record := req.Method == http.MethodPost && req.URL != nil &&
		strings.HasSuffix(req.URL.Path, "/earsiv-services/dispatch")
	if record && req.Body != nil {
		data, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		requestBody = data
		req.Body = io.NopCloser(bytes.NewReader(data))
	}
	resp, err := r.base.RoundTrip(req)
	if err != nil || resp == nil || !record || len(requestBody) == 0 {
		return resp, err
	}
	responseBody, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(responseBody))
	if readErr != nil {
		return resp, readErr
	}
	r.record(requestBody, resp.StatusCode, responseBody)
	return resp, nil
}

func (r *fixtureRecorder) record(requestBody []byte, status int, responseBody []byte) {
	values, err := url.ParseQuery(string(requestBody))
	if err != nil {
		return
	}
	command := strings.TrimSpace(values.Get("cmd"))
	if command == "" {
		return
	}
	response := any(string(responseBody))
	if json.Valid(responseBody) {
		var parsed any
		if json.Unmarshal(responseBody, &parsed) == nil {
			response = redactFixtureValue(parsed)
		}
	}
	r.mu.Lock()
	r.seq++
	seq := r.seq
	r.mu.Unlock()
	document := map[string]any{
		"command":  command,
		"pageName": values.Get("pageName"),
		"status":   status,
		"response": response,
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return
	}
	filename := fmt.Sprintf("%03d_%s.json", seq, sanitizeFixtureName(command))
	_ = os.WriteFile(filepath.Join(r.dir, filename), append(data, '\n'), 0o600)
}

func redactFixtureValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, entry := range typed {
			switch strings.ToLower(key) {
			case "token", "sifre", "sifre2", "password", "parola":
				typed[key] = "REDACTED"
			default:
				typed[key] = redactFixtureValue(entry)
			}
		}
		return typed
	case []any:
		for index := range typed {
			typed[index] = redactFixtureValue(typed[index])
		}
		return typed
	default:
		return value
	}
}

func sanitizeFixtureName(value string) string {
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-', char == '_':
			builder.WriteRune(char)
		default:
			builder.WriteByte('_')
		}
	}
	name := builder.String()
	if len(name) > 80 {
		name = name[:80]
	}
	if name == "" {
		return "command"
	}
	return name
}

func TestFixtureRecorderWritesRedactedDispatchFixture(t *testing.T) {
	dir := t.TempDir()
	var receivedJP string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		receivedJP = r.Form.Get("jp")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"ok":true,"token":"secret-token"},"metadata":{}}`))
	}))
	defer server.Close()
	client := NewClient(
		WithBaseURL(server.URL),
		WithHTTPClient(&http.Client{Transport: newFixtureRecorder(http.DefaultTransport, dir)}),
	)
	client.setToken("token")
	if _, err := client.Dispatch(context.Background(), CommandInvoiceGet, PageInvoiceForm, map[string]string{"ettn": "ettn-1"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if receivedJP != `{"ettn":"ettn-1"}` {
		t.Fatalf("recorder did not restore request body: jp=%q", receivedJP)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("fixture entries = %d, %v", len(entries), err)
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("fixture JSON: %v", err)
	}
	if saved["command"] != CommandInvoiceGet || saved["pageName"] != PageInvoiceForm {
		t.Fatalf("fixture metadata = %#v", saved)
	}
	if strings.Contains(string(data), "secret-token") || !strings.Contains(string(data), "REDACTED") {
		t.Fatalf("fixture token was not redacted: %s", data)
	}
}
