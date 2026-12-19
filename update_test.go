package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestUpdateInvoiceSendsInPlaceUpdatePayload(t *testing.T) {
	var calls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if rec.Form.Get("cmd") != "EARSIV_PORTAL_FATURA_OLUSTUR" {
			return dispatchError("unexpected cmd")
		}
		return dispatchOK("Faturanız başarıyla oluşturulmuştur. Düzenlenen Belgeler menüsünden faturanıza ulaşabilirsiniz.")
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(5, time.Millisecond))
	client.setToken("tok")

	inv := minimalInvoice()
	inv.Ettn = "b1537ec7-020d-47e2-9bb7-8e2b72c441ad"
	inv.DocumentNumber = "GIB2026000005813"
	inv.Note = "updated note"
	if err := client.UpdateInvoice(context.Background(), inv); err != nil {
		t.Fatalf("UpdateInvoice: %v", err)
	}
	if calls != 1 || portal.count() != 1 {
		t.Fatalf("update should send one request, got calls=%d count=%d", calls, portal.count())
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "update cmd", cmd, "EARSIV_PORTAL_FATURA_OLUSTUR")
	assertEqual(t, "update page", page, "RG_BASITFATURA")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["faturaUuid"] != inv.Ettn {
		t.Errorf("faturaUuid = %v, want %v", payload["faturaUuid"], inv.Ettn)
	}
	if payload["belgeNumarasi"] != inv.DocumentNumber {
		t.Errorf("belgeNumarasi = %v, want %v", payload["belgeNumarasi"], inv.DocumentNumber)
	}
	if payload["not"] != "updated note" {
		t.Errorf("not = %v", payload["not"])
	}
	if payload["odenecekTutar"] != "240.00" || payload["matrah"] != "200.00" {
		t.Errorf("totals not computed: %v %v", payload["odenecekTutar"], payload["matrah"])
	}
}

func TestUpdateDraftValidationAndErrors(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Faturanız başarıyla oluşturulmuştur")
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(5, time.Millisecond))
	client.setToken("tok")

	// Missing identifier fields: no network call.
	inv := minimalInvoice()
	err := client.UpdateInvoice(context.Background(), inv)
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}
	paths := map[string]bool{}
	for _, issue := range verr.Issues {
		paths[issue.Path] = true
	}
	if !paths["ettn"] || !paths["documentNumber"] || len(verr.Issues) != 2 {
		t.Errorf("issues = %#v", verr.Issues)
	}
	if portal.count() != 0 {
		t.Errorf("validation failure must not hit network")
	}

	// Invalid UUID.
	inv.Ettn = "not-a-uuid"
	inv.DocumentNumber = "GIB1"
	err = client.UpdateInvoice(context.Background(), inv)
	if !errors.As(err, &verr) || len(verr.Issues) != 1 || verr.Issues[0].Path != "ettn" {
		t.Fatalf("expected ETTN validation error, got %v", err)
	}
	if portal.count() != 0 {
		t.Fatal("invalid UUID must not hit network")
	}

	// UpdateDraft accepts a value invoice too.
	valid := minimalInvoice()
	valid.Ettn = "b1537ec7-020d-47e2-9bb7-8e2b72c441ad"
	valid.DocumentNumber = "GIB2026000005813"
	if err := client.UpdateDraft(context.Background(), *valid); err != nil {
		t.Fatalf("UpdateDraft value: %v", err)
	}
	if portal.count() != 1 {
		t.Errorf("expected one request, got %d", portal.count())
	}

	// Unsupported model and nil values.
	if err := client.UpdateDraft(context.Background(), "not-a-model"); !errors.Is(err, ErrUnsupportedModel) {
		t.Errorf("unsupported model error = %v", err)
	}
	if err := client.UpdateDraft(context.Background(), (*entity.Invoice)(nil)); err == nil {
		t.Fatal("nil invoice should fail")
	}

	// A create call must reject an invoice carrying an ETTN.
	_, createErr := client.CreateDraft(context.Background(), valid)
	if !errors.As(createErr, &verr) || len(verr.Issues) != 1 || verr.Issues[0].Path != "ettn" {
		t.Fatalf("create with ETTN should fail validation, got %v", createErr)
	}

	// Update failure (portal busy) is not retried even with WithRetry configured.
	busyCalls := 0
	_, busyPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		busyCalls++
		return dispatchOK("Teknik bir hata oluştu.<br><br>Yoğunluk sebebiyle işlem tamamlanamadı. Daha sonra tekrar deneyiniz.<br><br>Hata kodu: 4")
	})
	busyClient := NewClient(WithBaseURL(busyPortal.URL), WithRetry(5, time.Millisecond))
	busyClient.setToken("tok")
	err = busyClient.UpdateInvoice(context.Background(), valid)
	if !errors.Is(err, ErrPortalBusy) {
		t.Fatalf("expected ErrPortalBusy, got %v", err)
	}
	if busyCalls != 1 {
		t.Errorf("update must not retry, calls = %d", busyCalls)
	}
}

func TestIsValidUUID(t *testing.T) {
	valid := []string{
		"b1537ec7-020d-47e2-9bb7-8e2b72c441ad",
		"B1537EC7-020D-47E2-9BB7-8E2B72C441AD",
	}
	for _, value := range valid {
		if !entity.IsValidUUID(value) {
			t.Errorf("%q should be valid", value)
		}
	}
	invalid := []string{
		"", "short", "b1537ec7-020d-47e2-9bb7-8e2b72c441a",
		"b1537ec7-020d-47e2-9bb7-8e2b72c441ag",
		"b1537ec7020d-47e2-9bb7-8e2b72c441ad-",
		"b1537ec7-020d-47e2-9bb7-8e2b72c441adx",
	}
	for _, value := range invalid {
		if entity.IsValidUUID(value) {
			t.Errorf("%q should be invalid", value)
		}
	}
}
