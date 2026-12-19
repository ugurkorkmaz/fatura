package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestListIncomingExternalPayloadAndMapping(t *testing.T) {
	fixture, err := os.ReadFile("testdata/incoming_external_list.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(json.RawMessage(fixture))
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	docs, err := client.ListIncomingExternal(context.Background(), start, end, IncomingExternalFilters{
		SellerTaxOrIdentityNumber: "9999999999",
		DocumentType:              "FATURA",
		InvoiceNumber:             "ENT-2026-000042",
	})
	if err != nil {
		t.Fatalf("ListIncomingExternal: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA")
	assertEqual(t, "page", page, "RG_ALICI_ENTEGRATOR")
	assertEqual(t, "jp", jp,
		`{"saticiVknTckn":"9999999999","belgeTuru":"FATURA","faturaNo":"ENT-2026-000042","baslangic":"01/09/2026","bitis":"30/09/2026"}`)

	if len(docs) != 2 {
		t.Fatalf("docs = %#v", docs)
	}
	assertEqual(t, "row0", docs[0], entity.IncomingExternalDocument{
		Ettn: "ext-1111", DocumentNumber: "GIB2026000000001", InvoiceNumber: "ENT-2026-000042",
		SellerTaxOrIdentityNumber: "9999999999", SellerName: "Entegratör Satıcı A.Ş.",
		Date: "03/09/2026", DocumentType: "FATURA", ApprovalStatus: "Onaylandı",
	})
	assertEqual(t, "row1 defaults", docs[1], entity.IncomingExternalDocument{
		Ettn: "ext-2222", DocumentNumber: "GIB2026000000002", InvoiceNumber: "ENT-2026-000043",
		SellerTaxOrIdentityNumber: "1111111111", SellerName: "",
		Date: "04/09/2026", DocumentType: "FATURA", ApprovalStatus: "Onaylanmadı",
	})

	// Empty filters are sent as empty strings.
	if _, err := client.ListIncomingExternal(context.Background(), start, end, IncomingExternalFilters{}); err != nil {
		t.Fatal(err)
	}
	_, page, jp = dispatchForm(t, portal.last())
	assertEqual(t, "page", page, "RG_ALICI_ENTEGRATOR")
	assertEqual(t, "jp", jp,
		`{"saticiVknTckn":"","belgeTuru":"","faturaNo":"","baslangic":"01/09/2026","bitis":"30/09/2026"}`)

	if _, err := client.ListIncomingExternal(context.Background(), end, start, IncomingExternalFilters{}); err == nil {
		t.Fatal("expected end-before-start error")
	}
}

func TestListIncomingExternalRowErrorsAndNonArray(t *testing.T) {
	_, errorPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK([]any{map[string]any{"hata": "Liste alınamadı"}})
	})
	errorClient := NewClient(WithBaseURL(errorPortal.URL))
	errorClient.setToken("tok")
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	_, err := errorClient.ListIncomingExternal(context.Background(), day, day, IncomingExternalFilters{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "Liste alınamadı" {
		t.Fatalf("expected row error, got %#v", err)
	}

	_, plainPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Liste boş")
	})
	plainClient := NewClient(WithBaseURL(plainPortal.URL))
	plainClient.setToken("tok")
	docs, err := plainClient.ListIncomingExternal(context.Background(), day, day, IncomingExternalFilters{})
	if err != nil || len(docs) != 0 {
		t.Fatalf("non-array should return empty list, got %#v, %v", docs, err)
	}
}
