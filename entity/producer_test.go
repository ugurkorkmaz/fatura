package entity

import (
	"os"
	"reflect"
	"sort"
	"testing"
)

func TestProducerReceiptPortalPayloadExactShapeAndMath(t *testing.T) {
	receipt := &ProducerReceipt{
		DocumentNumber: "MM1",
		Date:           "05/09/2026",
		Time:           "10:00:00",
		Producer:       Producer{TaxOrIdentityNumber: "11111111111", FirstName: "Ayşe", LastName: "Demir"},
		City:           "Konya",
		Website:        "https://uretim.test",
		Note:           "Eylül alımı",
		LineItems: []ProducerItem{{
			Name: "Buğday", Quantity: 3, Unit: "KGM", UnitPrice: 10.05,
			TaxRates: ProducerReceiptTaxRates{
				IncomeTaxWithholding: 2, PastureFund: 1,
				StockExchangeRegistration: 0.5, SocialSecurityPremium: 1,
			},
		}},
	}

	payload, err := receipt.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}

	expected := []string{
		"aliciAdi", "aliciSoyadi", "belgeNumarasi", "malhizmetToplamTutari",
		"mustahsilTable", "not", "odenecekTutar", "saat", "sehir", "tarih",
		"teslimTarih", "vergilerDahilToplamTutar", "vknTckn", "websitesi",
	}
	sort.Strings(expected)
	keys := make([]string, 0, len(payload))
	for key := range payload {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, expected) {
		t.Fatalf("payload keys mismatch\nactual:   %v\nexpected: %v", keys, expected)
	}
	for _, forbidden := range []string{"ettn", "uuid", "unvan", "hesaplananv0003", "hesaplananv9040", "hesaplananv8001", "hesaplananvSGK_PRIMTutari"} {
		if _, ok := payload[forbidden]; ok {
			t.Errorf("payload must not contain %q", forbidden)
		}
	}

	eq := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}
	eq("vknTckn", payload["vknTckn"], "11111111111")
	eq("aliciAdi", payload["aliciAdi"], "Ayşe")
	eq("aliciSoyadi", payload["aliciSoyadi"], "Demir")
	eq("tarih", payload["tarih"], "05/09/2026")
	eq("saat", payload["saat"], "10:00:00")
	eq("teslimTarih", payload["teslimTarih"], "05/09/2026")
	eq("malhizmetToplamTutari", payload["malhizmetToplamTutari"], "30.15")
	eq("vergilerDahilToplamTutar", payload["vergilerDahilToplamTutar"], "30.15")
	eq("odenecekTutar", payload["odenecekTutar"], "28.80")

	table, ok := payload["mustahsilTable"].([]any)
	if !ok || len(table) != 1 {
		t.Fatalf("mustahsilTable = %#v", payload["mustahsilTable"])
	}
	line := table[0].(map[string]any)
	expectedLine := []string{
		"birim", "birimFiyat", "malHizmet", "malHizmetTutari", "miktar",
		"v0003Orani", "v0003Tutari", "v8001Orani", "v8001Tutari",
		"v9040Orani", "v9040Tutari", "vSGK_PRIMOrani", "vSGK_PRIMTutari",
	}
	sort.Strings(expectedLine)
	actualLine := make([]string, 0, len(line))
	for key := range line {
		actualLine = append(actualLine, key)
	}
	sort.Strings(actualLine)
	if !reflect.DeepEqual(actualLine, expectedLine) {
		t.Fatalf("line keys mismatch\nactual:   %v\nexpected: %v", actualLine, expectedLine)
	}
	eq("line malHizmet", line["malHizmet"], "Buğday")
	eq("line miktar", line["miktar"], float64(3))
	eq("line birim", line["birim"], "KGM")
	eq("line birimFiyat", line["birimFiyat"], "10.05")
	eq("line malHizmetTutari", line["malHizmetTutari"], "30.15")
	eq("line v0003Orani", line["v0003Orani"], float64(2))
	eq("line v0003Tutari", line["v0003Tutari"], "0.60")
	eq("line v9040Orani", line["v9040Orani"], float64(1))
	eq("line v9040Tutari", line["v9040Tutari"], "0.30")
	eq("line v8001Orani", line["v8001Orani"], float64(0.5))
	// 8001 is calculated on the full line amount; the reduced tax base is not used.
	eq("line v8001Tutari", line["v8001Tutari"], "0.15")
	eq("line vSGK_PRIMOrani", line["vSGK_PRIMOrani"], float64(1))
	eq("line vSGK_PRIMTutari", line["vSGK_PRIMTutari"], "0.30")
}

func TestProducerReceiptDefaultDateAndExplicitDeliveryDate(t *testing.T) {
	receipt := &ProducerReceipt{
		Date:      "05/09/2026",
		Producer:  Producer{TaxOrIdentityNumber: "1111111111", LastName: "Demir"},
		LineItems: []ProducerItem{{Name: "Süt", Quantity: 1, Unit: "LTR", UnitPrice: 10}},
	}
	payload, err := receipt.PortalPayload()
	if err != nil {
		t.Fatal(err)
	}
	if payload["teslimTarih"] != "05/09/2026" {
		t.Errorf("delivery default = %v", payload["teslimTarih"])
	}
	if payload["aliciAdi"] != "" || payload["aliciSoyadi"] != "Demir" {
		t.Errorf("name fields = %v %v", payload["aliciAdi"], payload["aliciSoyadi"])
	}
	receipt.DeliveryDate = "04-09-2026"
	payload, err = receipt.PortalPayload()
	if err != nil {
		t.Fatal(err)
	}
	if payload["teslimTarih"] != "04/09/2026" {
		t.Errorf("explicit delivery = %v", payload["teslimTarih"])
	}
}

