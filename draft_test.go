package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
)

func minimalInvoice() *entity.Invoice {
	return &entity.Invoice{
		Date: "05/09/2026",
		Time: "14:35:00",
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			FirstName:           "Ali",
			LastName:            "Yılmaz",
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Hizmet", Quantity: 2, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
	}
}

func minimalProducer() *entity.ProducerReceipt {
	return &entity.ProducerReceipt{
		Date:     "05/09/2026",
		Time:     "10:00:00",
		Producer: entity.Producer{TaxOrIdentityNumber: "11111111111", FirstName: "Ayşe"},
		LineItems: []entity.ProducerItem{{
			Name: "Buğday", Quantity: 100, Unit: "KGM", UnitPrice: 12,
			TaxRates: entity.ProducerReceiptTaxRates{IncomeTaxWithholding: 2},
		}},
	}
}

func minimalSMM() *entity.SelfEmployedReceipt {
	return &entity.SelfEmployedReceipt{
		Date:  "05/09/2026",
		Time:  "11:00:00",
		Payer: entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "ÖRNEK A.Ş."},
		LineItems: []entity.SelfEmployedItem{{
			Description: "Danışmanlık", GrossFee: 10000, VATRate: 20,
			WithholdingRate: 20, VATWithholdingRate: 50,
		}},
	}
}

func findCreateRequest(t *testing.T, portal *testPortal, cmdName string) recordedRequest {
	t.Helper()
	var found recordedRequest
	for i := 0; i < portal.count(); i++ {
		rec := portal.request(i)
		if rec.Form.Get("cmd") == cmdName {
			found = rec
		}
	}
	if found.Form == nil {
		t.Fatalf("request for command %s not found", cmdName)
	}
	return found
}

func TestCreateDraftSendsComputedPayloadAndResolvesETTN(t *testing.T) {
	client, portal, _ := newCreateTestPortal(t, nil, 0)

	created, err := client.CreateInvoice(context.Background(), minimalInvoice())
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	assertEqual(t, "created ettn", created.Ettn, "11111111-1111-4111-8111-000000000001")
	assertEqual(t, "created documentNumber", created.DocumentNumber, "INV-1")
	assertEqual(t, "created date", created.Date, "05/09/2026")
	assertEqual(t, "created approval", created.ApprovalStatus, "Onaylanmadı")
	if portal.count() != 3 {
		t.Fatalf("create should make before-list + create + after-list (3 requests), got %d", portal.count())
	}
	// Order: list -> create -> list
	if portal.request(0).Form.Get("cmd") != "EARSIV_PORTAL_TASLAKLARI_GETIR" ||
		portal.request(1).Form.Get("cmd") != "EARSIV_PORTAL_FATURA_OLUSTUR" ||
		portal.request(2).Form.Get("cmd") != "EARSIV_PORTAL_TASLAKLARI_GETIR" {
		t.Errorf("unexpected request sequence: %q, %q, %q",
			portal.request(0).Form.Get("cmd"), portal.request(1).Form.Get("cmd"), portal.request(2).Form.Get("cmd"))
	}
	createRec := findCreateRequest(t, portal, "EARSIV_PORTAL_FATURA_OLUSTUR")
	cmd, page, jp := dispatchForm(t, createRec)
	assertEqual(t, "invoice cmd", cmd, "EARSIV_PORTAL_FATURA_OLUSTUR")
	assertEqual(t, "invoice page", page, "RG_BASITFATURA")
	var invoicePayload map[string]any
	if err := json.Unmarshal([]byte(jp), &invoicePayload); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"ettn", "faturaUuid", "uuid"} {
		if _, ok := invoicePayload[forbidden]; ok {
			t.Errorf("invoice payload must not contain %q", forbidden)
		}
	}
	assertEqual(t, "matrah", invoicePayload["matrah"], "200.00")
	assertEqual(t, "kdv", invoicePayload["hesaplanankdv"], "40.00")
	assertEqual(t, "genel", invoicePayload["vergilerDahilToplamTutar"], "240.00")

	// A value (non-pointer) model should also be accepted.
	created2, err := client.CreateDraft(context.Background(), *minimalInvoice())
	if err != nil {
		t.Fatalf("CreateDraft value: %v", err)
	}
	assertEqual(t, "created2 documentNumber", created2.DocumentNumber, "INV-2")

	created3, err := client.CreateProducerReceipt(context.Background(), minimalProducer())
	if err != nil {
		t.Fatalf("CreateProducerReceipt: %v", err)
	}
	assertEqual(t, "created3 documentNumber", created3.DocumentNumber, "MM-3")
	producerRec := findCreateRequest(t, portal, "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR")
	cmd, page, jp = dispatchForm(t, producerRec)
	assertEqual(t, "producer cmd", cmd, "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR")
	assertEqual(t, "producer page", page, "RG_MUSTAHSIL")
	var producerPayload map[string]any
	if err := json.Unmarshal([]byte(jp), &producerPayload); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"ettn", "uuid", "unvan", "hesaplananv0003"} {
		if _, ok := producerPayload[forbidden]; ok {
			t.Errorf("producer payload must not contain %q", forbidden)
		}
	}
	assertEqual(t, "producer total", producerPayload["malhizmetToplamTutari"], "1200.00")
	assertEqual(t, "producer payable", producerPayload["odenecekTutar"], "1176.00")

	created4, err := client.CreateSelfEmployedReceipt(context.Background(), minimalSMM())
	if err != nil {
		t.Fatalf("CreateSelfEmployedReceipt: %v", err)
	}
	assertEqual(t, "created4 documentNumber", created4.DocumentNumber, "SMM-4")
	smmRec := findCreateRequest(t, portal, "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR")
	cmd, page, jp = dispatchForm(t, smmRec)
	assertEqual(t, "smm cmd", cmd, "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR")
	assertEqual(t, "smm page", page, "RG_SERBEST")
	var smmPayload map[string]any
	if err := json.Unmarshal([]byte(jp), &smmPayload); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"ettn", "uuid", "xxx", "malHizmetTable"} {
		if _, ok := smmPayload[forbidden]; ok {
			t.Errorf("smm payload must not contain %q", forbidden)
		}
	}
	assertEqual(t, "smm total", smmPayload["netAlinanToplam"], "9000.00")
	table, ok := smmPayload["serbestTable"].([]any)
	if !ok || len(table) != 1 {
		t.Fatalf("serbestTable = %#v", smmPayload["serbestTable"])
	}
	line := table[0].(map[string]any)
	assertEqual(t, "smm netUcret", line["netUcret"], "8000.00")
	assertEqual(t, "smm netAlinan", line["netAlinan"], "9000.00")
}

