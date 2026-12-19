package entity

import (
	"math"
	"reflect"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity/enum/invoice"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

func featureInvoice() *Invoice {
	return &Invoice{
		Date:  "05/09/2026",
		Time:  "14:35:00",
		Buyer: Buyer{TaxOrIdentityNumber: "11111111111", Title: "ÖRNEK A.Ş."},
		LineItems: []InvoiceItem{{
			Name: "Hizmet", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
	}
}

func validationPaths(t *testing.T, err error) []string {
	t.Helper()
	verr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
	paths := make([]string, 0, len(verr.Issues))
	for _, issue := range verr.Issues {
		paths = append(paths, issue.Path)
	}
	return paths
}

func containsPath(paths []string, want string) bool {
	for _, path := range paths {
		if path == want {
			return true
		}
	}
	return false
}

func TestReturnInvoicePayloadAndValidation(t *testing.T) {
	inv := featureInvoice()
	inv.InvoiceType = "IADE"
	inv.ReturnItems = []InvoiceReturnItem{{
		FaturaNo:         "GIB2026000001416",
		DuzenlenmeTarihi: "2026-12-19",
	}}
	payload, err := inv.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}
	rows, ok := payload["iadeTable"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("iadeTable = %#v", payload["iadeTable"])
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("iadeTable row = %#v", rows[0])
	}
	if row["faturaNo"] != "GIB2026000001416" || row["duzenlenmeTarihi"] != "19/12/2026" {
		t.Errorf("return row = %#v", row)
	}

	// Reading a detail response also exposes return items.
	detail := ToInvoiceDetail(map[string]any{
		"iadeTable": []any{map[string]any{
			"faturaNo": "GIB1", "duzenlenmeTarihi": "2026-09-03",
		}},
	}, "ettn")
	if len(detail.ReturnItems) != 1 || detail.ReturnItems[0].FaturaNo != "GIB1" ||
		detail.ReturnItems[0].DuzenlenmeTarihi != "03/09/2026" {
		t.Errorf("detail return items = %#v", detail.ReturnItems)
	}

	cases := []struct {
		name string
		mut  func(*Invoice)
		path string
	}{
		{"missing return items", func(i *Invoice) { i.ReturnItems = nil }, "returnItems"},
		{"missing number", func(i *Invoice) { i.ReturnItems = []InvoiceReturnItem{{DuzenlenmeTarihi: "19/12/2026"}} }, "returnItems.0.faturaNo"},
		{"empty date", func(i *Invoice) { i.ReturnItems = []InvoiceReturnItem{{FaturaNo: "GIB1"}} }, "returnItems.0.date"},
		{"invalid date", func(i *Invoice) {
			i.ReturnItems = []InvoiceReturnItem{{FaturaNo: "GIB1", DuzenlenmeTarihi: "31/02/2026"}}
		}, "returnItems.0.date"},
		{"items on non-return invoice", func(i *Invoice) {
			i.InvoiceType = "SATIS"
			i.ReturnItems = []InvoiceReturnItem{{FaturaNo: "GIB1", DuzenlenmeTarihi: "19/12/2026"}}
		}, "returnItems"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := featureInvoice()
			candidate.InvoiceType = "IADE"
			candidate.ReturnItems = []InvoiceReturnItem{{FaturaNo: "GIB1", DuzenlenmeTarihi: "19/12/2026"}}
			tc.mut(candidate)
			if err := candidate.Validate(); err == nil {
				t.Fatal("expected validation error")
			} else if paths := validationPaths(t, err); !containsPath(paths, tc.path) {
				t.Errorf("paths = %v, want %q", paths, tc.path)
			}
		})
	}
}

func TestTevkifatInvoicePayloadAndTotals(t *testing.T) {
	inv := featureInvoice()
	inv.InvoiceType = "TEVKIFAT"
	inv.LineItems = []InvoiceItem{
		{Name: "Bakım onarım", Quantity: 1, Unit: "C62", UnitPrice: 10000, VATRate: 20, WithholdingCode: 613},
		{Name: "Malzeme", Quantity: 2, Unit: "C62", UnitPrice: 500, VATRate: 20},
	}
	lines, totals, err := inv.ComputeTotals()
	if err != nil {
		t.Fatalf("ComputeTotals: %v", err)
	}
	if len(lines) != 2 || lines[0].WithholdingAmount != 1800 || lines[0].VATAmount != 2000 ||
		lines[1].WithholdingAmount != 0 || lines[1].VATAmount != 200 {
		t.Fatalf("computed lines = %#v", lines)
	}
	if len(lines[0].Taxes) != 1 || lines[0].Taxes[0].Type != tax.KDVTevkifat ||
		lines[0].Taxes[0].TaxAmount != 1800 || lines[0].Taxes[0].TaxVATAmount != 0 {
		t.Errorf("line taxes = %#v", lines[0].Taxes)
	}
	if totals.LineTotal != 11000 || totals.TaxBase != 11000 || totals.CalculatedVAT != 2200 ||
		totals.AdditionalTaxes != 0 || totals.TotalTaxes != 2200 || totals.GrandTotal != 13200 ||
		totals.Withholdings != 1800 || totals.PayableAmount != 11400 {
		t.Errorf("totals = %#v", totals)
	}

	payload, err := inv.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}
	if payload["faturaTipi"] != "TEVKIFAT" || payload["vergiCesidi"] != "V9015" {
		t.Errorf("type/tax type = %v / %v", payload["faturaTipi"], payload["vergiCesidi"])
	}
	if payload["tevkifataTabiIslemTutar"] != "10000.00" ||
		payload["tevkifataTabiIslemKdv"] != "2000.00" ||
		payload["hesaplananV9015"] != "1800.00" {
		t.Errorf("tevkifat totals = %v %v %v",
			payload["tevkifataTabiIslemTutar"], payload["tevkifataTabiIslemKdv"], payload["hesaplananV9015"])
	}
	if payload["odenecekTutar"] != "11400.00" || payload["vergilerToplami"] != "2200.00" ||
		payload["vergilerDahilToplamTutar"] != "13200.00" {
		t.Errorf("payable/taxes = %v %v %v", payload["odenecekTutar"], payload["vergilerToplami"], payload["vergilerDahilToplamTutar"])
	}
	table := payload["malHizmetTable"].([]any)
	first := table[0].(map[string]any)
	second := table[1].(map[string]any)
	if first["tevkifatKodu"] != "613" || first["V9015Orani"] != float64(90) ||
		first["V9015Tutari"] != "1800.00" {
		t.Errorf("first line tevkifat = %#v", first)
	}
	if _, ok := second["tevkifatKodu"]; ok {
		t.Errorf("second line should not have withholding fields: %#v", second)
	}
	if _, ok := second["V9015Tutari"]; ok {
		t.Errorf("second line should not have withholding tax keys: %#v", second)
	}

	// Validation failures.
	if err := (&Invoice{
		Buyer:       Buyer{TaxOrIdentityNumber: "1111111111", Title: "X"},
		InvoiceType: "TEVKIFAT",
		LineItems:   []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1, VATRate: 20}},
	}).Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems") {
		t.Errorf("TEVKIFAT without withholding should fail, got %v", err)
	}
	if err := (&Invoice{
		Buyer:       Buyer{TaxOrIdentityNumber: "1111111111", Title: "X"},
		InvoiceType: "TEVKIFAT",
		LineItems:   []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1, VATRate: 20, WithholdingCode: 999}},
	}).Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.withholdingCode") {
		t.Errorf("invalid withholding code should fail, got %v", err)
	}
	if err := (&Invoice{
		Buyer:       Buyer{TaxOrIdentityNumber: "1111111111", Title: "X"},
		InvoiceType: "SATIS",
		LineItems:   []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1, VATRate: 20, WithholdingCode: 613}},
	}).Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.withholdingCode") {
		t.Errorf("withholding code on SATIS should fail, got %v", err)
	}

	// An explicit KDVTevkifat tax is accepted on a TEVKIFAT invoice without WithholdingCode.
	explicit := featureInvoice()
	explicit.InvoiceType = "TEVKIFAT"
	explicit.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 20,
		Taxes: []InvoiceTax{{Type: tax.KDVTevkifat, Rate: 40}},
	}}
	if err := explicit.Validate(); err != nil {
		t.Fatalf("explicit KDVTevkifat Validate: %v", err)
	}
	if _, totals, err := explicit.ComputeTotals(); err != nil || totals.Withholdings != 80 || totals.PayableAmount != 1120 {
		t.Errorf("explicit KDVTevkifat totals = %#v, %v", totals, err)
	}
}