func TestProducerReceiptValidationCollectsIssues(t *testing.T) {
	receipt := &ProducerReceipt{
		Producer: Producer{TaxOrIdentityNumber: "123"},
		LineItems: []ProducerItem{{
			Name: "", Quantity: 0, UnitPrice: -1,
			TaxRates: ProducerReceiptTaxRates{-1, 101, 101, 101},
		}},
	}
	err := receipt.Validate()
	verr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected ValidationError, got %#v", err)
	}
	paths := make([]string, 0, len(verr.Issues))
	for _, issue := range verr.Issues {
		paths = append(paths, issue.Path)
	}
	want := []string{
		"producer.taxOrIdentityNumber", "producer", "lineItems.0.name",
		"lineItems.0.unit", "lineItems.0.quantity", "lineItems.0.unitPrice",
		"lineItems.0.taxRates.incomeTaxWithholding",
		"lineItems.0.taxRates.pastureFund",
		"lineItems.0.taxRates.stockExchangeRegistration",
		"lineItems.0.taxRates.socialSecurityPremium",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	empty := &ProducerReceipt{Producer: Producer{TaxOrIdentityNumber: "1111111111", FirstName: "Ali"}}
	if err := empty.Validate(); err == nil {
		t.Fatal("expected empty lineItems error")
	}
}

func TestProducerReceiptDetailFromFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/producer_receipt_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeProducerReceiptDetail(data, "requested")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Ettn != "11111111-2222-4333-8444-555555555555" {
		t.Errorf("Ettn = %q", detail.Ettn)
	}
	if detail.DocumentNumber != "MM202600000001" || detail.Date != "05/09/2026" ||
		detail.Time != "10:00:00" || detail.DeliveryDate != "05/09/2026" {
		t.Errorf("header = %#v", detail)
	}
	if detail.Producer != (Producer{TaxOrIdentityNumber: "11111111111", FirstName: "Ayşe", LastName: "Demir"}) {
		t.Errorf("producer = %#v", detail.Producer)
	}
	if detail.City != "Konya" || detail.Website != "https://uretim.test" || detail.Note != "Makbuz notu" {
		t.Errorf("producer fields = %#v", detail)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("lines = %#v", detail.LineItems)
	}
	line := detail.LineItems[0]
	if line.Amount != 1200 || line.Quantity != 100 || line.Unit != "KGM" || line.UnitPrice != 12 {
		t.Errorf("line = %#v", line)
	}
	if line.TaxAmounts.IncomeTaxWithholding != 24 || line.TaxAmounts.PastureFund != 12 ||
		line.TaxAmounts.StockExchangeRegistration != 6 || line.TaxAmounts.SocialSecurityPremium != 12 {
		t.Errorf("tax amounts = %#v", line.TaxAmounts)
	}
	if line.TotalTaxes != 54 {
		t.Errorf("line total taxes = %v", line.TotalTaxes)
	}
	if detail.Totals.LineTotal != 1200 || detail.Totals.GrandTotal != 1200 ||
		detail.Totals.PayableAmount != 1146 || detail.Totals.TotalTaxes != 54 ||
		detail.Totals.TaxAmounts.IncomeTaxWithholding != 24 ||
		detail.Totals.TaxAmounts.PastureFund != 12 ||
		detail.Totals.TaxAmounts.StockExchangeRegistration != 6 ||
		detail.Totals.TaxAmounts.SocialSecurityPremium != 12 {
		t.Errorf("totals = %#v", detail.Totals)
	}
	if numField(detail.Raw, "odenecekTutar", 0) != 1146 {
		t.Errorf("raw not retained: %#v", detail.Raw["odenecekTutar"])
	}
}

func TestProducerReceiptDetailRawNotRecalculatedAndFallbacks(t *testing.T) {
	raw := map[string]any{
		"tarih": "05-09-2026",
		"not":   "satır\n\n",
		"mustahsilTable": []any{
			map[string]any{
				"malHizmet": "X", "miktar": 2, "birimFiyat": 10,
				"malHizmetTutari": 999,
				"v0003Orani":      5, "v0003Tutari": 1.25,
				"v9040Orani": 0, "v9040Tutari": 0,
				"v8001Orani": 0, "v8001Tutari": 0,
				"vSGK_PRIMOrani": 0, "vSGK_PRIMTutari": 0,
			},
		},
		"malhizmetToplamTutari":     20,
		"vergilerDahilToplamTutar":  20,
		"odenecekTutar":             77.77,
		"hesaplananv0003":           1.25,
		"hesaplananvSGK_PRIMTutari": 0.5,
	}
	detail := ToProducerReceiptDetail(raw, "fallback-ettn")
	if detail.Ettn != "fallback-ettn" {
		t.Errorf("Ettn fallback = %q", detail.Ettn)
	}
	if detail.Date != "05/09/2026" {
		t.Errorf("date = %q", detail.Date)
	}
	if detail.Note != "satır\n" {
		t.Errorf("only one trailing newline must be stripped: %q", detail.Note)
	}
	line := detail.LineItems[0]
	if line.Unit != "C62" || line.Amount != 999 || line.TaxAmounts.IncomeTaxWithholding != 1.25 ||
		line.TotalTaxes != 1.25 {
		t.Errorf("line raw values = %#v", line)
	}
	if detail.Totals.PayableAmount != 77.77 || detail.Totals.TotalTaxes != 1.75 ||
		detail.Totals.TaxAmounts.SocialSecurityPremium != 0.5 {
		t.Errorf("totals raw values = %#v", detail.Totals)
	}
}
