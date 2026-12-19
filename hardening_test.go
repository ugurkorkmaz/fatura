package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCreateSingleMismatchedCandidateIsAmbiguous(t *testing.T) {
	var state []map[string]any
	created := false
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK(state)
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			created = true
			// The only new row belongs to someone else (different buyer).
			state = []map[string]any{{
				"ettn": "foreign-ettn", "belgeNumarasi": "OTHER",
				"aliciVknTckn": "22222222222", "aliciUnvanAdSoyad": "Other Buyer",
				"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
			}}
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	got, err := client.CreateInvoice(context.Background(), minimalInvoice())
	if got != nil {
		t.Fatalf("created = %#v, want nil", got)
	}
	if !errors.Is(err, ErrAmbiguousResult) {
		t.Fatalf("expected ErrAmbiguousResult, got %v", err)
	}
	var ambiguous *AmbiguousResultError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("expected *AmbiguousResultError, got %T", err)
	}
	if len(ambiguous.Candidates) != 1 || ambiguous.Candidates[0].Ettn != "foreign-ettn" {
		t.Errorf("candidates = %#v", ambiguous.Candidates)
	}
	if !created {
		t.Fatal("create command was not sent")
	}
}

func TestNilContextBusyRetryAndCanceledLock(t *testing.T) {
	busyBody := "Teknik bir hata oluştu.<br><br>Yoğunluk sebebiyle işlem tamamlanamadı. Daha sonra tekrar deneyiniz.<br><br>Hata kodu: 4"
	calls := 0
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if calls == 1 {
			return dispatchOK(busyBody)
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithBusyRetry(2, time.Millisecond))
	client.setToken("tok")
	// A nil context must not panic in the busy-retry sleep path.
	var nilCtx context.Context
	user, err := client.GetUser(nilCtx)
	if err != nil || user.VknTckn != "1111111111" {
		t.Fatalf("GetUser(nil) = %#v, %v", user, err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}

	// A canceled context fails before touching the network or the queue.
	_, unused := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		t.Errorf("network must not be called")
		return dispatchOK("")
	})
	lockedClient := NewClient(WithBaseURL(unused.URL))
	lockedClient.setToken("tok")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	inv := minimalInvoice()
	inv.Ettn = "b1537ec7-020d-47e2-9bb7-8e2b72c441ad"
	inv.DocumentNumber = "GIB1"
	err = lockedClient.UpdateInvoice(ctx, inv)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Op != "UpdateDraft" {
		t.Fatalf("expected UpdateDraft APIError, got %#v", err)
	}
	if unused.count() != 0 {
		t.Fatalf("canceled update sent %d requests", unused.count())
	}
}

func TestListDateRangeCalendarDaysIndependentOfLocation(t *testing.T) {
	minus10 := time.FixedZone("UTC-10", -10*3600)
	plus14 := time.FixedZone("UTC+14", 14*3600)

	sameStart := time.Date(2026, 9, 8, 15, 30, 0, 0, minus10)
	sameEnd := time.Date(2026, 9, 8, 0, 0, 0, 0, plus14)
	s, e, err := normalizeDateRange(sameStart, sameEnd)
	if err != nil {
		t.Fatalf("same calendar day in different zones should be valid: %v", err)
	}
	if s.Format("02/01/2006") != "08/09/2026" || e.Format("02/01/2006") != "08/09/2026" {
		t.Fatalf("normalized range = %s .. %s", s.Format("02/01/2006"), e.Format("02/01/2006"))
	}

	var payloads []map[string]any
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		var payload map[string]any
		if err := json.Unmarshal([]byte(rec.Form.Get("jp")), &payload); err != nil {
			t.Fatal(err)
		}
		payloads = append(payloads, payload)
		return dispatchOK([]any{})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, minus10)
	end := time.Date(2026, 9, 8, 0, 0, 0, 0, plus14)
	docs, err := client.ListDrafts(context.Background(), start, end)
	if err != nil || len(docs) != 0 {
		t.Fatalf("ListDrafts = %#v, %v", docs, err)
	}
	if len(payloads) != 2 {
		t.Fatalf("chunks = %d, want 2: %#v", len(payloads), payloads)
	}
	assertEqual(t, "first start", payloads[0]["baslangic"], "01/09/2026")
	assertEqual(t, "first end", payloads[0]["bitis"], "07/09/2026")
	assertEqual(t, "second start", payloads[1]["baslangic"], "08/09/2026")
	assertEqual(t, "second end", payloads[1]["bitis"], "08/09/2026")
	if _, _, err := normalizeDateRange(time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("end before start should still fail")
	}
}

