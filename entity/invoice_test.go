package entity

import (
	"math"
	"os"
	"reflect"
	"sort"
	"testing"
)

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestInvoicePortalPayloadExactShapeAndDefaults(t *testing.T) {
	invoice := &Invoice{
		Date: "05/09/2026",
		Time: "14:35:00",
		Buyer: Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               "ÖRNEK A.Ş.",
			TaxOffice:           "Kadıköy",
			Address: Address{
				City:     "İstanbul",
				District: "Maltepe",
				Street:   "Bağdat Cd.",
			},
			Contact: Contact{Email: "muhasebe@ornek.test"},
		},
		LineItems: []InvoiceItem{{
			Name:              "Danışmanlık",
			Quantity:          4,
			Unit:              "HUR",
			UnitPrice:         500,
			DiscountRate:      10,
			DiscountReason:    "Kampanya",
			VATRate:           20,
			AdditionalTaxRate: 5,
		}},
	}

	payload, err := invoice.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}

	expected := []string{
		"aliciAdi", "aliciSoyadi", "aliciUnvan", "belgeNumarasi", "binaAdi",
		"binaNo", "bulvarcaddesokak", "dovzTLkur", "eposta", "faturaTarihi",
		"faturaTipi", "fax", "fisNo", "fisSaati", "fisTarihi", "fisTipi",
		"hangiTip", "hesaplanankdv", "iadeTable", "irsaliyeNumarasi",
		"irsaliyeTarihi", "kapiNo", "kasabaKoy", "mahalleSemtIlce",
		"malHizmetTable", "malhizmetToplamTutari", "matrah", "not",
		"odenecekTutar", "okcSeriNo", "ozelMatrahOrani", "ozelMatrahTutari",
		"ozelMatrahVergiTutari", "paraBirimi", "postaKodu", "saat", "sehir",
		"siparisNumarasi", "siparisTarihi", "tel", "tip", "toplamIskonto",
		"ulke", "vergiCesidi", "vergiDairesi", "vergilerDahilToplamTutar",
		"vergilerToplami", "vknTckn", "websitesi", "zRaporNo",
	}
	sort.Strings(expected)
	actual := sortedKeys(payload)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("payload keys mismatch\nactual:   %v\nexpected: %v", actual, expected)
	}
	for _, forbidden := range []string{"ettn", "faturaUuid", "uuid", "xxx", "iskontoArttm"} {
		if _, ok := payload[forbidden]; ok {
			t.Errorf("payload must not contain %q", forbidden)
		}
	}

	assertEqual := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}
	assertEqual("faturaTarihi", payload["faturaTarihi"], "05/09/2026")
	assertEqual("saat", payload["saat"], "14:35:00")
	assertEqual("paraBirimi", payload["paraBirimi"], "TRY")
	assertEqual("dovzTLkur", payload["dovzTLkur"], "0")
	assertEqual("faturaTipi", payload["faturaTipi"], "SATIS")
	assertEqual("hangiTip", payload["hangiTip"], "5000/30000")
	assertEqual("ulke", payload["ulke"], "Türkiye")
	assertEqual("vergiCesidi", payload["vergiCesidi"], " ")
	assertEqual("tip", payload["tip"], "İskonto")
	assertEqual("fisSaati", payload["fisSaati"], " ")
	assertEqual("fisTipi", payload["fisTipi"], " ")
	assertEqual("ozelMatrahTutari", payload["ozelMatrahTutari"], "0.00")
	assertEqual("ozelMatrahVergiTutari", payload["ozelMatrahVergiTutari"], "0.00")
	assertEqual("siparisTarihi", payload["siparisTarihi"], "")
	assertEqual("irsaliyeTarihi", payload["irsaliyeTarihi"], "")
	assertEqual("fisTarihi", payload["fisTarihi"], "")
	assertEqual("matrah", payload["matrah"], "1800.00")
	assertEqual("malhizmetToplamTutari", payload["malhizmetToplamTutari"], "2000.00")
	assertEqual("toplamIskonto", payload["toplamIskonto"], "200.00")
	assertEqual("hesaplanankdv", payload["hesaplanankdv"], "360.00")
	assertEqual("vergilerToplami", payload["vergilerToplami"], "450.00")
	assertEqual("vergilerDahilToplamTutar", payload["vergilerDahilToplamTutar"], "2250.00")
	assertEqual("odenecekTutar", payload["odenecekTutar"], "2250.00")
	if iade, ok := payload["iadeTable"].([]any); !ok || len(iade) != 0 {
		t.Errorf("iadeTable must be empty JSON array, got %#v", payload["iadeTable"])
	}

	table, ok := payload["malHizmetTable"].([]any)
	if !ok || len(table) != 1 {
		t.Fatalf("malHizmetTable = %#v", payload["malHizmetTable"])
	}
	line, ok := table[0].(map[string]any)
	if !ok {
		t.Fatalf("line = %#v", table[0])
	}
	expectedLine := []string{
		"birim", "birimFiyat", "fiyat", "iskontoNedeni", "iskontoOrani",
		"iskontoTutari", "kdvOrani", "kdvTutari", "malHizmet",
		"malHizmetTutari", "miktar", "ozelMatrahTutari", "vergiOrani",
		"vergininKdvTutari",
	}
	sort.Strings(expectedLine)
	if got := sortedKeys(line); !reflect.DeepEqual(got, expectedLine) {
		t.Fatalf("line keys mismatch\nactual:   %v\nexpected: %v", got, expectedLine)
	}
	assertEqual("line malHizmet", line["malHizmet"], "Danışmanlık")
	assertEqual("line miktar", line["miktar"], float64(4))
	assertEqual("line birim", line["birim"], "HUR")
	assertEqual("line birimFiyat", line["birimFiyat"], "500.00")
	assertEqual("line fiyat", line["fiyat"], "2000.00")
	assertEqual("line iskontoOrani", line["iskontoOrani"], float64(10))
	assertEqual("line iskontoTutari", line["iskontoTutari"], "200.00")
	assertEqual("line iskontoNedeni", line["iskontoNedeni"], "Kampanya")
	assertEqual("line malHizmetTutari", line["malHizmetTutari"], "1800.00")
	assertEqual("line kdvOrani", line["kdvOrani"], float64(20))
	assertEqual("line kdvTutari", line["kdvTutari"], "360.00")
	assertEqual("line vergiOrani", line["vergiOrani"], float64(5))
	assertEqual("line vergininKdvTutari", line["vergininKdvTutari"], "90.00")
	assertEqual("line ozelMatrahTutari", line["ozelMatrahTutari"], "0.00")
}

