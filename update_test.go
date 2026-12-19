package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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

func TestUpdateProducerReceiptSendsUUIDAndPayload(t *testing.T) {
	var calls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if rec.Form.Get("cmd") != "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR" {
			return dispatchError("unexpected cmd")
		}
		return dispatchOK("Müstahsil Makbuzunuz başarıyla oluşturulmuştur")
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(5, time.Millisecond))
	client.setToken("tok")

	receipt := minimalProducer()
	receipt.Ettn = "22222222-3333-4444-8555-666666666666"
	receipt.DocumentNumber = "MM202600000001"
	receipt.Note = "updated producer note"
	if err := client.UpdateProducerReceipt(context.Background(), receipt); err != nil {
		t.Fatalf("UpdateProducerReceipt: %v", err)
	}
	if calls != 1 || portal.count() != 1 {
		t.Fatalf("calls=%d count=%d, want 1", calls, portal.count())
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "producer update cmd", cmd, "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR")
	assertEqual(t, "producer update page", page, "RG_MUSTAHSIL")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "producer uuid", payload["uuid"], receipt.Ettn)
	assertEqual(t, "producer belgeNumarasi", payload["belgeNumarasi"], receipt.DocumentNumber)
	assertEqual(t, "producer not", payload["not"], "updated producer note")
	if _, ok := payload["faturaUuid"]; ok {
		t.Errorf("producer payload must not contain faturaUuid")
	}
	if _, ok := payload["ettn"]; ok {
		t.Errorf("producer payload must not contain ettn")
	}
	assertEqual(t, "producer payable", payload["odenecekTutar"], "1176.00")
}

