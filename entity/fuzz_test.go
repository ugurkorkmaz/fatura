package entity

import (
	"math"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

func FuzzPortalFieldHelpers(f *testing.F) {
	for _, seed := range []string{
		"", "0", "1234.56", "1.234,56", "-5", "abc",
		"03-09-2026", "03/09/2026", "2026-09-03", "2026-09-03T10:00:00Z",
		"31/02/2026", "12:34:56", "23:59:59", "99:99:99",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		_ = numValue(input, 0)
		_ = strValue(input, "")
		_ = NormalizeSummaryDate(input)
		if _, err := FormatPortalDate(input); err == nil {
			// Must not panic; empty input defaults to today, valid formats
			// normalize to dd/MM/yyyy.
		}
		if _, err := FormatPortalTime(input); err == nil {
			// Must not panic; empty input defaults to current time.
		}
	})
}

func FuzzMoneyHelpers(f *testing.F) {
	f.Add(0.0)
	f.Add(0.615)
	f.Add(-1.25)
	f.Add(100.05)
	f.Add(math.MaxFloat64)
	f.Fuzz(func(t *testing.T, value float64) {
		if !isFinite(value) {
			return
		}
		minor, err := ToMinor(value)
		if err != nil {
			// Finite values outside the int64 kuruş range are rejected;
			// FormatAmount must reject them consistently.
			if _, formatErr := FormatAmount(value); formatErr == nil {
				t.Fatalf("ToMinor(%v) failed but FormatAmount succeeded", value)
			}
			return
		}
		_ = FormatMinor(minor)
		_ = FromMinor(minor)
		for _, percent := range []float64{0, 0.5, 12.5, 64.6, 100} {
			if _, err := ApplyPercent(minor, percent); err != nil {
				t.Fatalf("ApplyPercent(%d, %v): %v", minor, percent, err)
			}
		}
	})
}

func FuzzInvoiceDetailDecode(f *testing.F) {
	f.Add([]byte(`{"belgeNumarasi":"X","malHizmetTable":[]}`))
	f.Add([]byte(`{"malHizmetTable":[{"malHizmet":"X","miktar":-1,"birimFiyat":-5,"kdvOrani":500}]}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{"faturaTarihi":"bozuk","matrah":"1.234,56"}`))
	f.Fuzz(func(t *testing.T, input []byte) {
		detail, err := DecodeInvoiceDetail(input, "etn")
		if err != nil {
			return
		}
		_ = ToInvoiceDetail(detail.Raw, "etn")
	})
}

func FuzzReceiptDetailDecode(f *testing.F) {
	f.Add([]byte(`{"uuid":"u","mustahsilTable":[{"malHizmet":"X","miktar":1,"v0003Orani":2,"v0003Tutari":"1.00"}]}`))
	f.Add([]byte(`{"ettn":"e","serbestTable":[{"neIcinAlindigi":"X","brutUcret":-1,"kdv":500,"kdvTahakkukIcin":true}]}`))
	f.Add([]byte(`null`))
	f.Fuzz(func(t *testing.T, input []byte) {
		if detail, err := DecodeProducerReceiptDetail(input, "etn"); err == nil {
			_ = ToProducerReceiptDetail(detail.Raw, "etn")
		}
		if detail, err := DecodeSelfEmployedReceiptDetail(input, "etn"); err == nil {
			_ = ToSelfEmployedReceiptDetail(detail.Raw, "etn")
		}
	})
}

func FuzzInvoiceSpecialPayload(f *testing.F) {
	f.Add("TEVKIFAT", 613, 10.0, 1000.0, "080810100000", "GIB1")
	f.Add("SATIS", 0, 10.0, 0.0, "", "")
	f.Add("IADE", 0, 10.0, 0.0, "", "GIB2026000001416")
	f.Add("OZELMATRAH", 0, 10.0, 1000.0, "", "")
	f.Add("ISTISNA", 0, 10.0, 0.0, "080810100000", "")
	f.Fuzz(func(t *testing.T, invoiceType string, withholdingCode int, taxRate, specialBase float64, gtip, returnNo string) {
		line := InvoiceItem{
			Name: "Fuzz", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
			WithholdingCode: withholdingCode, GTIP: gtip,
			Taxes: []InvoiceTax{{Type: tax.Damga, Rate: taxRate}},
		}
		if invoiceType == "OZELMATRAH" {
			line.SpecialBaseReason = 805
			line.SpecialBaseAmount = specialBase
		}
		invoice := &Invoice{
			Date: "05/09/2026", Time: "14:35:00", InvoiceType: invoiceType,
			Buyer:     Buyer{TaxOrIdentityNumber: "11111111111", Title: "Fuzz"},
			LineItems: []InvoiceItem{line},
			ReturnItems: []InvoiceReturnItem{{
				FaturaNo: returnNo, DuzenlenmeTarihi: "31/12/2026",
			}},
		}
		_, _, _ = invoice.ComputeTotals()
		_, _ = invoice.PortalPayload()
	})
}
