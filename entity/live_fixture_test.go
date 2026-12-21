package entity

import (
	"os"
	"testing"
)

func TestLiveInvoiceDetailFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/live/invoice_detail_updated.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeInvoiceDetail(data, "11111111-2222-4333-8444-555555555555")
	if err != nil {
		t.Fatalf("DecodeInvoiceDetail: %v", err)
	}
	if detail.Ettn != "11111111-2222-4333-8444-555555555555" ||
		detail.DocumentNumber != "GIB2026000000123" ||
		detail.Date != "21/12/2026" || detail.Time != "15:29:39" ||
		detail.Currency != "TRY" || detail.InvoiceType != "SATIS" {
		t.Fatalf("header = %#v", detail)
	}
	if detail.Buyer.TaxOrIdentityNumber != "11111111111" ||
		detail.Buyer.Address.City != "İstanbul" ||
		detail.Buyer.Address.District != "Maltepe" ||
		detail.Buyer.Address.Street != "Test Sk." {
		t.Fatalf("buyer = %#v", detail.Buyer)
	}
	if detail.Note != "E2E güncellenmiş fatura notu\n" {
		t.Errorf("note = %q", detail.Note)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("line items = %d", len(detail.LineItems))
	}
	line := detail.LineItems[0]
	if line.Name != "Yazılım Geliştirme" || line.Quantity != 1 || line.Unit != "C62" ||
		line.UnitPrice != 100 || line.VATRate != 20 || line.VATAmount != 20 ||
		line.GrossAmount != 100 || line.NetAmount != 100 {
		t.Errorf("line = %#v", line)
	}
	// The live portal echoes every V<code>... tax key with zeroes; all-zero
	// rows must not produce named tax entries.
	if len(line.Taxes) != 0 || len(line.InvoiceItem.Taxes) != 0 {
		t.Errorf("unexpected live named taxes = %#v / %#v", line.Taxes, line.InvoiceItem.Taxes)
	}
	// The live portal returned zero top-level hesaplanankdv/vergilerToplami
	// while the line carried 20% VAT; the read path falls back to line totals.
	if detail.Totals.TaxBase != 100 || detail.Totals.CalculatedVAT != 20 ||
		detail.Totals.AdditionalTaxes != 0 || detail.Totals.TotalTaxes != 20 ||
		detail.Totals.GrandTotal != 120 || detail.Totals.Withholdings != 0 ||
		detail.Totals.PayableAmount != 120 {
		t.Errorf("totals = %#v", detail.Totals)
	}
}

func TestLiveProducerReceiptDetailFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/live/producer_receipt_detail_updated.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeProducerReceiptDetail(data, "fallback")
	if err != nil {
		t.Fatalf("DecodeProducerReceiptDetail: %v", err)
	}
	if detail.Ettn != "22222222-3333-4444-8555-666666666666" ||
		detail.DocumentNumber != "GIB2026000000016" ||
		detail.Date != "21/12/2026" || detail.Time != "15:29:50" {
		t.Fatalf("header = %#v", detail)
	}
	if detail.Producer.TaxOrIdentityNumber != "11111111111" ||
		detail.Producer.FirstName != "E2E" || detail.Producer.LastName != "E2E-SAMPLE" {
		t.Errorf("producer = %#v", detail.Producer)
	}
	if detail.Note != "E2E güncellenmiş müstahsil notu" {
		t.Errorf("note = %q", detail.Note)
	}
	if detail.DeliveryDate != "21/12/2026" || detail.City != "İstanbul" || detail.Website != "https://ornek.test" {
		t.Errorf("extra fields = %#v", detail)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("line items = %d", len(detail.LineItems))
	}
	line := detail.LineItems[0]
	if line.Name != "Ceviz" || line.Quantity != 10 || line.Unit != "KGM" ||
		line.UnitPrice != 100 || line.Amount != 1000 {
		t.Errorf("line = %#v", line)
	}
	if line.TaxAmounts != (ProducerReceiptTaxAmounts{
		IncomeTaxWithholding: 20, PastureFund: 10, StockExchangeRegistration: 5, SocialSecurityPremium: 10,
	}) {
		t.Errorf("line tax amounts = %#v", line.TaxAmounts)
	}
	if detail.Totals.LineTotal != 1000 || detail.Totals.TotalTaxes != 45 ||
		detail.Totals.GrandTotal != 1000 || detail.Totals.PayableAmount != 955 {
		t.Errorf("totals = %#v", detail.Totals)
	}
	if detail.Totals.TaxAmounts != (ProducerReceiptTaxAmounts{
		IncomeTaxWithholding: 20, PastureFund: 10, StockExchangeRegistration: 5, SocialSecurityPremium: 10,
	}) {
		t.Errorf("tax amounts = %#v", detail.Totals.TaxAmounts)
	}
}

func TestLiveSelfEmployedReceiptDetailFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/live/self_employed_receipt_detail_updated.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeSelfEmployedReceiptDetail(data, "fallback")
	if err != nil {
		t.Fatalf("DecodeSelfEmployedReceiptDetail: %v", err)
	}
	if detail.Ettn != "33333333-4444-4555-8666-777777777777" ||
		detail.DocumentNumber != "GIB2026000000147" ||
		detail.Date != "21/12/2026" || detail.Time != "15:29:54" ||
		detail.Currency != "TRY" || detail.CurrencyRate != 0 {
		t.Fatalf("header = %#v", detail)
	}
	if detail.Description != "E2E güncellenmiş serbest meslek makbuzu" ||
		detail.ForVATAccrual || detail.Payer.TaxOrIdentityNumber != "11111111111" ||
		detail.Payer.FirstName != "E2E" || detail.Payer.LastName != "E2E-SAMPLE" {
		t.Errorf("details = %#v", detail)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("line items = %d", len(detail.LineItems))
	}
	line := detail.LineItems[0]
	if line.Description != "Danışmanlık" || line.GrossFee != 1000 ||
		line.WithholdingAmount != 200 || line.NetFee != 800 ||
		line.VATAmount != 200 || line.VATWithholdingAmount != 100 ||
		line.CollectedVAT != 100 || line.NetReceived != 900 {
		t.Errorf("line = %#v", line)
	}
	if detail.Totals.GrossFee != 1000 || detail.Totals.Withholding != 200 ||
		detail.Totals.NetFee != 800 || detail.Totals.VAT != 200 ||
		detail.Totals.VATWithholding != 100 || detail.Totals.CollectedVAT != 100 ||
		detail.Totals.NetReceived != 900 {
		t.Errorf("totals = %#v", detail.Totals)
	}
}