func TestUpdateSelfEmployedReceiptSendsETTNAndPayload(t *testing.T) {
	var calls int
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		if rec.Form.Get("cmd") != "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR" {
			return dispatchError("unexpected cmd")
		}
		return dispatchOK("Serbest Meslek Makbuzunuz başarıyla oluşturulmuştur")
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(5, time.Millisecond))
	client.setToken("tok")

	receipt := minimalSMM()
	receipt.Ettn = "33333333-4444-4555-8666-777777777777"
	receipt.DocumentNumber = "SMM202600000001"
	receipt.Description = "Updated description"
	if err := client.UpdateDraft(context.Background(), receipt); err != nil {
		t.Fatalf("UpdateDraft SMM: %v", err)
	}
	if calls != 1 || portal.count() != 1 {
		t.Fatalf("calls=%d count=%d, want 1", calls, portal.count())
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "smm update cmd", cmd, "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR")
	assertEqual(t, "smm update page", page, "RG_SERBEST")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "smm ettn", payload["ettn"], receipt.Ettn)
	assertEqual(t, "smm belgeNumarasi", payload["belgeNumarasi"], receipt.DocumentNumber)
	assertEqual(t, "smm aciklama", payload["aciklama"], "Updated description")
	if _, ok := payload["uuid"]; ok {
		t.Errorf("smm payload must not contain uuid")
	}
	if _, ok := payload["faturaUuid"]; ok {
		t.Errorf("smm payload must not contain faturaUuid")
	}
	assertEqual(t, "smm net", payload["netAlinanToplam"], "9000.00")

	// Value types are accepted too.
	valueClient := NewClient(WithBaseURL(portal.URL))
	valueClient.setToken("tok")
	if err := valueClient.UpdateDraft(context.Background(), *receipt); err != nil {
		t.Fatalf("UpdateDraft SMM value: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestUpdateDraftSerializesWithInFlightCreateSnapshot(t *testing.T) {
	oldEttn := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	newEttn := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	var mu sync.Mutex
	docs := []map[string]any{{
		"ettn": oldEttn, "belgeNumarasi": "OLD", "aliciVknTckn": "11111111111",
		"aliciUnvanAdSoyad": "Ali Yılmaz", "belgeTarihi": "04-09-2026",
		"belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
	}}
	var events []string
	createEntered := make(chan struct{})
	releaseCreate := make(chan struct{})
	var once sync.Once

	client, _ := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd := rec.Form.Get("cmd")
		switch cmd {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			var payload map[string]any
			_ = json.Unmarshal([]byte(rec.Form.Get("jp")), &payload)
			mu.Lock()
			events = append(events, "list:"+payload["baslangic"].(string))
			rows := make([]map[string]any, 0, len(docs))
			for _, doc := range docs {
				if doc["belgeTarihi"] == "05-09-2026" {
					copied := make(map[string]any, len(doc))
					for k, v := range doc {
						copied[k] = v
					}
					rows = append(rows, copied)
				}
			}
			mu.Unlock()
			return dispatchOK(rows)
		case "EARSIV_PORTAL_FATURA_OLUSTUR":
			var payload map[string]any
			_ = json.Unmarshal([]byte(rec.Form.Get("jp")), &payload)
			if uuid, ok := payload["faturaUuid"].(string); ok && uuid != "" {
				mu.Lock()
				events = append(events, "update:"+uuid)
				for _, doc := range docs {
					if doc["ettn"] == uuid {
						doc["belgeTarihi"] = "05-09-2026"
					}
				}
				mu.Unlock()
				return dispatchOK("Faturanız başarıyla oluşturulmuştur")
			}
			mu.Lock()
			events = append(events, "create")
			docs = append(docs, map[string]any{
				"ettn": newEttn, "belgeNumarasi": "NEW", "aliciVknTckn": "11111111111",
				"aliciUnvanAdSoyad": "Ali Yılmaz", "belgeTarihi": "05-09-2026",
				"belgeTuru": "FATURA", "onayDurumu": "Onaylanmadı",
			})
			mu.Unlock()
			once.Do(func() { close(createEntered) })
			<-releaseCreate
			return dispatchOK("Faturanız başarıyla oluşturulmuştur")
		default:
			return dispatchError("unexpected")
		}
	})
	client.setToken("tok")

	type createResult struct {
		doc *entity.CreatedDocument
		err error
	}
	createDone := make(chan createResult, 1)
	go func() {
		doc, err := client.CreateInvoice(context.Background(), minimalInvoice())
		createDone <- createResult{doc: doc, err: err}
	}()
	<-createEntered

	updateDone := make(chan error, 1)
	go func() {
		inv := minimalInvoice()
		inv.Ettn = oldEttn
		inv.DocumentNumber = "OLD"
		inv.Note = "date changed"
		updateDone <- client.UpdateInvoice(context.Background(), inv)
	}()
	time.Sleep(20 * time.Millisecond)
	select {
	case err := <-updateDone:
		t.Fatalf("update completed while create snapshot was in flight: %v", err)
	default:
	}
	close(releaseCreate)

	result := <-createDone
	if result.err != nil {
		t.Fatalf("create failed: %v", result.err)
	}
	if result.doc == nil || result.doc.Ettn != newEttn {
		t.Fatalf("created = %#v, want ETTN %s", result.doc, newEttn)
	}
	if err := <-updateDone; err != nil {
		t.Fatalf("update failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	wantEvents := []string{"list:05/09/2026", "create", "list:05/09/2026", "update:" + oldEttn}
	if len(events) != len(wantEvents) {
		t.Fatalf("events = %v, want %v", events, wantEvents)
	}
	for i := range wantEvents {
		if events[i] != wantEvents[i] {
			t.Fatalf("events = %v, want %v", events, wantEvents)
		}
	}
}

func TestUpdateReceiptValidationAndCreateRejection(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		t.Errorf("network must not be called on validation errors")
		return dispatchOK("")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	producer := minimalProducer()
	err := client.UpdateProducerReceipt(context.Background(), producer)
	var verr *entity.ValidationError
	if !errors.As(err, &verr) || len(verr.Issues) != 2 {
		t.Fatalf("producer missing ids error = %v", err)
	}
	smm := minimalSMM()
	err = client.UpdateSelfEmployedReceipt(context.Background(), smm)
	if !errors.As(err, &verr) || len(verr.Issues) != 2 {
		t.Fatalf("smm missing ids error = %v", err)
	}

	producer.Ettn = "bad-uuid"
	producer.DocumentNumber = "MM1"
	err = client.UpdateProducerReceipt(context.Background(), producer)
	if !errors.As(err, &verr) || len(verr.Issues) != 1 || verr.Issues[0].Path != "ettn" {
		t.Fatalf("producer invalid uuid error = %v", err)
	}
	smm.Ettn = "bad-uuid"
	smm.DocumentNumber = "SMM1"
	err = client.UpdateSelfEmployedReceipt(context.Background(), smm)
	if !errors.As(err, &verr) || len(verr.Issues) != 1 || verr.Issues[0].Path != "ettn" {
		t.Fatalf("smm invalid uuid error = %v", err)
	}

	// A payload validation error is returned before any request.
	badPayload := minimalProducer()
	badPayload.Ettn = "22222222-3333-4444-8555-666666666666"
	badPayload.DocumentNumber = "MM1"
	badPayload.Producer.TaxOrIdentityNumber = "123"
	if err := client.UpdateProducerReceipt(context.Background(), badPayload); err == nil {
		t.Fatal("expected payload validation error")
	}
	if portal.count() != 0 {
		t.Fatalf("validation errors hit network %d times", portal.count())
	}

	// CreateDraft rejects models carrying an ETTN for all three types.
	makeProducer := minimalProducer()
	makeProducer.Ettn = "22222222-3333-4444-8555-666666666666"
	if _, err := client.CreateProducerReceipt(context.Background(), makeProducer); !errors.As(err, &verr) || verr.Issues[0].Path != "ettn" {
		t.Errorf("CreateProducerReceipt with Ettn error = %v", err)
	}
	makeSMM := minimalSMM()
	makeSMM.Ettn = "33333333-4444-4555-8666-777777777777"
	if _, err := client.CreateSelfEmployedReceipt(context.Background(), makeSMM); !errors.As(err, &verr) || verr.Issues[0].Path != "ettn" {
		t.Errorf("CreateSelfEmployedReceipt with Ettn error = %v", err)
	}

	if err := client.UpdateDraft(context.Background(), (*entity.ProducerReceipt)(nil)); err == nil {
		t.Error("nil producer receipt should fail")
	}
	if err := client.UpdateDraft(context.Background(), (*entity.SelfEmployedReceipt)(nil)); err == nil {
		t.Error("nil SMM should fail")
	}
}
