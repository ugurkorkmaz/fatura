package entity

import (
	"os"
	"reflect"
	"sort"
	"testing"
)

func TestSelfEmployedReceiptPortalPayloadExactShapeAndChain(t *testing.T) {
	receipt := &SelfEmployedReceipt{
		DocumentNumber: "SMM1",
		Date:           "05/09/2026",
		Time:           "11:00:00",
		Payer: SelfEmployedPayer{
			TaxOrIdentityNumber: "1111111111",
			Title:               "ÖRNEK A.Ş.",
			FirstName:           "Ali",
			LastName:            "Yılmaz",
			TaxOffice:           "Kadıköy",
			Address: Address{
				City: "İstanbul", District: "Maltepe", Street: "Bağdat Cd.",
				BuildingNumber: "12", DoorNumber: "3", PostalCode: "34840",
			},
		},
		Description: "Eylül danışmanlık",
		LineItems: []SelfEmployedItem{{
			Description: "Danışmanlık", GrossFee: 10000,
			VATRate: 20, WithholdingRate: 20, VATWithholdingRate: 50,
		}},
	}

	payload, err := receipt.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}

	expected := []string{
		"aciklama", "adi", "belgeNumarasi", "binaAdi", "binaNo", "brtUcret",
		"bulvarCaddeSokak", "gvStpjTtari", "kapiNo", "kasabaKoy",
		"kdvTahakkukIcin", "kdvTtri", "kdvTvkftTtri", "kur", "mahalleSemtIlce",
		"netAlinanToplam", "netUcretTtr", "paraBirimi", "postaKodu", "saat",
		"sehir", "serbestTable", "soyadi", "tarih", "thsilEdilenKdv", "ulke",
		"unvan", "vergiDairesi", "vknTckn",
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
	for _, forbidden := range []string{"ettn", "uuid", "xxx", "malHizmetTable", "bulvarcaddesokak"} {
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
	eq("vknTckn", payload["vknTckn"], "1111111111")
	eq("tarih", payload["tarih"], "05/09/2026")
	eq("saat", payload["saat"], "11:00:00")
	eq("paraBirimi", payload["paraBirimi"], "TRY")
	eq("kur", payload["kur"], "0")
	eq("ulke", payload["ulke"], "Türkiye")
	eq("bulvarCaddeSokak", payload["bulvarCaddeSokak"], "Bağdat Cd.")
	eq("kdvTahakkukIcin", payload["kdvTahakkukIcin"], false)
	eq("brtUcret", payload["brtUcret"], "10000.00")
	eq("gvStpjTtari", payload["gvStpjTtari"], "2000.00")
	eq("netUcretTtr", payload["netUcretTtr"], "8000.00")
	eq("kdvTtri", payload["kdvTtri"], "2000.00")
	eq("kdvTvkftTtri", payload["kdvTvkftTtri"], "1000.00")
	eq("thsilEdilenKdv", payload["thsilEdilenKdv"], "1000.00")
	eq("netAlinanToplam", payload["netAlinanToplam"], "9000.00")

	table, ok := payload["serbestTable"].([]any)
	if !ok || len(table) != 1 {
		t.Fatalf("serbestTable = %#v", payload["serbestTable"])
	}
	line := table[0].(map[string]any)
	expectedLine := []string{
		"brutUcret", "kdv", "kdvTevkifatOrani", "neIcinAlindigi",
		"netAlinan", "netUcret", "stopaj",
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
	eq("line neIcinAlindigi", line["neIcinAlindigi"], "Danışmanlık")
	eq("line brutUcret", line["brutUcret"], "10000.00")
	eq("line kdv", line["kdv"], float64(20))
	eq("line stopaj", line["stopaj"], float64(20))
	eq("line netUcret", line["netUcret"], "8000.00")
	eq("line kdvTevkifatOrani", line["kdvTevkifatOrani"], float64(50))
	eq("line netAlinan", line["netAlinan"], "9000.00")
}

func TestSelfEmployedReceiptForeignCurrencyAndMultipleLines(t *testing.T) {
	rate := 41.15
	receipt := &SelfEmployedReceipt{
		Date:          "05/09/2026",
		Time:          "11:00:00",
		Currency:      "USD",
		CurrencyRate:  &rate,
		Payer:         SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", FirstName: "Ali"},
		ForVATAccrual: true,
		LineItems: []SelfEmployedItem{
			{Description: "A", GrossFee: 10.05, VATRate: 20},
			{Description: "B", GrossFee: 100, VATRate: 20, WithholdingRate: 20, VATWithholdingRate: 50},
		},
	}
	payload, err := receipt.PortalPayload()
	if err != nil {
		t.Fatal(err)
	}
	if payload["kur"] != "41.15" || payload["paraBirimi"] != "USD" || payload["kdvTahakkukIcin"] != true {
		t.Errorf("currency/boolean fields = %v %v %#v", payload["paraBirimi"], payload["kur"], payload["kdvTahakkukIcin"])
	}
	// Item A: gross 10.05 (1005 kuruş), VAT 20% = 201 kuruş -> 2.01.
	// Item B: gross 100.00, withholding 20% = 20.00, net 80.00; VAT 20% = 20.00,
	// VAT withholding 50% = 10.00, collected 10.00, net received 90.00.
	if payload["brtUcret"] != "110.05" || payload["kdvTtri"] != "22.01" ||
		payload["gvStpjTtari"] != "20.00" || payload["netUcretTtr"] != "90.05" ||
		payload["kdvTvkftTtri"] != "10.00" || payload["thsilEdilenKdv"] != "12.01" ||
		payload["netAlinanToplam"] != "102.06" {
		t.Errorf("totals = %v %v %v %v %v %v %v",
			payload["brtUcret"], payload["kdvTtri"], payload["gvStpjTtari"],
			payload["netUcretTtr"], payload["kdvTvkftTtri"], payload["thsilEdilenKdv"],
			payload["netAlinanToplam"])
	}

	noRate := &SelfEmployedReceipt{
		Currency:  "EUR",
		Payer:     SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "X"},
		LineItems: []SelfEmployedItem{{Description: "X", GrossFee: 1, VATRate: 0}},
	}
	if err := noRate.Validate(); err == nil {
		t.Fatal("expected currencyRate issue")
	} else if verr, ok := err.(*ValidationError); !ok || verr.Issues[0].Path != "currencyRate" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestSelfEmployedReceiptValidationCollectsIssues(t *testing.T) {
	receipt := &SelfEmployedReceipt{
		Payer: SelfEmployedPayer{TaxOrIdentityNumber: "123"},
		LineItems: []SelfEmployedItem{{
			Description: "", GrossFee: -1, VATRate: 101,
			WithholdingRate: -1, VATWithholdingRate: 101,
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
		"payer.taxOrIdentityNumber", "payer", "lineItems.0.description",
		"lineItems.0.grossFee", "lineItems.0.vatRate",
		"lineItems.0.withholdingRate", "lineItems.0.vatWithholdingRate",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	// Title alone is sufficient.
	titleOnly := &SelfEmployedReceipt{
		Payer:     SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "ÖRNEK A.Ş."},
		LineItems: []SelfEmployedItem{{Description: "X", GrossFee: 1, VATRate: 20}},
	}
	if err := titleOnly.Validate(); err != nil {
		t.Fatalf("title-only payer should validate: %v", err)
	}
}

func TestSelfEmployedReceiptDetailFromFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/self_employed_receipt_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeSelfEmployedReceiptDetail(data, "requested")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Ettn != "22222222-3333-4444-8555-666666666666" {
		t.Errorf("Ettn = %q", detail.Ettn)
	}
	if detail.DocumentNumber != "SMM202600000001" || detail.Date != "05/09/2026" ||
		detail.Time != "11:00:00" || detail.Currency != "TRY" || detail.CurrencyRate != 0 {
		t.Errorf("header = %#v", detail)
	}
	if detail.Payer.TaxOrIdentityNumber != "1111111111" || detail.Payer.Title != "ÖRNEK A.Ş." ||
		detail.Payer.FirstName != "Ali" || detail.Payer.LastName != "Yılmaz" ||
		detail.Payer.TaxOffice != "Kadıköy" {
		t.Errorf("payer = %#v", detail.Payer)
	}
	if detail.Payer.Address.Country != "Türkiye" || detail.Payer.Address.Street != "Bağdat Cd." ||
		detail.Payer.Address.City != "İstanbul" || detail.Payer.Address.District != "Maltepe" ||
		detail.Payer.Address.PostalCode != "34840" {
		t.Errorf("payer address = %#v", detail.Payer.Address)
	}
	if detail.Description != "Eylül danışmanlık" || !detail.ForVATAccrual {
		t.Errorf("description/vat accrual = %q %v", detail.Description, detail.ForVATAccrual)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("line items = %#v", detail.LineItems)
	}
	line := detail.LineItems[0]
	if line.WithholdingAmount != 2000 || line.NetFee != 8000 || line.VATAmount != 2000 ||
		line.VATWithholdingAmount != 1000 || line.CollectedVAT != 1000 || line.NetReceived != 9000 {
		t.Errorf("computed line = %#v", line)
	}
	if detail.Totals.GrossFee != 10000 || detail.Totals.Withholding != 2000 ||
		detail.Totals.NetFee != 8000 || detail.Totals.VAT != 2000 ||
		detail.Totals.VATWithholding != 1000 || detail.Totals.CollectedVAT != 1000 ||
		detail.Totals.NetReceived != 9000 {
		t.Errorf("totals = %#v", detail.Totals)
	}
	if detail.Raw["kdvTahakkukIcin"] != true {
		t.Errorf("raw not retained: %#v", detail.Raw["kdvTahakkukIcin"])
	}
}

func TestSelfEmployedReceiptDetailClampingAndStrictBoolean(t *testing.T) {
	raw := map[string]any{
		"tarih":           "05-09-2026",
		"kdvTahakkukIcin": "true",
		"serbestTable": []any{
			map[string]any{
				"neIcinAlindigi": "Bozuk", "brutUcret": -5, "kdv": 500,
				"stopaj": -10, "kdvTevkifatOrani": 999,
			},
		},
	}
	detail := ToSelfEmployedReceiptDetail(raw, "fallback")
	if detail.Ettn != "fallback" {
		t.Errorf("Ettn fallback = %q", detail.Ettn)
	}
	if detail.Currency != "TRY" || detail.ForVATAccrual {
		t.Errorf("defaults/strict bool = %q %v", detail.Currency, detail.ForVATAccrual)
	}
	if detail.Date != "05/09/2026" || detail.Time != "" {
		t.Errorf("date/time = %q %q", detail.Date, detail.Time)
	}
	line := detail.LineItems[0]
	if line.NetFee != 0 || line.VATAmount != 0 || line.WithholdingAmount != 0 ||
		line.VATWithholdingAmount != 0 || line.CollectedVAT != 0 || line.NetReceived != 0 {
		t.Errorf("clamped chain = %#v", line)
	}
}
