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
		"belgeNumarasi": "EAR-TEVKIFAT", "faturaTarihi": "05-09-2026", "saat": "09:07:48",
		"faturaTipi": "TEVKIFAT", "vergiCesidi": "V9015",
		"vknTckn": "11111111111", "aliciUnvan": "ÖRNEK A.Ş.",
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

	// Rebuilding an update input from the detail must reproduce the same
	// payload semantics, including withholding code, named taxes, and totals.
	inv := detail.ToInvoice()
	if inv.Ettn != "ettn" || inv.DocumentNumber != "EAR-TEVKIFAT" ||
		inv.Date != "05/09/2026" || inv.Time != "09:07:48" ||
		inv.InvoiceType != "TEVKIFAT" || inv.SpecialBase == nil || inv.SpecialBase.TaxType != "V9015" {
		t.Fatalf("rebuilt invoice header = %#v", inv)
	}
	payload, err := inv.PortalPayload()
	if err != nil {
		t.Fatalf("rebuilt PortalPayload: %v", err)
	}
	if payload["faturaTipi"] != "TEVKIFAT" || payload["vergiCesidi"] != "V9015" ||
		payload["odenecekTutar"] != "11520.00" || payload["vergilerToplami"] != "2320.00" {
		t.Fatalf("rebuilt totals = %v %v %v %v",
			payload["faturaTipi"], payload["vergiCesidi"], payload["odenecekTutar"], payload["vergilerToplami"])
	}
	rows := payload["malHizmetTable"].([]any)
	row0 := rows[0].(map[string]any)
	row1 := rows[1].(map[string]any)
	if row0["tevkifatKodu"] != "613" || row0["V9015Orani"] != float64(90) ||
		row0["V9015Tutari"] != "1800.00" || row1["V0071Orani"] != float64(10) ||
		row1["V0071Tutari"] != "100.00" || row1["V0071KdvTutari"] != "20.00" {
		t.Fatalf("rebuilt lines = %#v / %#v", row0, row1)
	}
}

func TestInvoiceDetailToInvoicePreservesOptionalFields(t *testing.T) {
	raw := map[string]any{
		"belgeNumarasi": "EAR-IADE-1", "faturaTarihi": "05-09-2026", "saat": "14:35:00",
		"paraBirimi": "EUR", "dovzTLkur": "37.42", "faturaTipi": "IADE",
		"vknTckn": "11111111111", "aliciUnvan": "ÖRNEK A.Ş.",
		"not": "İade notu", "siparisNumarasi": "SIP-1", "siparisTarihi": "04/09/2026",
		"irsaliyeNumarasi": "IRS-1", "irsaliyeTarihi": "03/09/2026",
		"fisNo": "F-1", "fisTarihi": "02/09/2026", "fisSaati": "12:00:00",
		"fisTipi": "YEMEK", "zRaporNo": "Z-1", "okcSeriNo": "OKC-1",
		"ozelMatrahTutari": "1000.00", "ozelMatrahOrani": 20,
		"ozelMatrahVergiTutari": "200.00", "vergiCesidi": "ÖİV",
		"malHizmetTable": []any{
			map[string]any{
				"malHizmet": "İade kalemi", "miktar": 1, "birim": "C62",
				"birimFiyat": "100.00", "kdvOrani": 20,
				"V0071Orani": 10, "V0071Tutari": "10.00", "V0071KdvTutari": "2.00",
			},
		},
		"iadeTable": []any{
			map[string]any{"faturaNo": "GIB1", "duzenlenmeTarihi": "31-12-2026"},
		},
	}
	detail := ToInvoiceDetail(raw, "ettn-iade")
	inv := detail.ToInvoice()
	if inv.Ettn != "ettn-iade" || inv.DocumentNumber != "EAR-IADE-1" ||
		inv.Currency != "EUR" || inv.CurrencyRate == nil || *inv.CurrencyRate != 37.42 ||
		inv.Note != "İade notu" || inv.OrderNumber != "SIP-1" || inv.OrderDate != "04/09/2026" ||
		inv.WaybillNumber != "IRS-1" || inv.WaybillDate != "03/09/2026" {
		t.Fatalf("rebuilt optional header = %#v", inv)
	}
	if inv.Receipt == nil || inv.Receipt.Number != "F-1" || inv.Receipt.Date != "02/09/2026" ||
		inv.Receipt.Time != "12:00:00" || inv.Receipt.Type != "YEMEK" ||
		inv.Receipt.ZReportNumber != "Z-1" || inv.Receipt.CashRegisterSerialNumber != "OKC-1" {
		t.Fatalf("rebuilt receipt = %#v", inv.Receipt)
	}
	if inv.SpecialBase == nil || inv.SpecialBase.Amount != 1000 || inv.SpecialBase.Rate != 20 ||
		inv.SpecialBase.TaxAmount != 200 || inv.SpecialBase.TaxType != "ÖİV" {
		t.Fatalf("rebuilt special base = %#v", inv.SpecialBase)
	}
	if len(inv.ReturnItems) != 1 || inv.ReturnItems[0].FaturaNo != "GIB1" ||
		inv.ReturnItems[0].DuzenlenmeTarihi != "31/12/2026" {
		t.Fatalf("rebuilt return items = %#v", inv.ReturnItems)
	}
	if inv.Totals != nil {
		t.Fatalf("rebuilt totals should be nil, got %#v", inv.Totals)
	}
	payload, err := inv.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}
	if payload["paraBirimi"] != "EUR" || payload["dovzTLkur"] != "37.42" ||
		payload["siparisNumarasi"] != "SIP-1" || payload["fisNo"] != "F-1" ||
		payload["ozelMatrahTutari"] != "1000.00" || payload["vergiCesidi"] != "ÖİV" {
		t.Fatalf("rebuilt payload = %#v", payload)
	}
	iade := payload["iadeTable"].([]any)
	if len(iade) != 1 || iade[0].(map[string]any)["faturaNo"] != "GIB1" {
		t.Fatalf("rebuilt iadeTable = %#v", iade)
	}

	// Empty receipt/special base fields in the raw response stay nil.
	minimal := ToInvoiceDetail(map[string]any{
		"vergiCesidi": " ", "fisSaati": " ", "fisTipi": " ",
		"malHizmetTable": []any{map[string]any{"malHizmet": "X", "birimFiyat": "10.00"}},
	}, "ettn")
	minInv := minimal.ToInvoice()
	if minInv.Receipt != nil || minInv.SpecialBase != nil || minInv.CurrencyRate != nil {
		t.Fatalf("empty optional fields should stay nil: %#v", minInv)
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