func TestInvoicePortalPayloadOptionalFields(t *testing.T) {
	rate := 37.42
	invoice := &Invoice{
		DocumentNumber: "EAR1",
		Date:           "2026-09-05T10:00:00Z",
		Time:           "14:35:00",
		Currency:       "EUR",
		CurrencyRate:   &rate,
		InvoiceType:    "OZELMATRAH",
		Buyer:          Buyer{TaxOrIdentityNumber: "1111111111", FirstName: "Ali", LastName: "Yılmaz"},
		LineItems:      []InvoiceItem{{Name: "Lisans", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 0}},
		Note:           "not",
		OrderNumber:    "SIP-1",
		OrderDate:      "04-09-2026",
		WaybillNumber:  "IRS-1",
		WaybillDate:    "2026-09-03",
		Receipt: &ReceiptInfo{
			Number: "F-1", Date: "02/09/2026", Time: "12:00:00",
			Type: "YEMEK", ZReportNumber: "Z-1", CashRegisterSerialNumber: "OKC-1",
		},
		SpecialBase: &SpecialBase{Amount: 1000, Rate: 20, TaxAmount: 200, TaxType: "ÖİV"},
	}
	payload, err := invoice.PortalPayload()
	if err != nil {
		t.Fatalf("PortalPayload: %v", err)
	}
	if payload["dovzTLkur"] != "37.42" || payload["paraBirimi"] != "EUR" {
		t.Errorf("currency payload = %v %v", payload["paraBirimi"], payload["dovzTLkur"])
	}
	if payload["faturaTarihi"] != "05/09/2026" {
		t.Errorf("faturaTarihi = %v", payload["faturaTarihi"])
	}
	if payload["siparisTarihi"] != "04/09/2026" || payload["irsaliyeTarihi"] != "03/09/2026" {
		t.Errorf("order/waybill dates = %v / %v", payload["siparisTarihi"], payload["irsaliyeTarihi"])
	}
	if payload["fisTarihi"] != "02/09/2026" || payload["fisSaati"] != "12:00:00" || payload["fisTipi"] != "YEMEK" {
		t.Errorf("receipt payload = %v %v %v", payload["fisTarihi"], payload["fisSaati"], payload["fisTipi"])
	}
	if payload["ozelMatrahTutari"] != "1000.00" || payload["ozelMatrahOrani"] != float64(20) ||
		payload["ozelMatrahVergiTutari"] != "200.00" || payload["vergiCesidi"] != "ÖİV" {
		t.Errorf("special base payload = %v %v %v %v", payload["ozelMatrahTutari"], payload["ozelMatrahOrani"], payload["ozelMatrahVergiTutari"], payload["vergiCesidi"])
	}

	zero := 0.0
	noRate := &Invoice{
		Buyer:     Buyer{TaxOrIdentityNumber: "11111111111", Title: "X"},
		Currency:  "EUR",
		LineItems: []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1, VATRate: 0}},
	}
	_ = zero
	if err := noRate.Validate(); err == nil {
		t.Fatal("expected currencyRate validation error")
	} else if verr, ok := err.(*ValidationError); !ok || len(verr.Issues) != 1 || verr.Issues[0].Path != "currencyRate" {
		t.Fatalf("unexpected validation error: %#v", err)
	}
}

