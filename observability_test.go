package fatura

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

type logCollector struct {
	mu      sync.Mutex
	entries []LogEntry
}

func (l *logCollector) Log(entry LogEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

func (l *logCollector) snapshot() []LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LogEntry(nil), l.entries...)
}

func TestLoggerRecordsSafeRequestMetadata(t *testing.T) {
	collector := &logCollector{}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithLogger(collector))
	client.setToken("super-secret-token")
	if _, err := client.GetUser(context.Background()); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	entries := collector.snapshot()
	if len(entries) == 0 {
		t.Fatal("expected log entries")
	}
	found := false
	for _, entry := range entries {
		if entry.Event == "request" && entry.Op == cmdUserGet.Name {
			found = true
			if entry.Level != "debug" || entry.Method != http.MethodPost || entry.Path != pathDispatch ||
				entry.StatusCode != 200 || entry.Attempt != 1 || entry.CallID == "" {
				t.Errorf("unexpected success log entry: %#v", entry)
			}
		}
		if strings.Contains(entry.Path, "token=") || strings.Contains(entry.Error, "super-secret-token") {
			t.Errorf("log leaked secret: %#v", entry)
		}
	}
	if !found {
		t.Fatalf("GetUser request entry not found: %#v", entries)
	}
}

func TestLoggerRedactsTokenInNetworkErrors(t *testing.T) {
	collector := &logCollector{}
	client := NewClient(
		WithBaseURL("http://127.0.0.1:1"),
		WithTimeout(100*time.Millisecond),
		WithRetry(1, 0),
		WithLogger(collector),
	)
	client.setToken("super-secret-token")
	if _, err := client.DownloadDocument(context.Background(), "ettn", ApprovalApproved); err == nil {
		t.Fatal("expected network error")
	}
	for _, entry := range collector.snapshot() {
		if strings.Contains(entry.Error, "super-secret-token") || strings.Contains(entry.Path, "super-secret-token") {
			t.Fatalf("log leaked token: %#v", entry)
		}
	}
}

