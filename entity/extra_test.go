package entity

import (
	"encoding/json"
	"math"
	"testing"
)

func TestValidationErrorAndFormatAmount(t *testing.T) {
	var nilErr *ValidationError
	if nilErr.Error() != "<nil>" {
		t.Errorf("nil ValidationError.Error() = %q", nilErr.Error())
	}
	if _, err := FormatAmount(math.NaN()); err == nil {
		t.Error("expected FormatAmount to reject NaN")
	}
	if got, err := FormatAmount(12.5); err != nil || got != "12.50" {
		t.Errorf("FormatAmount(12.5) = %q, %v", got, err)
	}
}

func TestInvoiceComputeHelpers(t *testing.T) {
	line, err := ComputeLineItem(InvoiceItem{
		Name: "X", Quantity: 2, Unit: "C62", UnitPrice: 10, VATRate: 20,
	})
	if err != nil || line.GrossAmount != 20 || line.VATAmount != 4 {
		t.Fatalf("ComputeLineItem = %#v, %v", line, err)
	}
	if _, err := ComputeLineItem(InvoiceItem{Name: "X", Quantity: 1, UnitPrice: 1}); err == nil {
		t.Fatal("expected missing unit error")
	}
	if _, err := ComputeLineItem(InvoiceItem{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1, VATRate: 150}); err == nil {
		t.Fatal("expected invalid VAT rate error")
	}
	invoice := &Invoice{
		Buyer:     Buyer{TaxOrIdentityNumber: "11111111111", Title: "X"},
		LineItems: []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 10, VATRate: 20}},
	}
	lines, totals, err := invoice.ComputeTotals()
	if err != nil || len(lines) != 1 || totals.GrandTotal != 12 {
		t.Fatalf("Invoice.ComputeTotals = %#v %#v %v", lines, totals, err)
	}
	var nilInvoice *Invoice
	if err := nilInvoice.Validate(); err == nil {
		t.Error("nil invoice Validate should error")
	}
	if _, _, err := nilInvoice.ComputeTotals(); err == nil {
		t.Error("nil invoice ComputeTotals should error")
	}
}

func TestProducerAndSMMComputeHelpers(t *testing.T) {
	item := ProducerItem{
		Name: "X", Quantity: 2, Unit: "KGM", UnitPrice: 10,
		TaxRates: ProducerReceiptTaxRates{IncomeTaxWithholding: 2},
	}
	computed, err := ComputeProducerItem(item)
	if err != nil || computed.Amount != 20 || computed.TaxAmounts.IncomeTaxWithholding != 0.4 {
		t.Fatalf("ComputeProducerItem = %#v, %v", computed, err)
	}
	if _, err := ComputeProducerItem(ProducerItem{Name: "X", Quantity: 1, Unit: "KGM", UnitPrice: 1, TaxRates: ProducerReceiptTaxRates{PastureFund: 101}}); err == nil {
		t.Fatal("expected invalid producer tax rate error")
	}
	producer := &ProducerReceipt{
		Producer:  Producer{TaxOrIdentityNumber: "11111111111", FirstName: "X"},
		LineItems: []ProducerItem{item},
	}
	if lines, totals, err := producer.ComputeTotals(); err != nil || len(lines) != 1 || totals.PayableAmount != 19.6 {
		t.Fatalf("ProducerReceipt.ComputeTotals = %#v %#v %v", lines, totals, err)
	}
	var nilProducer *ProducerReceipt
	if err := nilProducer.Validate(); err == nil {
		t.Error("nil producer Validate should error")
	}
	if _, _, err := nilProducer.ComputeTotals(); err == nil {
		t.Error("nil producer ComputeTotals should error")
	}

	smmItem := SelfEmployedItem{Description: "X", GrossFee: 100, VATRate: 20, WithholdingRate: 20, VATWithholdingRate: 50}
	smmLine, err := ComputeSelfEmployedItem(smmItem)
	if err != nil || smmLine.NetFee != 80 || smmLine.NetReceived != 90 {
		t.Fatalf("ComputeSelfEmployedItem = %#v, %v", smmLine, err)
	}
	if _, err := ComputeSelfEmployedItem(SelfEmployedItem{Description: "", GrossFee: 1, VATRate: 20}); err == nil {
		t.Fatal("expected SMM description error")
	}
	smm := &SelfEmployedReceipt{
		Payer:     SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "X"},
		LineItems: []SelfEmployedItem{smmItem},
	}
	if lines, totals, err := smm.ComputeTotals(); err != nil || len(lines) != 1 || totals.NetReceived != 90 {
		t.Fatalf("SelfEmployedReceipt.ComputeTotals = %#v %#v %v", lines, totals, err)
	}
	var nilSMM *SelfEmployedReceipt
	if err := nilSMM.Validate(); err == nil {
		t.Error("nil SMM Validate should error")
	}
	if _, _, err := nilSMM.ComputeTotals(); err == nil {
		t.Error("nil SMM ComputeTotals should error")
	}
}

func TestDocumentDisputeRecipientAndIncomingExternalHelpers(t *testing.T) {
	doc := &Document{}
	if err := json.Unmarshal([]byte(`{"ettn":"e1","belgeNumarasi":"N1","aliciVknTckn":"1111111111","aliciUnvanAdSoyad":"Ali","belgeTarihi":"03-09-2026","belgeTuru":"FATURA","onayDurumu":"Onaylanmadı"}`), doc); err != nil {
		t.Fatal(err)
	}
	if doc.Ettn != "e1" || doc.Date != "03/09/2026" || doc.DocumentType != "FATURA" {
		t.Fatalf("unexpected document: %#v", doc)
	}
	raw := doc.RawJSON()
	if len(raw) == 0 {
		t.Fatal("RawJSON empty")
	}
	raw[0] = '['
	if doc.RawJSON()[0] == '[' {
		t.Error("RawJSON must return a copy")
	}
	var zero Document
	if zero.RawJSON() != nil {
		t.Error("zero Document.RawJSON should be nil")
	}
	if err := json.Unmarshal([]byte(`{"belgeNumarasi":"X"}`), doc); err != nil {
		t.Fatal(err)
	}
	if doc.DocumentType != "FATURA" || doc.ApprovalStatus != "Onaylanmadı" {
		t.Errorf("defaults not applied: %#v", doc)
	}

	dispute := ToDisputeRequest(nil)
	if dispute.DocumentType != "FATURA" || dispute.Kind != "0" || dispute.Status != "0" || dispute.Method != "" {
		t.Errorf("ToDisputeRequest(nil) = %#v", dispute)
	}
	if d := ToDisputeRequest(map[string]any{"iptalItiraz": 1, "iptalItirazDurumu": 2}); d.Kind != "1" || d.Status != "2" {
		t.Errorf("numeric dispute fields = %#v", d)
	}

	recipient := &RecipientInfo{}
	if err := json.Unmarshal([]byte(`{"unvan":"X","ad":"Ali","soyad":"Veli","vergiDairesi":"Kadıköy"}`), recipient); err != nil {
		t.Fatal(err)
	}
	if recipient.Adi != "Ali" || recipient.Soyadi != "Veli" {
		t.Errorf("recipient aliases = %#v", recipient)
	}

	incoming := ToIncomingExternalDocument(nil)
	if incoming.DocumentType != "FATURA" || incoming.ApprovalStatus != "Onaylanmadı" {
		t.Errorf("ToIncomingExternalDocument(nil) = %#v", incoming)
	}
}