func TestCreateDraftValidationStopsBeforeNetwork(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		t.Errorf("network should not be called")
		return dispatchOK("Faturanız başarıyla oluşturulmuştur")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	invalid := &entity.Invoice{Currency: "EUR", Buyer: entity.Buyer{TaxOrIdentityNumber: "123"}}
	_, err := client.CreateInvoice(context.Background(), invalid)
	if err == nil {
		t.Fatal("expected validation error")
	}
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected *entity.ValidationError, got %T: %v", err, err)
	}
	if len(verr.Issues) < 4 {
		t.Errorf("expected collected issues, got %#v", verr.Issues)
	}
	if portal.count() != 0 {
		t.Errorf("invalid input hit network %d times", portal.count())
	}

	if _, err := client.CreateDraft(context.Background(), "not-a-model"); !errors.Is(err, ErrUnsupportedModel) {
		t.Errorf("expected ErrUnsupportedModel, got %v", err)
	}
	if _, err := client.CreateDraft(context.Background(), (*entity.Invoice)(nil)); err == nil {
		t.Fatal("expected nil invoice error")
	}
	if _, err := client.CreateDraft(context.Background(), (*entity.ProducerReceipt)(nil)); err == nil {
		t.Fatal("expected nil producer error")
	}
	if _, err := client.CreateDraft(context.Background(), (*entity.SelfEmployedReceipt)(nil)); err == nil {
		t.Fatal("expected nil smm error")
	}
	if portal.count() != 0 {
		t.Errorf("non-model inputs hit network")
	}
}