func TestTransportRetryLogsAndSetsAttempts(t *testing.T) {
	var calls int
	collector := &logCollector{}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if calls < 3 {
			return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"temporary"}]}`)
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(3, time.Millisecond), WithLogger(collector))
	client.setToken("tok")
	if _, err := client.GetUser(context.Background()); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	var retries, successes int
	for _, entry := range collector.snapshot() {
		switch entry.Event {
		case "request_retry":
			retries++
		case "request":
			successes++
		}
	}
	if retries != 2 || successes != 1 {
		t.Fatalf("log entries retry=%d success=%d: %#v", retries, successes, collector.snapshot())
	}

	_, failingPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return http.StatusBadGateway, "application/json", []byte(`{"error":"1","messages":[{"text":"bad gateway"}]}`)
	})
	failing := NewClient(WithBaseURL(failingPortal.URL), WithRetry(2, 0))
	failing.setToken("tok")
	_, err := failing.GetUser(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.Attempts != 2 || apiErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("APIError = %#v", apiErr)
	}
}

func TestPortalBusyRetryOnlyForReadOnlyCommands(t *testing.T) {
	var readCalls int
	busyBody := "Teknik bir hata oluştu.<br><br>Yoğunluk sebebiyle işlem tamamlanamadı. Daha sonra tekrar deneyiniz.<br><br>Hata kodu: 4"
	collector := &logCollector{}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		readCalls++
		if readCalls < 3 {
			return dispatchOK(busyBody)
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithBusyRetry(3, time.Millisecond), WithLogger(collector))
	client.setToken("tok")
	if _, err := client.GetUser(context.Background()); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if readCalls != 3 {
		t.Fatalf("readCalls = %d, want 3", readCalls)
	}
	busyLogs := 0
	for _, entry := range collector.snapshot() {
		if entry.Event == "busy_retry" {
			busyLogs++
		}
	}
	if busyLogs != 2 {
		t.Fatalf("busy_retry log entries = %d, want 2", busyLogs)
	}

	// Exhausted busy retries preserve Attempts on the final APIError.
	_, alwaysBusyPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(busyBody)
	})
	alwaysBusy := NewClient(WithBaseURL(alwaysBusyPortal.URL), WithBusyRetry(2, 0))
	alwaysBusy.setToken("tok")
	_, err := alwaysBusy.GetUser(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !errors.Is(err, ErrPortalBusy) || apiErr.Attempts != 2 {
		t.Fatalf("expected busy APIError with Attempts=2, got %#v", err)
	}

	// Mutations are never retried even when WithBusyRetry is configured.
	var createCalls int
	_, mutationPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK([]any{})
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			createCalls++
			return dispatchOK(busyBody)
		default:
			return dispatchError("unexpected")
		}
	})
	mutationClient := NewClient(WithBaseURL(mutationPortal.URL), WithBusyRetry(4, 0))
	mutationClient.setToken("tok")
	if _, err := mutationClient.CreateInvoice(context.Background(), minimalInvoice()); !errors.Is(err, ErrPortalBusy) {
		t.Fatalf("expected busy error from create, got %v", err)
	}
	if createCalls != 1 {
		t.Fatalf("createCalls = %d, mutation must not be retried", createCalls)
	}
}

func TestGetDownloadURL(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		t.Errorf("GetDownloadURL must not hit the network")
		return dispatchError("unexpected")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok-123")
	rawURL, err := client.GetDownloadURL("ettn-1", ApprovalApproved, document.SelfEmployedReceipt)
	if err != nil {
		t.Fatalf("GetDownloadURL: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if parsed.Path != pathDownload {
		t.Errorf("path = %q", parsed.Path)
	}
	q := parsed.Query()
	if q.Get("token") != "tok-123" || q.Get("ettn") != "ettn-1" ||
		q.Get("belgeTip") != "SERBEST MESLEK MAKBUZU" ||
		q.Get("onayDurumu") != ApprovalApproved || q.Get("cmd") != downloadCommand {
		t.Errorf("query = %v", q)
	}
	if portal.count() != 0 {
		t.Fatalf("network requests = %d, want 0", portal.count())
	}
	if _, err := client.GetDownloadURL("", ApprovalApproved); err == nil {
		t.Fatal("expected blank ettn error")
	}
	if _, err := client.GetDownloadURL("ettn", "bad"); err == nil {
		t.Fatal("expected approval status error")
	}
	if _, err := client.GetDownloadURL("ettn", ApprovalApproved, document.Type(999999)); err == nil {
		t.Fatal("expected unsupported type error")
	}
	loggedOut := NewClient(WithBaseURL(portal.URL))
	if _, err := loggedOut.GetDownloadURL("ettn", ApprovalApproved); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("expected ErrNotLoggedIn, got %v", err)
	}
}

func TestLoginWithTestUser(t *testing.T) {
	var esignCalls, loginCalls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Path {
		case pathEsign:
			esignCalls++
			if rec.Form.Get("assoscmd") != "kullaniciOner" {
				t.Errorf("esign assoscmd = %q", rec.Form.Get("assoscmd"))
			}
			return http.StatusOK, "application/json", []byte(`{"userid":"33333399"}`)
		case pathAssosLogin:
			loginCalls++
			if rec.Form.Get("userid") != "33333399" || rec.Form.Get("sifre") != "1" {
				t.Errorf("login form = %v", rec.Form)
			}
			return http.StatusOK, "application/json", []byte(`{"token":"tok-99"}`)
		default:
			return dispatchError("unexpected path")
		}
	})
	client := NewTestClient(WithBaseURL(portal.URL))
	username, password, err := client.LoginWithTestUser(context.Background())
	if err != nil {
		t.Fatalf("LoginWithTestUser: %v", err)
	}
	if username != "33333399" || password != "1" || client.Token() != "tok-99" {
		t.Fatalf("result = %q %q token=%q", username, password, client.Token())
	}
	if esignCalls != 1 || loginCalls != 1 {
		t.Fatalf("esign=%d login=%d", esignCalls, loginCalls)
	}

	prod := NewClient(WithBaseURL(portal.URL))
	if _, _, err := prod.LoginWithTestUser(context.Background()); err == nil {
		t.Fatal("LoginWithTestUser must fail in production")
	}
	if portal.count() != 2 {
		t.Fatalf("production call must not hit network, requests=%d", portal.count())
	}
}