func TestEnvelopeMustBeJSONObject(t *testing.T) {
	for _, body := range []string{"null", "[]", `"text"`, "", "   "} {
		if _, err := decodeEnvelope("op", "cmd", "page", []byte(body)); err == nil {
			t.Errorf("decodeEnvelope(%q) should fail", body)
		}
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return http.StatusOK, "application/json", []byte("null")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	if _, err := client.Dispatch(context.Background(), "CUSTOM", "PAGE", nil); err == nil {
		t.Fatal("null envelope must be an error")
	}
}

func TestCrossHostRedirectIsRefusedWithoutTokenLeak(t *testing.T) {
	var targetCalls int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetCalls++
		_, _ = w.Write([]byte("steal"))
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal?token="+r.URL.Query().Get("token"), http.StatusFound)
	}))
	defer origin.Close()

	client := NewClient(WithBaseURL(origin.URL), WithRetry(1, 0))
	client.setToken("secret-token")
	_, err := client.DownloadDocument(context.Background(), "ettn", ApprovalApproved)
	if err == nil {
		t.Fatal("expected cross-host redirect error")
	}
	if targetCalls != 0 {
		t.Fatalf("redirect target received %d requests", targetCalls)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error leaked token: %v", err)
	}
	if !strings.Contains(err.Error(), "refused cross-host redirect") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSameHostRedirectStripsTokenFromReferer(t *testing.T) {
	var mu sync.Mutex
	var finalReferer string
	var finalCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathDownload:
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			mu.Lock()
			finalCalls++
			finalReferer = r.Header.Get("Referer")
			mu.Unlock()
			_, _ = w.Write([]byte("PK\x03\x04redirected-zip"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))
	client.setToken("secret-token")
	data, err := client.DownloadDocument(context.Background(), "ettn", ApprovalApproved)
	if err != nil || string(data) != "PK\x03\x04redirected-zip" {
		t.Fatalf("DownloadDocument = %q, %v", data, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if finalCalls != 1 {
		t.Fatalf("final calls = %d", finalCalls)
	}
	if strings.Contains(finalReferer, "secret-token") || strings.Contains(finalReferer, "token=") {
		t.Fatalf("referer leaked token: %q", finalReferer)
	}
}

func TestReadOnlyRetriesTooManyRequests(t *testing.T) {
	var calls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if calls < 3 {
			return http.StatusTooManyRequests, "application/json", []byte(`{"error":"1","messages":[{"text":"slow down"}]}`)
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(3, time.Millisecond))
	client.setToken("tok")
	if _, err := client.GetUser(context.Background()); err != nil {
		t.Fatalf("GetUser after 429 retries: %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}

	var createCalls int
	_, mutationPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") == "EARSIV_PORTAL_FATURA_OLUSTUR" {
			createCalls++
			return http.StatusTooManyRequests, "application/json", []byte(`{"error":"1","messages":[{"text":"slow down"}]}`)
		}
		return dispatchOK([]any{})
	})
	mutationClient := NewClient(WithBaseURL(mutationPortal.URL), WithRetry(4, time.Millisecond))
	mutationClient.setToken("tok")
	if _, err := mutationClient.CreateInvoice(context.Background(), minimalInvoice()); err == nil {
		t.Fatal("expected create 429 error")
	}
	if createCalls != 1 {
		t.Fatalf("createCalls = %d; mutations must not retry on 429", createCalls)
	}
}

func TestDecodeListHandlesNullWrappersAndObjectErrors(t *testing.T) {
	doc := `{"ettn":"e1","belgeNumarasi":"N1","belgeTarihi":"03-09-2026","belgeTuru":"FATURA","onayDurumu":"Onaylanmadı"}`
	for _, body := range []string{
		`{"content":null,"list":[` + doc + `]}`,
		`{"content":"","items":[` + doc + `]}`,
	} {
		docs, err := (&Client{}).decodeDocumentList(cmdDraftList, json.RawMessage(body))
		if err != nil || len(docs) != 1 || docs[0].Ettn != "e1" {
			t.Errorf("decodeDocumentList(%s) = %#v, %v", body, docs, err)
		}
	}
	for _, body := range []string{
		`{"content":null,"list":null}`,
		`{"items":""}`,
	} {
		docs, err := (&Client{}).decodeDocumentList(cmdDraftList, json.RawMessage(body))
		if err != nil || len(docs) != 0 {
			t.Errorf("decodeDocumentList(%s) = %#v, %v", body, docs, err)
		}
	}
	if _, err := (&Client{}).decodeDocumentList(cmdDraftList, json.RawMessage(`{"error":"document error"}`)); err == nil {
		t.Error("object error in document list should fail")
	}
	if _, err := (&Client{}).decodeIncomingExternalList(cmdIncomingExternal, json.RawMessage(`{"error":"external error"}`)); err == nil {
		t.Error("object error in external list should fail")
	}
	sessionClient := NewClient()
	sessionClient.setToken("expired")
	if _, err := sessionClient.decodeIncomingExternalList(cmdIncomingExternal, json.RawMessage(`{"error":"Oturum süreniz doldu"}`)); !errors.Is(err, ErrSessionExpired) {
		t.Errorf("expected ErrSessionExpired, got %v", err)
	}
	if sessionClient.Token() != "" {
		t.Error("session error should clear token")
	}
	if _, err := (&Client{}).normalizeRequestList(cmdRequestList, json.RawMessage(`{"error":"request error"}`)); err == nil {
		t.Error("object error in request list should fail")
	}
}

func TestGetDocumentHTMLRejectsPlainTextErrorsAndEmptyViews(t *testing.T) {
	cases := []struct {
		name       string
		data       string
		wantErr    bool
		sessionErr bool
		defect     bool
	}{
		{name: "empty", data: "", wantErr: true},
		{name: "spaces", data: "   ", wantErr: true},
		{name: "plain text", data: "plain text", wantErr: true},
		{name: "failure marker", data: "İşlem başarısız oldu", wantErr: true},
		{name: "session", data: "Oturum süreniz dolmuştur", wantErr: true, sessionErr: true},
		{name: "defect", data: "String index out of range: 4", wantErr: true, defect: true},
		{name: "html", data: "<html><body>ok</body></html>", wantErr: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return dispatchOK(tc.data)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			html, err := client.GetDocumentHTML(context.Background(), "ettn", ApprovalApproved)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got html %q", html)
			}
			if !tc.wantErr && (err != nil || html != tc.data) {
				t.Fatalf("GetDocumentHTML = %q, %v", html, err)
			}
			if tc.sessionErr && !errors.Is(err, ErrSessionExpired) {
				t.Fatalf("expected ErrSessionExpired, got %v", err)
			}
			if tc.sessionErr && client.Token() != "" {
				t.Fatal("session error must clear token")
			}
			if tc.defect && !errors.Is(err, ErrPortalDefect) {
				t.Fatalf("expected ErrPortalDefect, got %v", err)
			}
		})
	}
}

func TestTruncateTextAndRedactionEdgeCases(t *testing.T) {
	if got := truncateText("İstanbul", 1); got != "..." {
		t.Errorf("truncateText multibyte cut = %q", got)
	}
	if got := truncateText("İstanbul", 2); got != "İ..." {
		t.Errorf("truncateText multibyte boundary = %q", got)
	}
	// A malformed URL error must still have token values masked.
	err := redactRequestError(&url.Error{Op: "Get", URL: "http://[::1/download?token=secret", Err: errors.New("boom")})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("malformed URL redaction leaked token: %v", err)
	}
}