func fixtureDocuments(t *testing.T) []entity.Document {
	t.Helper()
	fixture, err := os.ReadFile("testdata/draft_list.json")
	if err != nil {
		t.Fatal(err)
	}
	var docs []entity.Document
	if err := json.Unmarshal(fixture, &docs); err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestDeleteDraftsChecksStatusPayloadAndCount(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("2 fatura başarıyla silindi.")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	docs := fixtureDocuments(t)

	signed := docs[0]
	signed.ApprovalStatus = ApprovalApproved
	if err := client.DeleteDrafts(context.Background(), []entity.Document{signed}, "neden"); err == nil {
		t.Fatal("signed document must not be deleted")
	}
	if portal.count() != 0 {
		t.Fatal("signed document check must happen before network")
	}
	if err := client.DeleteDrafts(context.Background(), nil, "neden"); err == nil {
		t.Fatal("empty docs must error")
	}

	if err := client.DeleteDrafts(context.Background(), docs[:2], "yanlış işlem"); err != nil {
		t.Fatalf("DeleteDrafts: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "delete cmd", cmd, "EARSIV_PORTAL_FATURA_SIL")
	assertEqual(t, "delete page", page, "RG_BASITTASLAKLAR")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "delete payload", payload, "silinecekler", "aciklama")
	assertEqual(t, "aciklama", payload["aciklama"], "yanlış işlem")
	items := payload["silinecekler"].([]any)
	if len(items) != 2 {
		t.Fatalf("silinecekler len = %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["faturaUuid"] != "aaaa1111-1111-4111-8111-111111111111" ||
		first["ettn"] != docs[0].Ettn || first["belgeTarihi"] != "03-09-2026" {
		t.Errorf("raw document payload not preserved: %#v", first)
	}
}

func TestDeleteDraftsFailureModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
	}{
		{"insufficient count", "1 fatura başarıyla silindi."},
		{"portal error text", "Silinirken bir sorun oluştu."},
		{"negative wording", "Fatura başarıyla silinemedi."},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return dispatchOK(tc.data)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			docs := fixtureDocuments(t)
			err := client.DeleteDrafts(context.Background(), docs[:2], "neden")
			if err == nil {
				t.Fatal("expected delete error")
			}
		})
	}
}

func TestSMSPhoneAndSendCode(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TELEFONNO_SORGULA":
			return dispatchOK(map[string]any{"telefon": "5551112233"})
		case "EARSIV_PORTAL_SMSSIFRE_GONDER":
			return dispatchOK(map[string]any{"oid": "oid-123"})
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	phone, err := client.GetSMSPhone(context.Background())
	if err != nil || phone != "5551112233" {
		t.Fatalf("GetSMSPhone = %q, %v", phone, err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "phone cmd", cmd, "EARSIV_PORTAL_TELEFONNO_SORGULA")
	assertEqual(t, "phone page", page, "RG_BASITTASLAKLAR")
	assertEqual(t, "phone jp", jp, "{}")

	oid, err := client.SendSMSCode(context.Background(), "5551112233")
	if err != nil || oid != "oid-123" {
		t.Fatalf("SendSMSCode = %q, %v", oid, err)
	}
	cmd, page, jp = dispatchForm(t, portal.last())
	assertEqual(t, "sms send cmd", cmd, "EARSIV_PORTAL_SMSSIFRE_GONDER")
	assertEqual(t, "sms send page", page, "RG_SMSONAY")
	assertEqual(t, "sms send jp", jp, `{"CEPTEL":"5551112233","KCEPTEL":false,"TIP":""}`)
	if _, err := client.SendSMSCode(context.Background(), " "); err == nil {
		t.Fatal("expected blank phone error")
	}
}

func TestSignDraftsSMSVerifyPayloadAndResult(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"sonuc": "1"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	docs := fixtureDocuments(t)[:1]

	if err := client.SignDrafts(context.Background(), "oid-1", "123456", docs); err != nil {
		t.Fatalf("SignDrafts: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "sign cmd", cmd, "0lhozfib5410mp")
	assertEqual(t, "sign page", page, "RG_SMSONAY")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "sign payload", payload, "SIFRE", "OID", "OPR", "DATA")
	assertEqual(t, "SIFRE", payload["SIFRE"], "123456")
	assertEqual(t, "OID", payload["OID"], "oid-1")
	assertEqual(t, "OPR", payload["OPR"], float64(1))
	data := payload["DATA"].([]any)
	if len(data) != 1 {
		t.Fatalf("DATA = %#v", data)
	}
	row := data[0].(map[string]any)
	assertKeys(t, "sign row", row,
		"belgeNumarasi", "aliciVknTckn", "aliciUnvanAdSoyad",
		"belgeTarihi", "belgeTuru", "ettn", "onayDurumu")
	assertEqual(t, "row belgeNumarasi", row["belgeNumarasi"], "EAR2026000000123")
	assertEqual(t, "row aliciVknTckn", row["aliciVknTckn"], "11111111111")
	assertEqual(t, "row aliciUnvanAdSoyad", row["aliciUnvanAdSoyad"], "Ali Yılmaz")
	assertEqual(t, "row belgeTarihi", row["belgeTarihi"], "03/09/2026")
	assertEqual(t, "row belgeTuru", row["belgeTuru"], "FATURA")
	assertEqual(t, "row ettn", row["ettn"], docs[0].Ettn)
	assertEqual(t, "row onayDurumu", row["onayDurumu"], "Onaylanmadı")

	if err := client.SignDrafts(context.Background(), " ", "123", docs); err == nil {
		t.Fatal("expected blank oid error")
	}
	if err := client.SignDrafts(context.Background(), "oid", " ", docs); err == nil {
		t.Fatal("expected blank code error")
	}
	if err := client.SignDrafts(context.Background(), "oid", "123", nil); err == nil {
		t.Fatal("expected empty docs error")
	}

	// Numeric result 1 is also treated as success.
	_, numericPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"sonuc": 1})
	})
	numericClient := NewClient(WithBaseURL(numericPortal.URL))
	numericClient.setToken("tok")
	if err := numericClient.SignDrafts(context.Background(), "oid", "123", docs); err != nil {
		t.Fatalf("numeric sonuc 1 should succeed: %v", err)
	}

	// Any result other than "1" is an error.
	_, rejectPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"sonuc": "0"})
	})
	rejectClient := NewClient(WithBaseURL(rejectPortal.URL))
	rejectClient.setToken("tok")
	if err := rejectClient.SignDrafts(context.Background(), "oid", "123", docs); err == nil {
		t.Fatal("sonuc 0 must fail")
	}
}