func TestNamedInvoiceTaxesAndSpecialTypes(t *testing.T) {
	// A non-stoppage tax with VAT: VAT on tax is added to the line VAT and tax totals.
	inv := featureInvoice()
	inv.LineItems = []InvoiceItem{{
		Name: "Çimento", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 20,
		Taxes: []InvoiceTax{{Type: tax.OTV1Liste, Rate: 10}},
	}}
	lines, totals, err := inv.ComputeTotals()
	if err != nil {
		t.Fatalf("ComputeTotals: %v", err)
	}
	if lines[0].VATAmount != 220 || lines[0].TaxVATAmount != 20 || lines[0].Taxes[0].TaxAmount != 100 ||
		lines[0].Taxes[0].TaxVATAmount != 20 || lines[0].AdditionalTaxAmount != 0 {
		t.Errorf("named tax line = %#v", lines[0])
	}
	if totals.CalculatedVAT != 220 || totals.AdditionalTaxes != 100 || totals.TotalTaxes != 320 ||
		totals.GrandTotal != 1320 || totals.Withholdings != 0 || totals.PayableAmount != 1320 {
		t.Errorf("named tax totals = %#v", totals)
	}
	payload, err := inv.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}
	row := payload["malHizmetTable"].([]any)[0].(map[string]any)
	if row["V0071Orani"] != float64(10) || row["V0071Tutari"] != "100.00" ||
		row["V0071KdvTutari"] != "20.00" || row["kdvTutari"] != "220.00" {
		t.Errorf("named tax payload = %#v", row)
	}

	// A stoppage tax is deducted from the payable amount and not added to the tax total.
	stoppage := featureInvoice()
	stoppage.LineItems = []InvoiceItem{{
		Name: "Hizmet", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 20,
		Taxes: []InvoiceTax{{Type: tax.GVStopaj, Rate: 10}},
	}}
	if _, totals, err := stoppage.ComputeTotals(); err != nil || totals.Withholdings != 100 ||
		totals.AdditionalTaxes != 0 || totals.TotalTaxes != 200 || totals.GrandTotal != 1200 ||
		totals.PayableAmount != 1100 {
		t.Errorf("stoppage totals = %#v, %v", totals, err)
	}
	payload, err = stoppage.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload stoppage: %v", err)
	}
	row = payload["malHizmetTable"].([]any)[0].(map[string]any)
	if row["V0003Orani"] != float64(10) || row["V0003Tutari"] != "100.00" {
		t.Errorf("stoppage row = %#v", row)
	}

	// Explicit amount and VAT overrides are respected.
	override := featureInvoice()
	override.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 20,
		Taxes: []InvoiceTax{{Type: tax.OTV1Liste, Rate: 10, Amount: 50, VATAmount: 7}},
	}}
	lines, totals, err = override.ComputeTotals()
	if err != nil || lines[0].Taxes[0].TaxAmount != 50 || lines[0].Taxes[0].TaxVATAmount != 7 ||
		totals.CalculatedVAT != 207 || totals.AdditionalTaxes != 50 || totals.PayableAmount != 1257 {
		t.Errorf("override tax = %#v %#v %v", lines[0], totals, err)
	}

	// OTV1ListeTevkifat multiplies the per-unit amount by quantity.
	tevkifat := featureInvoice()
	tevkifat.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 2, Unit: "C62", UnitPrice: 100, VATRate: 20,
		Taxes: []InvoiceTax{{Type: tax.OTV1ListeTevkifat, Rate: 100}},
	}}
	if lines, totals, err := tevkifat.ComputeTotals(); err != nil ||
		lines[0].Taxes[0].TaxAmount != 400 || lines[0].Taxes[0].TaxVATAmount != 80 ||
		totals.CalculatedVAT != 120 || totals.AdditionalTaxes != 400 ||
		totals.TotalTaxes != 520 || totals.GrandTotal != 720 ||
		totals.Withholdings != 400 || totals.PayableAmount != 320 {
		t.Errorf("OTV1ListeTevkifat = %#v %#v %v", lines[0], totals, err)
	}

	// ISTISNA with GTIP.
	istisna := featureInvoice()
	istisna.InvoiceType = "ISTISNA"
	istisna.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 0,
		GTIP: "080810100000",
	}}
	payload, err = istisna.PortalPayload()
	if err != nil {
		t.Fatalf("ISTISNA PortalPayload: %v", err)
	}
	if payload["malHizmetTable"].([]any)[0].(map[string]any)["gtip"] != "080810100000" {
		t.Errorf("gtip missing: %#v", payload["malHizmetTable"])
	}
	istisna.LineItems[0].GTIP = "123"
	if err := istisna.Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.gtip") {
		t.Errorf("invalid gtip should fail: %v", err)
	}

	// OZELMATRAH line-level special base.
	ozel := featureInvoice()
	ozel.InvoiceType = "OZELMATRAH"
	ozel.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 500, VATRate: 20,
		SpecialBaseReason: 805, SpecialBaseAmount: 1000,
	}}
	lines, totals, err = ozel.ComputeTotals()
	if err != nil || lines[0].VATAmount != 200 || totals.TaxBase != 500 ||
		totals.CalculatedVAT != 200 || totals.GrandTotal != 700 {
		t.Errorf("special base = %#v %#v %v", lines[0], totals, err)
	}
	payload, err = ozel.PortalPayload()
	if err != nil {
		t.Fatalf("OZELMATRAH PortalPayload: %v", err)
	}
	row = payload["malHizmetTable"].([]any)[0].(map[string]any)
	if row["ozelMatrahNedeni"] != 805 || row["ozelMatrahTutari"] != "1000.00" || row["kdvTutari"] != "200.00" {
		t.Errorf("special base row = %#v", row)
	}

	// Invalid special base and tax fields are rejected before any network call.
	bad := featureInvoice()
	bad.InvoiceType = "OZELMATRAH"
	bad.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		SpecialBaseReason: 999, SpecialBaseAmount: 0,
		Taxes: []InvoiceTax{
			{Type: tax.Type(0), Rate: 10},
			{Type: tax.Damga, Rate: 120, Amount: -1, VATAmount: math.NaN()},
		},
	}}
	paths := validationPaths(t, bad.Validate())
	for _, want := range []string{
		"lineItems.0.specialBaseReason", "lineItems.0.specialBaseAmount",
		"lineItems.0.taxes.0.type", "lineItems.0.taxes.1.rate",
		"lineItems.0.taxes.1.amount", "lineItems.0.taxes.1.vatAmount",
	} {
		if !containsPath(paths, want) {
			t.Errorf("paths = %v, missing %q", paths, want)
		}
	}
	wrongType := featureInvoice()
	wrongType.LineItems[0].SpecialBaseReason = 805
	wrongType.LineItems[0].SpecialBaseAmount = 100
	if err := wrongType.Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.specialBaseReason") {
		t.Errorf("special base reason on SATIS should fail: %v", err)
	}
	negative := featureInvoice()
	negative.LineItems[0].SpecialBaseAmount = -1
	if err := negative.Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.specialBaseAmount") {
		t.Errorf("negative special base should fail: %v", err)
	}
	kdvOnSale := featureInvoice()
	kdvOnSale.LineItems[0].Taxes = []InvoiceTax{{Type: tax.KDVTevkifat, Rate: 90}}
	if err := kdvOnSale.Validate(); err == nil || !containsPath(validationPaths(t, err), "lineItems.0.taxes.0.type") {
		t.Errorf("KDVTevkifat on SATIS should fail: %v", err)
	}
	goodKDV := featureInvoice()
	goodKDV.InvoiceType = "TEVKIFAT"
	goodKDV.LineItems[0].Taxes = []InvoiceTax{{Type: tax.KDVTevkifat, Rate: 90}}
	goodKDV.LineItems[0].WithholdingCode = 613
	if _, _, err := goodKDV.ComputeTotals(); err != nil {
		t.Errorf("explicit KDV plus withholding code should not duplicate: %v", err)
	}
}

