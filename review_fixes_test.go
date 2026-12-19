package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestSignDraftsPreservesDocumentTypes(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"sonuc": "1"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	docs := fixtureDocuments(t)
	docs = append(docs, entity.Document{
		Ettn: "manual-ettn", DocumentNumber: "MAN-1", BuyerTaxOrIdentityNumber: "1111111111",
		BuyerName: "Ali Yılmaz", Date: "03/09/2026", DocumentType: "   ", ApprovalStatus: ApprovalNotApproved,
	})
	if err := client.SignDrafts(context.Background(), "oid", "123456", docs); err != nil {
		t.Fatalf("SignDrafts: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(portal.last().Form.Get("jp")), &payload); err != nil {
		t.Fatal(err)
	}
	rows := payload["DATA"].([]any)
	wantTypes := []string{
		"FATURA", "MÜSTAHSİL MAKBUZU", "SERBEST MESLEK MAKBUZU", "FATURA", "FATURA",
	}
	if len(rows) != len(wantTypes) {
		t.Fatalf("signing rows = %d, want %d", len(rows), len(wantTypes))
	}
	for i, row := range rows {
		got := row.(map[string]any)["belgeTuru"]
		if got != wantTypes[i] {
			t.Errorf("row %d belgeTuru = %v, want %q", i, got, wantTypes[i])
		}
	}
}

func TestCancelDraftSearchesBuyukListAndMatchesETTNCaseInsensitively(t *testing.T) {
	docs := fixtureDocuments(t)
	target := docs[1] // producer receipt row
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case CommandDraftList:
			return dispatchOK(json.RawMessage(mustJSON(docs)))
		case CommandInvoiceDelete:
			return dispatchOK("1 fatura başarıyla silindi.")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	if err := client.CancelDraft(context.Background(), strings.ToUpper(target.Ettn), "receipt cleanup", day); err != nil {
		t.Fatalf("CancelDraft: %v", err)
	}
	listRec := portal.request(0)
	if listRec.Form.Get("pageName") != PageDrafts {
		t.Errorf("list page = %q, want %q", listRec.Form.Get("pageName"), PageDrafts)
	}
	var listPayload map[string]any
	if err := json.Unmarshal([]byte(listRec.Form.Get("jp")), &listPayload); err != nil {
		t.Fatal(err)
	}
	if listPayload["hangiTip"] != HangiTipBuyuk {
		t.Errorf("list hangiTip = %v, want %q", listPayload["hangiTip"], HangiTipBuyuk)
	}
	deleteRec := portal.last()
	if deleteRec.Form.Get("cmd") != CommandInvoiceDelete {
		t.Fatalf("last cmd = %q, want %q", deleteRec.Form.Get("cmd"), CommandInvoiceDelete)
	}
}

func TestDeleteDraftsAcceptsTolerantCountMessages(t *testing.T) {
	docs := fixtureDocuments(t)[:2]
	for _, message := range []string{
		"2 fatura başarıyla silindi.",
		"2 Fatura başarıyla silindi.",
		"Toplam 2 adet fatura başarıyla silindi.",
		"2 ADET FATURA BAŞARIYLA SİLİNDİ.",
		"2 belge başarıyla silindi.",
	} {
		t.Run(message, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return dispatchOK(message)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			if err := client.DeleteDrafts(context.Background(), docs, "cleanup"); err != nil {
				t.Fatalf("DeleteDrafts(%q): %v", message, err)
			}
		})
	}
}

func TestIsAmbiguousCreateError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"not logged in", ErrNotLoggedIn, false},
		{"session expired", &APIError{Err: ErrSessionExpired}, false},
		{"portal busy", &APIError{Err: ErrPortalBusy}, false},
		{"portal defect", &APIError{Err: ErrPortalDefect}, false},
		{"business error", &APIError{Message: "buyer invalid"}, false},
		{"portal code error", &APIError{Code: "2-1"}, false},
		{"http 400", &APIError{StatusCode: 400, Message: "bad request"}, false},
		{"http 408", &APIError{StatusCode: http.StatusRequestTimeout}, true},
		{"http 429", &APIError{StatusCode: http.StatusTooManyRequests, Message: "slow down"}, false},
		{"http 500", &APIError{StatusCode: http.StatusInternalServerError, Message: "server error"}, true},
		{"network error", &APIError{Err: errors.New("connection reset")}, true},
		{"decode error", &APIError{Err: errors.New("decode response")}, true},
		{"timeout", &APIError{Err: ErrTimeout}, true},
		{"plain error", errors.New("network unavailable"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAmbiguousCreateError(tc.err); got != tc.want {
				t.Errorf("isAmbiguousCreateError(%#v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestCreateAmbiguousOnServerErrorAndNetworkDrop(t *testing.T) {
	t.Run("http 500", func(t *testing.T) {
		var createCalls atomic.Int64
		_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
			switch rec.Form.Get("cmd") {
			case CommandDraftList:
				return dispatchOK([]any{})
			case CommandInvoiceCreate:
				createCalls.Add(1)
				return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"server failed"}]}`)
			default:
				return dispatchError("unexpected")
			}
		})
		client := NewClient(WithBaseURL(portal.URL), WithRetry(4, 0))
		client.setToken("tok")
		_, err := client.CreateInvoice(context.Background(), minimalInvoice())
		if !errors.Is(err, ErrAmbiguousResult) {
			t.Fatalf("expected ErrAmbiguousResult, got %v", err)
		}
		var ambiguous *AmbiguousResultError
		if !errors.As(err, &ambiguous) || ambiguous.Command != CommandInvoiceCreate {
			t.Fatalf("ambiguous error = %#v", err)
		}
		var apiErr *APIError
		if !errors.As(ambiguous.Cause, &apiErr) || apiErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("ambiguous cause = %#v", ambiguous.Cause)
		}
		if got := createCalls.Load(); got != 1 {
			t.Fatalf("createCalls = %d, mutation must not retry", got)
		}
	})

	t.Run("network drop", func(t *testing.T) {
		var createCalls atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			switch r.Form.Get("cmd") {
			case CommandDraftList:
				status, contentType, body := dispatchOK([]any{})
				w.Header().Set("Content-Type", contentType)
				w.WriteHeader(status)
				_, _ = w.Write(body)
			case CommandInvoiceCreate:
				createCalls.Add(1)
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					http.Error(w, "no hijack", http.StatusInternalServerError)
					return
				}
				conn, _, err := hijacker.Hijack()
				if err != nil {
					http.Error(w, "hijack failed", http.StatusInternalServerError)
					return
				}
				_ = conn.Close()
			default:
				http.Error(w, "unexpected", http.StatusBadRequest)
			}
		}))
		defer server.Close()
		client := NewClient(WithBaseURL(server.URL), WithRetry(1, 0))
		client.setToken("tok")
		_, err := client.CreateInvoice(context.Background(), minimalInvoice())
		if !errors.Is(err, ErrAmbiguousResult) {
			t.Fatalf("expected ErrAmbiguousResult on dropped connection, got %v", err)
		}
		var ambiguous *AmbiguousResultError
		if !errors.As(err, &ambiguous) || ambiguous.Cause == nil {
			t.Fatalf("ambiguous error = %#v", err)
		}
		if got := createCalls.Load(); got != 1 {
			t.Fatalf("createCalls = %d, want 1", got)
		}
	})
}