func TestInvoiceValidationCollectsAllIssues(t *testing.T) {
	invoice := &Invoice{
		Currency: "EUR",
		Buyer:    Buyer{TaxOrIdentityNumber: "123"},
		LineItems: []InvoiceItem{{
			Name: "", Quantity: 0, UnitPrice: -1, VATRate: 150,
			DiscountRate: 101, AdditionalTaxRate: -1,
		}},
		SpecialBase: &SpecialBase{Rate: 150, Amount: -1, TaxAmount: -1},
	}
	err := invoice.Validate()
	verr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T %v", err, err)
	}
	paths := make([]string, 0, len(verr.Issues))
	for _, issue := range verr.Issues {
		paths = append(paths, issue.Path)
	}
	want := []string{
		"buyer.taxOrIdentityNumber", "buyer", "lineItems.0.name",
		"lineItems.0.unit", "lineItems.0.quantity", "lineItems.0.unitPrice", "lineItems.0.vatRate",
		"lineItems.0.discountRate", "lineItems.0.additionalTaxRate",
		"specialBase.rate", "specialBase.amount", "specialBase.taxAmount",
		"currencyRate",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("issue paths = %v, want %v", paths, want)
	}

	noLines := &Invoice{Buyer: Buyer{TaxOrIdentityNumber: "1111111111", FirstName: "Ali"}}
	if err := noLines.Validate(); err == nil {
		t.Fatal("expected empty lineItems error")
	} else if verr, ok := err.(*ValidationError); !ok || verr.Issues[0].Path != "lineItems" {
		t.Fatalf("unexpected empty line error: %#v", err)
	}

	badDate := &Invoice{
		Date:      "31/02/2026",
		Time:      "99:99:99",
		Buyer:     Buyer{TaxOrIdentityNumber: "1111111111", FirstName: "Ali"},
		LineItems: []InvoiceItem{{Name: "X", Quantity: 1, Unit: "C62", UnitPrice: 1}},
	}
	if _, err := badDate.PortalPayload(); err == nil {
		t.Fatal("expected date error")
	}
	badDate.Date = "05/09/2026"
	if _, err := badDate.PortalPayload(); err == nil {
		t.Fatal("expected time error")
	}
}

func TestMergeAndVerifyTotals(t *testing.T) {
	_, computed, err := ComputeInvoiceTotalsTestHelper(t)
	if err != nil {
		t.Fatal(err)
	}

	payable := 2250.0
	merged, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{PayableAmount: &payable})
	if err != nil || merged.PayableAmount != 2250 {
		t.Fatalf("valid override failed: %v %#v", err, merged)
	}

	badGrand := 999.0
	if _, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{GrandTotal: &badGrand}); err == nil {
		t.Fatal("expected grandTotal inconsistency")
	} else if verr, ok := err.(*ValidationError); !ok || len(verr.Issues) == 0 || verr.Issues[0].Path != "totals.grandTotal" {
		t.Fatalf("unexpected error: %#v", err)
	}

	badVat := 1.0
	if _, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{CalculatedVAT: &badVat}); err == nil {
		t.Fatal("expected calculatedVat inconsistency")
	}

	near := computed.TaxBase + 1e-7
	if _, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{TaxBase: &near}); err != nil {
		t.Fatalf("tolerance should accept 1e-7 drift: %v", err)
	}
	cent := computed.TaxBase + 0.01
	if _, err := MergeAndVerifyTotals(computed, &InvoiceTotalsOverride{TaxBase: &cent}); err == nil {
		t.Fatal("one kuruş drift must be rejected")
	}
}

