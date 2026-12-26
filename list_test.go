package fatura

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func TestListDraftsPayloadPageAndDateChunking(t *testing.T) {
	fixture, err := os.ReadFile("testdata/draft_list.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		var payload map[string]any
		_ = json.Unmarshal([]byte(rec.Form.Get("jp")), &payload)
		if payload["baslangic"] == "01/09/2026" {
			return dispatchOK(json.RawMessage(fixture))
		}
		return dispatchOK([]any{})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	docs, err := client.ListDrafts(context.Background(), start, end)
	if err != nil {
		t.Fatalf("ListDrafts: %v", err)
	}
	if portal.count() != 3 {
		t.Fatalf("expected 3 seven-day chunks, got %d", portal.count())
	}
	expectedPayloads := []map[string]any{
		{"baslangic": "01/09/2026", "bitis": "07/09/2026", "hangiTip": "5000/30000"},
		{"baslangic": "08/09/2026", "bitis": "14/09/2026", "hangiTip": "5000/30000"},
		{"baslangic": "15/09/2026", "bitis": "15/09/2026", "hangiTip": "5000/30000"},
	}
	for i, want := range expectedPayloads {
		rec := portal.request(i)
		cmd, page, jp := dispatchForm(t, rec)
		assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_TASLAKLARI_GETIR")
		assertEqual(t, "page", page, "RG_BASITTASLAKLAR")
		var payload map[string]any
		if err := json.Unmarshal([]byte(jp), &payload); err != nil {
			t.Fatalf("jp unmarshal: %v", err)
		}
		assertKeys(t, "draft list payload", payload, "baslangic", "bitis", "hangiTip")
		if !reflect.DeepEqual(payload, want) {
			t.Errorf("payload[%d] = %#v, want %#v", i, payload, want)
		}
	}

	if len(docs) != 4 {
		t.Fatalf("docs = %#v", docs)
	}
	if docs[0].Ettn != "aaaa1111-1111-4111-8111-111111111111" ||
		docs[0].DocumentNumber != "EAR2026000000123" ||
		docs[0].BuyerTaxOrIdentityNumber != "11111111111" ||
		docs[0].BuyerName != "Ali Yılmaz" || docs[0].Date != "03/09/2026" ||
		docs[0].DocumentType != "FATURA" || docs[0].ApprovalStatus != "Onaylanmadı" {
		t.Errorf("doc[0] = %#v", docs[0])
	}
	if docs[1].BuyerName != "" || docs[1].DocumentType != "MÜSTAHSİL MAKBUZU" {
		t.Errorf("doc[1] = %#v", docs[1])
	}
	if docs[3].DocumentType != "FATURA" || docs[3].ApprovalStatus != "Onaylanmadı" {
		t.Errorf("defaults = %#v", docs[3])
	}
	if len(docs[0].RawJSON()) == 0 {
		t.Error("raw JSON must be preserved for delete/sign requests")
	}
	var raw map[string]any
	if err := json.Unmarshal(docs[0].RawJSON(), &raw); err != nil || raw["faturaUuid"] != "aaaa1111-1111-4111-8111-111111111111" {
		t.Errorf("raw JSON content = %s, %v", docs[0].RawJSON(), err)
	}

	if _, err := client.ListDrafts(context.Background(), end, start); err == nil {
		t.Fatal("expected end-before-start error")
	}
	if _, err := client.ListDrafts(context.Background(), time.Time{}, end); err == nil {
		t.Fatal("expected zero start error")
	}
}

func TestListDraftsStandardPageAndDocumentTypeFilter(t *testing.T) {
	fixture, err := os.ReadFile("testdata/draft_list.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(json.RawMessage(fixture))
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)

	docs, err := client.ListDrafts(context.Background(), day, day, WithHangiTip(HangiTipBuyuk))
	if err != nil {
		t.Fatalf("ListDrafts: %v", err)
	}
	if len(docs) != 4 {
		t.Fatalf("buyuk list docs = %d", len(docs))
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_TASLAKLARI_GETIR")
	assertEqual(t, "page", page, "RG_TASLAKLAR")
	assertEqual(t, "jp", jp, `{"baslangic":"03/09/2026","bitis":"03/09/2026","hangiTip":"Buyuk"}`)

	for _, tc := range []struct {
		docType document.Type
		want    int
	}{
		{document.ProducerReceipt, 1},
		{document.SelfEmployedReceipt, 1},
		{document.Invoice, 2},
	} {
		docs, err := client.ListDrafts(context.Background(), day, day,
			WithHangiTip(HangiTipBuyuk), WithDocumentType(tc.docType))
		if err != nil {
			t.Fatal(err)
		}
		if len(docs) != tc.want {
			t.Errorf("filter %s: got %d docs, want %d", tc.docType, len(docs), tc.want)
		}
		for _, doc := range docs {
			if doc.DocumentType != tc.docType.String() {
				t.Errorf("filter %s returned %q", tc.docType, doc.DocumentType)
			}
		}
	}
}

func TestListIncomingDocumentsSevenDayChunkBoundary(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK([]any{})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	// Exactly 7 days is one chunk; the 8th day starts a second chunk.
	if _, err := client.ListIncomingDocuments(context.Background(), time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("ListIncomingDocuments: %v", err)
	}
	if portal.count() != 1 {
		t.Fatalf("7-day range: expected 1 chunk, got %d", portal.count())
	}
	if _, err := client.ListIncomingDocuments(context.Background(), time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("ListIncomingDocuments: %v", err)
	}
	if portal.count() != 3 {
		t.Fatalf("8-day range: expected 2 more chunks, total %d", portal.count())
	}
	_, _, jp := dispatchForm(t, portal.last())
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatalf("jp unmarshal: %v", err)
	}
	if payload["baslangic"] != "08/09/2026" || payload["bitis"] != "08/09/2026" {
		t.Errorf("last chunk payload = %#v", payload)
	}
}

func TestListIncomingDocumentsPayloadAndFilter(t *testing.T) {
	fixture, err := os.ReadFile("testdata/draft_list.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(json.RawMessage(fixture))
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)

	docs, err := client.ListIncomingDocuments(context.Background(), day, day)
	if err != nil {
		t.Fatalf("ListIncomingDocuments: %v", err)
	}
	if len(docs) != 4 {
		t.Fatalf("docs = %d", len(docs))
	}
	rec := portal.last()
	cmd, page, jp := dispatchForm(t, rec)
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_ADIMA_KESILEN_BELGELERI_GETIR")
	assertEqual(t, "page", page, "RG_ALICI_TASLAKLAR")
	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "incoming payload", payload, "baslangic", "bitis", "hourlySearchInterval")
	assertEqual(t, "baslangic", payload["baslangic"], "03/09/2026")
	assertEqual(t, "bitis", payload["bitis"], "03/09/2026")
	assertEqual(t, "hourly", payload["hourlySearchInterval"], "NONE")

	filtered, err := client.ListIncomingDocuments(context.Background(), day, day, WithDocumentType(document.SelfEmployedReceipt))
	if err != nil || len(filtered) != 1 || filtered[0].DocumentType != "SERBEST MESLEK MAKBUZU" {
		t.Fatalf("filtered incoming = %#v, %v", filtered, err)
	}
}
