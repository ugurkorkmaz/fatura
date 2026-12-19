package entity

import (
	"math"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

func TestMoneyOverflowAndBoundaryGuards(t *testing.T) {
	for _, value := range []float64{math.MaxFloat64, -math.MaxFloat64, 1e18, -1e18} {
		if _, err := ToMinor(value); err == nil {
			t.Errorf("ToMinor(%v) should reject out-of-range amount", value)
		}
		if _, err := FormatAmount(value); err == nil {
			t.Errorf("FormatAmount(%v) should reject out-of-range amount", value)
		}
	}
	if got := FormatMinor(math.MinInt64); got != "-92233720368547758.08" {
		t.Errorf("FormatMinor(MinInt64) = %q", got)
	}
	if got, err := ApplyPercent(math.MaxInt64, 100); err != nil || got != math.MaxInt64 {
		t.Errorf("ApplyPercent(MaxInt64, 100) = %d, %v", got, err)
	}
	if got, err := ApplyPercent(math.MinInt64, 100); err != nil || got != math.MinInt64 {
		t.Errorf("ApplyPercent(MinInt64, 100) = %d, %v", got, err)
	}
	if got, err := ApplyPercent(math.MaxInt64, 0); err != nil || got != 0 {
		t.Errorf("ApplyPercent(MaxInt64, 0) = %d, %v", got, err)
	}
}

func TestDuplicateNamedTaxIsRejected(t *testing.T) {
	inv := featureInvoice()
	inv.LineItems[0].Taxes = []InvoiceTax{
		{Type: tax.Damga, Rate: 1},
		{Type: tax.Damga, Rate: 2},
	}
	err := inv.Validate()
	verr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
	paths := validationPaths(t, err)
	if !containsPath(paths, "lineItems.0.taxes.1.type") {
		t.Fatalf("duplicate tax issue missing: %#v", verr.Issues)
	}
	if _, _, err := inv.ComputeTotals(); err == nil {
		t.Fatal("ComputeTotals should reject duplicate tax types")
	}
	if _, err := inv.PortalPayload(); err == nil {
		t.Fatal("PortalPayload should reject duplicate tax types")
	}
}

func TestInvoiceDetailReadsWithholdingAndNamedTaxes(t *testing.T) {
	raw := map[string]any{
		"malHizmetTable": []any{
			map[string]any{
				"malHizmet": "Bakım onarım", "miktar": 1, "birim": "C62",
				"birimFiyat": "10000.00", "kdvOrani": 20,
				"tevkifatKodu": "613", "V9015Orani": 90, "V9015Tutari": "1800.00",
			},
			map[string]any{
				"malHizmet": "Malzeme", "miktar": 2, "birim": "C62",
				"birimFiyat": "500.00", "kdvOrani": 20,
				"V0071Orani": 10, "V0071Tutari": "100.00", "V0071KdvTutari": "20.00",
			},
		},
	}
	detail := ToInvoiceDetail(raw, "ettn")

	first := detail.LineItems[0]
	if first.WithholdingCode != 613 || first.VATAmount != 2000 || first.WithholdingAmount != 1800 {
		t.Fatalf("withholding line = %#v", first)
	}
	if len(first.Taxes) != 1 || first.Taxes[0].Type != tax.KDVTevkifat ||
		first.Taxes[0].Rate != 90 || first.Taxes[0].TaxAmount != 1800 ||
		first.Taxes[0].TaxVATAmount != 0 {
		t.Fatalf("withholding taxes = %#v", first.Taxes)
	}

	second := detail.LineItems[1]
	if second.VATAmount != 220 || second.TaxVATAmount != 20 || len(second.Taxes) != 1 ||
		second.Taxes[0].Type != tax.OTV1Liste || second.Taxes[0].TaxAmount != 100 ||
		second.Taxes[0].TaxVATAmount != 20 {
		t.Fatalf("named tax line = %#v", second)
	}

	want := InvoiceTotals{
		LineTotal: 11000, TotalDiscount: 0, TaxBase: 11000,
		CalculatedVAT: 2220, AdditionalTaxes: 100, TotalTaxes: 2320,
		GrandTotal: 13320, Withholdings: 1800, PayableAmount: 11520,
	}
	if detail.Totals != want {
		t.Fatalf("totals = %#v, want %#v", detail.Totals, want)
	}
}

func TestInvoiceDetailReadsSpecialBaseGTIPAndMissingTaxAmounts(t *testing.T) {
	raw := map[string]any{
		"malHizmetTable": []any{
			map[string]any{
				"malHizmet": "Özel", "miktar": 1, "birim": "C62",
				"birimFiyat": "500.00", "kdvOrani": 20,
				"ozelMatrahNedeni": 805, "ozelMatrahTutari": "1000.00",
				"gtip": "080810100000",
			},
			map[string]any{
				"malHizmet": "Eksik tutar", "miktar": 2, "birim": "C62",
				"birimFiyat": "100.00", "kdvOrani": 20,
				"V0071Orani": 10,
			},
		},
	}
	detail := ToInvoiceDetail(raw, "ettn")
	first := detail.LineItems[0]
	if first.SpecialBaseReason != 805 || first.SpecialBaseAmount != 1000 ||
		first.GTIP != "080810100000" || first.VATAmount != 200 {
		t.Fatalf("special line = %#v", first)
	}
	second := detail.LineItems[1]
	if len(second.Taxes) != 1 || second.Taxes[0].Type != tax.OTV1Liste ||
		second.Taxes[0].TaxAmount != 20 || second.Taxes[0].TaxVATAmount != 4 ||
		second.VATAmount != 44 {
		t.Fatalf("fallback tax line = %#v", second)
	}
	if detail.Totals.AdditionalTaxes != 20 || detail.Totals.CalculatedVAT != 244 {
		t.Fatalf("fallback totals = %#v", detail.Totals)
	}
}