func ComputeInvoiceTotalsTestHelper(t *testing.T) ([]ComputedInvoiceItem, InvoiceTotals, error) {
	t.Helper()
	return computeInvoiceTotals([]InvoiceItem{{
		Name: "Danışmanlık", Quantity: 4, Unit: "HUR", UnitPrice: 500,
		DiscountRate: 10, VATRate: 20, AdditionalTaxRate: 5,
	}})
}

func TestInvoiceDetailFromFixture(t *testing.T) {
	data, err := os.ReadFile("../testdata/invoice_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	detail, err := DecodeInvoiceDetail(data, "requested-ettn")
	if err != nil {
		t.Fatalf("DecodeInvoiceDetail: %v", err)
	}
	if detail.Ettn != "requested-ettn" {
		t.Errorf("Ettn = %q", detail.Ettn)
	}
	if detail.DocumentNumber != "EAR2026000000123" || detail.Date != "05/09/2026" ||
		detail.Time != "09:07:48" || detail.Currency != "TRY" ||
		detail.CurrencyRate != 0 || detail.InvoiceType != "SATIS" {
		t.Errorf("header = %#v", detail)
	}
	if detail.Buyer.TaxOrIdentityNumber != "11111111111" || detail.Buyer.Title != "ÖRNEK A.Ş." ||
		detail.Buyer.FirstName != "Ali" || detail.Buyer.LastName != "Yılmaz" ||
		detail.Buyer.TaxOffice != "Kadıköy" {
		t.Errorf("buyer = %#v", detail.Buyer)
	}
	if detail.Buyer.Address.Country != "Türkiye" || detail.Buyer.Address.City != "İstanbul" ||
		detail.Buyer.Address.District != "Maltepe" || detail.Buyer.Address.Street != "Bağdat Cd." ||
		detail.Buyer.Address.PostalCode != "34840" {
		t.Errorf("address = %#v", detail.Buyer.Address)
	}
	if detail.Buyer.Contact.Email != "muhasebe@ornek.test" || detail.Buyer.Contact.Phone != "02161234567" {
		t.Errorf("contact = %#v", detail.Buyer.Contact)
	}
	if len(detail.LineItems) != 1 {
		t.Fatalf("lineItems = %#v", detail.LineItems)
	}
	line := detail.LineItems[0]
	if line.GrossAmount != 2000 || line.DiscountAmount != 200 || line.NetAmount != 1800 ||
		line.VATAmount != 360 || line.AdditionalTaxAmount != 90 {
		t.Errorf("computed line = %#v", line)
	}
	// The portal's own (Turkish-formatted) totals are preferred; additionalTaxes
	// is always computed because the portal has no separate field for it.
	if detail.Totals.LineTotal != 2000 || detail.Totals.TotalDiscount != 200 ||
		detail.Totals.TaxBase != 1800 || detail.Totals.CalculatedVAT != 360 ||
		detail.Totals.AdditionalTaxes != 90 || detail.Totals.TotalTaxes != 450 ||
		detail.Totals.GrandTotal != 2250 || detail.Totals.PayableAmount != 2300 {
		t.Errorf("totals = %#v", detail.Totals)
	}
	if detail.Note != "Teşekkürler" || detail.Raw["faturaTipi"] != "SATIS" {
		t.Errorf("note/raw = %q %#v", detail.Note, detail.Raw["faturaTipi"])
	}
}

func TestInvoiceDetailFallbackAndReadClamping(t *testing.T) {
	raw := map[string]any{
		"faturaTarihi": "",
		"malHizmetTable": []any{
			map[string]any{
				"malHizmet": "Bozuk", "miktar": -5, "birimFiyat": -10,
				"kdvOrani": 500, "iskontoOrani": -20, "vergiOrani": "abc",
			},
			map[string]any{
				"malHizmet": "Eksik", "birimFiyat": 100, "kdvOrani": 20,
			},
		},
	}
	detail := ToInvoiceDetail(raw, "ettn-x")
	if detail.Date != "" {
		t.Errorf("empty portal date must remain empty, got %q", detail.Date)
	}
	if detail.Currency != "TRY" || detail.InvoiceType != "SATIS" {
		t.Errorf("defaults = %q %q", detail.Currency, detail.InvoiceType)
	}
	if detail.Time == "" {
		t.Error("missing time should fall back to current time")
	}
	bad := detail.LineItems[0]
	if bad.GrossAmount != 0 || bad.NetAmount != 0 || bad.VATAmount != 0 || bad.AdditionalTaxAmount != 0 {
		t.Errorf("bad line should clamp to zero, got %#v", bad)
	}
	second := detail.LineItems[1]
	if second.Quantity != 1 || second.Unit != "C62" || second.GrossAmount != 100 || second.VATAmount != 20 {
		t.Errorf("second line defaults = %#v", second)
	}
	// If portal total fields are missing, fall back to the computed values.
	if detail.Totals.LineTotal != 100 || detail.Totals.TaxBase != 100 ||
		detail.Totals.CalculatedVAT != 20 || detail.Totals.GrandTotal != 120 ||
		detail.Totals.PayableAmount != 120 || detail.Totals.AdditionalTaxes != 0 {
		t.Errorf("fallback totals = %#v", detail.Totals)
	}
}

func TestMoneyHelpers(t *testing.T) {
	minor, err := ToMinor(0.615)
	if err != nil || minor != 62 {
		t.Fatalf("ToMinor(0.615) = %d, %v", minor, err)
	}
	if got := FormatMinor(minor); got != "0.62" {
		t.Errorf("FormatMinor(62) = %q", got)
	}
	percent, err := ApplyPercent(250, 64.6)
	if err != nil || percent != 162 {
		t.Fatalf("ApplyPercent(250, 64.6) = %d, %v", percent, err)
	}
	if _, err := ApplyPercent(100, 101); err == nil {
		t.Fatal("expected out-of-range percent error")
	}
	if got := FromMinor(150); math.Abs(got-1.5) > 1e-12 {
		t.Errorf("FromMinor(150) = %v", got)
	}
	if got := FormatMinor(-150); got != "-1.50" {
		t.Errorf("FormatMinor(-150) = %q", got)
	}
	if got := SumMinor([]int64{100, 250, 1}); got != 351 {
		t.Errorf("SumMinor = %d", got)
	}
}

func TestPortalFieldHelpers(t *testing.T) {
	if !IsValidTaxOrIdentityNumber("1111111111") || !IsValidTaxOrIdentityNumber("11111111111") {
		t.Error("10/11 digit numbers should be valid")
	}
	for _, bad := range []string{"", "123", "111111111 1", "1111111111a", "111111111111"} {
		if IsValidTaxOrIdentityNumber(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if got, err := FormatPortalDate("2026-09-03T10:00:00Z"); err != nil || got != "03/09/2026" {
		t.Errorf("ISO date = %q, %v", got, err)
	}
	if got, err := FormatPortalDate("03-09-2026"); err != nil || got != "03/09/2026" {
		t.Errorf("dash date = %q, %v", got, err)
	}
	if _, err := FormatPortalDate("31/02/2026"); err == nil {
		t.Error("31/02 should be rejected")
	}
	if got, err := FormatPortalTime("19:30:02"); err != nil || got != "19:30:02" {
		t.Errorf("time = %q, %v", got, err)
	}
	for _, bad := range []string{"24:00:00", "9:30:02", "99:99:99"} {
		if _, err := FormatPortalTime(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if got := NormalizeSummaryDate("03-09-2026"); got != "03/09/2026" {
		t.Errorf("normalize summary = %q", got)
	}
	if got := NormalizeSummaryDate("yarın"); got != "yarın" {
		t.Errorf("unparseable date should stay raw: %q", got)
	}
	if got := NormalizeSummaryDate(""); got != "" {
		t.Errorf("empty date should stay empty: %q", got)
	}
	if got := NormalizeSummaryDate(nil); len(got) != 10 {
		t.Errorf("nil date should default today: %q", got)
	}
	if num := numValue("1.234,56", 0); num != 1234.56 {
		t.Errorf("Turkish number parse = %v", num)
	}
	if num := numValue("1234.56", 0); num != 1234.56 {
		t.Errorf("dot number parse = %v", num)
	}
	if num := numValue("", 7); num != 7 {
		t.Errorf("empty num fallback = %v", num)
	}
	if str := strValue(float64(42), ""); str != "42" {
		t.Errorf("strValue number = %q", str)
	}
}