func TestInvoiceTotalsWithholdingsOverrideAndDetailReturnItems(t *testing.T) {
	_, computed, err := ComputeInvoiceTotalsTestHelper(t)
	if err != nil {
		t.Fatal(err)
	}
	// Existing override behavior continues to work without withholdings.
	payable := 2250.0
	if merged, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{PayableAmount: &payable}); err != nil || merged.PayableAmount != 2250 {
		t.Fatalf("valid override failed: %v %#v", err, merged)
	}

	inv := featureInvoice()
	inv.InvoiceType = "TEVKIFAT"
	inv.LineItems = []InvoiceItem{{
		Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20, WithholdingCode: 613,
	}}
	_, totals, err := inv.ComputeTotals()
	if err != nil {
		t.Fatal(err)
	}
	goodPayable := totals.PayableAmount
	goodWithholding := totals.Withholdings
	if merged, err := MergeAndVerifyTotals(totals, &InvoiceTotalsOverride{
		PayableAmount: &goodPayable, Withholdings: &goodWithholding,
	}); err != nil || merged.Withholdings != 18 || merged.PayableAmount != 102 {
		t.Fatalf("withholding override failed: %v %#v", err, merged)
	}
	badPayable := totals.GrandTotal
	if _, err := MergeAndVerifyTotals(totals, &InvoiceTotalsOverride{PayableAmount: &badPayable}); err == nil ||
		!containsPath(validationPaths(t, err), "totals.payableAmount") {
		t.Errorf("unexpected bad payable override result: %v", err)
	}

	// Adding an invalid special base reason/date on detail/read paths is safe.
	detail := ToInvoiceDetail(map[string]any{"iadeTable": "not-an-array"}, "ettn")
	if len(detail.ReturnItems) != 0 {
		t.Errorf("bad iadeTable should be ignored, got %#v", detail.ReturnItems)
	}

	// Enum exposes the accommodation tax type.
	if invoice.KonaklamaVergisi.String() != "KONAKLAMAVERGISI" || invoice.KonaklamaVergisi.Alias() == "" {
		t.Errorf("KonaklamaVergisi = %q / %q", invoice.KonaklamaVergisi.String(), invoice.KonaklamaVergisi.Alias())
	}
	if !reflect.DeepEqual(invoice.OzelMatrah.Reasons(), invoice.OzelMatrah.Reasons()) {
		t.Error("Reasons should be deterministic")
	}
}