func TestSignDraftsWithHSMPayloadAndErrors(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") == "EARSIV_PORTAL_FATURA_HSM_CIHAZI_ILE_IMZALA" {
			return dispatchOK("Belgeler başarıyla imzalandı")
		}
		return dispatchError("unexpected")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	docs := fixtureDocuments(t)[:1]
	if err := client.SignDraftsWithHSM(context.Background(), docs); err != nil {
		t.Fatalf("SignDraftsWithHSM: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "hsm cmd", cmd, "EARSIV_PORTAL_FATURA_HSM_CIHAZI_ILE_IMZALA")
	assertEqual(t, "hsm page", page, "RG_BASITTASLAKLAR")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "hsm payload", payload, "imzalanacaklar")
	arr := payload["imzalanacaklar"].([]any)
	if len(arr) != 1 {
		t.Fatalf("imzalanacaklar = %#v", arr)
	}
	row := arr[0].(map[string]any)
	if row["faturaUuid"] != "aaaa1111-1111-4111-8111-111111111111" {
		t.Errorf("hsm raw row not preserved: %#v", row)
	}
	if err := client.SignDraftsWithHSM(context.Background(), nil); err == nil {
		t.Fatal("expected empty docs error")
	}

	_, deniedPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Bu işlem için yetkiniz yok")
	})
	deniedClient := NewClient(WithBaseURL(deniedPortal.URL))
	deniedClient.setToken("tok")
	err := deniedClient.SignDraftsWithHSM(context.Background(), docs)
	if err == nil {
		t.Fatal("permission text must fail")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "yetkiniz yok") {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestCancelDraftFindsSummaryByETTN(t *testing.T) {
	fixtureDocs := fixtureDocuments(t)
	target := fixtureDocs[0]
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case "EARSIV_PORTAL_TASLAKLARI_GETIR":
			return dispatchOK(json.RawMessage(mustJSON(fixtureDocs)))
		case "EARSIV_PORTAL_FATURA_SIL":
			return dispatchOK("1 fatura başarıyla silindi.")
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	day := time.Date(2026, 9, 3, 12, 30, 0, 0, time.UTC)
	if err := client.CancelDraft(context.Background(), target.Ettn, "test silme", day); err != nil {
		t.Fatalf("CancelDraft: %v", err)
	}
	last := portal.last()
	if last.Form.Get("cmd") != "EARSIV_PORTAL_FATURA_SIL" {
		t.Errorf("last cmd = %q", last.Form.Get("cmd"))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(last.Form.Get("jp")), &payload); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "aciklama", payload["aciklama"], "test silme")

	// An ETTN that cannot be found returns a validation error and does not send a delete request.
	before := portal.count()
	err := client.CancelDraft(context.Background(), "missing-ettn", "x", day)
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}
	if portal.count() != before+1 {
		t.Errorf("only list request expected, got delta %d", portal.count()-before)
	}
}
