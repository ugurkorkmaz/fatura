package fatura

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestCreateAmbiguityReturnsCandidatesAndDoesNotRetry(t *testing.T) {
	var createCalls int
	var mu sync.Mutex
	var state []map[string]any
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK(state)
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			mu.Lock()
			createCalls++
			// Simulate two new records with the same buyer/date.
			state = []map[string]any{
				{
					"ettn": "11111111-1111-4111-8111-000000000001", "belgeNumarasi": "A",
					"aliciVknTckn": "11111111111", "aliciUnvanAdSoyad": "",
					"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
				},
				{
					"ettn": "11111111-1111-4111-8111-000000000002", "belgeNumarasi": "B",
					"aliciVknTckn": "11111111111", "aliciUnvanAdSoyad": "",
					"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
				},
			}
			mu.Unlock()
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(4, time.Millisecond))
	client.setToken("tok")

	created, err := client.CreateInvoice(context.Background(), minimalInvoice())
	if created != nil {
		t.Fatalf("created should be nil, got %#v", created)
	}
	if err == nil {
		t.Fatal("expected ambiguous error")
	}
	if !errors.Is(err, ErrAmbiguousResult) {
		t.Fatalf("error should match ErrAmbiguousResult: %v", err)
	}
	var ambiguous *AmbiguousResultError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("expected *AmbiguousResultError, got %T", err)
	}
	if len(ambiguous.Candidates) != 2 {
		t.Errorf("candidates = %d, want 2", len(ambiguous.Candidates))
	}
	if createCalls != 1 {
		t.Errorf("mutation must not be retried, createCalls = %d", createCalls)
	}
}

func TestCreateNarrowsMultipleNewRowsByHint(t *testing.T) {
	var state []map[string]any
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK(state)
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			state = []map[string]any{
				{
					"ettn": "other", "belgeNumarasi": "OTHER",
					"aliciVknTckn": "11111111111", "aliciUnvanAdSoyad": "Başka Alıcı",
					"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
				},
				{
					"ettn": "mine", "belgeNumarasi": "MINE",
					"aliciVknTckn": "11111111111", "aliciUnvanAdSoyad": "Ali Yılmaz",
					"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
				},
			}
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	created, err := client.CreateInvoice(context.Background(), minimalInvoice())
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	if created.Ettn != "mine" || created.DocumentNumber != "MINE" {
		t.Errorf("created = %#v", created)
	}
}

func TestCreateZeroNewRowsReturnsAmbiguousWithFullList(t *testing.T) {
	existing := map[string]any{
		"ettn": "existing", "belgeNumarasi": "EXISTING",
		"aliciVknTckn": "11111111111", "aliciUnvanAdSoyad": "Ali Yılmaz",
		"belgeTarihi": "05-09-2026", "belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK([]any{existing})
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.CreateInvoice(context.Background(), minimalInvoice())
	var ambiguous *AmbiguousResultError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("expected *AmbiguousResultError, got %T: %v", err, err)
	}
	if len(ambiguous.Candidates) != 1 || ambiguous.Candidates[0].Ettn != "existing" {
		t.Errorf("candidates should be after list = %#v", ambiguous.Candidates)
	}
}

func TestCreateAfterListFailureReturnsAmbiguous(t *testing.T) {
	listCalls := 0
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			listCalls++
			if listCalls >= 2 {
				return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"liste hatası"}]}`)
			}
			return dispatchOK([]any{})
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(1, 0))
	client.setToken("tok")
	_, err := client.CreateInvoice(context.Background(), minimalInvoice())
	if !errors.Is(err, ErrAmbiguousResult) {
		t.Fatalf("expected ErrAmbiguousResult after list failure, got %v", err)
	}
	var ambiguous *AmbiguousResultError
	if !errors.As(err, &ambiguous) || ambiguous.Cause == nil {
		t.Fatalf("expected cause-bearing ambiguous error, got %#v", err)
	}
	if listCalls != 2 {
		t.Errorf("expected before-list and failed after-list = 2 calls, got %d", listCalls)
	}
}

func TestConcurrentCreatesAreSerializedAndResolveDistinctDocuments(t *testing.T) {
	client, _, state := newCreateTestPortal(t, nil, 25*time.Millisecond)
	// Run two concurrent creates through the same client against the shared state.
	var wg sync.WaitGroup
	results := make(chan *entity.CreatedDocument, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			created, err := client.CreateInvoice(context.Background(), minimalInvoice())
			if err != nil {
				errs <- err
				return
			}
			results <- created
		}()
	}
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		t.Fatalf("concurrent create failed: %v", err)
	}
	var docs []*entity.CreatedDocument
	for doc := range results {
		docs = append(docs, doc)
	}
	if len(docs) != 2 {
		t.Fatalf("results = %d", len(docs))
	}
	if docs[0].Ettn == docs[1].Ettn {
		t.Errorf("ETTNs are identical: %s", docs[0].Ettn)
	}
	if got := len(state.snapshot()); got != 2 {
		t.Errorf("portal state docs = %d, want 2", got)
	}
}

func TestRetryOnlyForReadOnlyCommands(t *testing.T) {
	var readCalls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") == "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR" {
			readCalls++
			if readCalls < 3 {
				return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"geçici sunucu hatası"}]}`)
			}
			return dispatchOK(map[string]any{"vknTckn": "1111111111"})
		}
		return dispatchError("unexpected")
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(3, time.Millisecond))
	client.setToken("tok")
	user, err := client.GetUser(context.Background())
	if err != nil || user.VknTckn != "1111111111" {
		t.Fatalf("GetUser = %#v, %v", user, err)
	}
	if readCalls != 3 {
		t.Errorf("readCalls = %d, want 3", readCalls)
	}

	// A mutation command (create) is sent only once even if it returns 500.
	var createCalls int
	_, mutationPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd := rec.Form.Get("cmd")
		switch cmd {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK([]any{})
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			createCalls++
			return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"sunucu hatası"}]}`)
		default:
			return dispatchError("unexpected")
		}
	})
	mutationClient := NewClient(WithBaseURL(mutationPortal.URL), WithRetry(4, time.Millisecond))
	mutationClient.setToken("tok")
	if _, err := mutationClient.CreateInvoice(context.Background(), minimalInvoice()); err == nil {
		t.Fatal("expected create server error")
	}
	if createCalls != 1 {
		t.Errorf("createCalls = %d, mutation must be sent once", createCalls)
	}
}

func TestSessionTimeoutPatternClearsToken(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("İşleminiz zaman aşımına uğradı")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.Dispatch(context.Background(), "CUSTOM", "PAGE", nil)
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	if client.Token() != "" {
		t.Error("token must be cleared on session timeout text")
	}
}

func TestNetworkErrorRedactsDownloadToken(t *testing.T) {
	client := NewClient(WithBaseURL("http://127.0.0.1:1"), WithTimeout(100*time.Millisecond), WithRetry(1, 0))
	client.setToken("super-secret-token")
	_, err := client.DownloadDocument(context.Background(), "ettn", ApprovalApproved)
	if err == nil {
		t.Fatal("expected connection error")
	}
	if strings.Contains(err.Error(), "super-secret-token") {
		t.Fatalf("error leaked token: %v", err)
	}
	if !strings.Contains(err.Error(), "token=%2A%2A%2A") && !strings.Contains(err.Error(), "token=***") {
		t.Logf("redacted error: %v", err)
	}
}
