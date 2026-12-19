package enum_test

import (
	"strings"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity/enum"
	"github.com/ugurkorkmaz/fatura/entity/enum/arsiv"
	"github.com/ugurkorkmaz/fatura/entity/enum/currency"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
	"github.com/ugurkorkmaz/fatura/entity/enum/invoice"
	"github.com/ugurkorkmaz/fatura/entity/enum/method"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
	"github.com/ugurkorkmaz/fatura/entity/enum/unit"
)

func TestLookupIsBoundsSafe(t *testing.T) {
	values := []string{"a", "b"}
	if got := enum.Lookup(values, -1); got != "" {
		t.Errorf("negative index = %q", got)
	}
	if got := enum.Lookup(values, 2); got != "" {
		t.Errorf("out-of-range index = %q", got)
	}
	if got := enum.Lookup(values, 1); got != "b" {
		t.Errorf("valid index = %q", got)
	}
}

func TestUnitEnumMatchesPortalCodes(t *testing.T) {
	expected := map[unit.Type]string{
		unit.Gun:  "DAY",
		unit.Ay:   "MON",
		unit.Yil:  "ANN",
		unit.Saat: "HUR",
		unit.Dk:   "D61",
		unit.Sn:   "D62",
		unit.Adet: "C62",
		unit.Pk:   "PA",
		unit.Kgm:  "KGM",
		unit.Ltr:  "LTR",
		unit.Mmt:  "MMT",
		unit.Cm2:  "CMK",
		unit.Cmq:  "CMQ",
		unit.M2:   "MTK",
		unit.M3:   "MTQ",
		unit.Ct:   "CT",
		unit.Pr:   "PR",
		unit.Kwh:  "KWH",
		unit.Dzn:  "DZN",
		unit.T3:   "T3",
	}
	for value, want := range expected {
		if got := value.String(); got != want {
			t.Errorf("unit %d String() = %q, want %q", int(value), got, want)
		}
		if value.Alias() == "" {
			t.Errorf("unit %q alias is empty", want)
		}
	}
	if got := unit.Ct.Alias(); got != "Karat" {
		t.Errorf("Ct alias = %q", got)
	}
	if got := unit.Pr.Alias(); got != "Çift" {
		t.Errorf("Pr alias = %q", got)
	}
	for offset := 0; offset < 50; offset++ {
		value := unit.Type(int(enum.HeadEnumUnit) + offset)
		if value.String() == "" || value.Alias() == "" {
			t.Errorf("unit offset %d should be populated, got %q / %q", offset, value.String(), value.Alias())
		}
	}
	if got := unit.Type(int(enum.HeadEnumUnit) + 50).String(); got != "" {
		t.Errorf("out-of-range unit = %q", got)
	}
}

func TestTaxEnumMappingsAreAligned(t *testing.T) {
	checks := []struct {
		value     tax.Type
		code      string
		aliasPart string
	}{
		{tax.GVStopaj, "0003", "Gelir Vergisi Stopajı"},
		{tax.MeraFonu, "9040", "Mera Fonu"},
		{tax.BorsaTescil, "8001", "Borsa Tescil Ücreti"},
		{tax.SGKPrim, "SGK_PRIM", "SGK Prim"},
	}
	for _, check := range checks {
		if got := check.value.String(); got != check.code {
			t.Errorf("tax %d String() = %q, want %q", int(check.value), got, check.code)
		}
		if got := check.value.Alias(); !strings.Contains(got, check.aliasPart) {
			t.Errorf("tax %q alias = %q, want substring %q", check.code, got, check.aliasPart)
		}
	}
	if !tax.SGKPrim.IsStoppage() {
		t.Error("SGKPrim should be a stoppage")
	}
	for offset := 0; offset < 30; offset++ {
		value := tax.Type(int(enum.HeadEnumTax) + offset)
		if value.String() == "" || value.Alias() == "" {
			t.Errorf("tax offset %d should be populated, got %q / %q", offset, value.String(), value.Alias())
		}
	}
	if got := tax.Type(int(enum.HeadEnumTax) + 30).String(); got != "" {
		t.Errorf("out-of-range tax = %q", got)
	}
}

func TestCurrencyEnumMappingsAndEntries(t *testing.T) {
	for _, tc := range []struct {
		value currency.Type
		code  string
	}{
		{currency.TRY, "TRY"},
		{currency.USD, "USD"},
		{currency.EUR, "EUR"},
		{currency.GBP, "GBP"},
		{currency.CHF, "CHF"},
		{currency.JPY, "JPY"},
		{currency.RUB, "RUB"},
		{currency.CNY, "CNY"},
		{currency.SAR, "SAR"},
		{currency.AZN, "AZN"},
	} {
		if got := tc.value.String(); got != tc.code {
			t.Errorf("currency %d String() = %q, want %q", int(tc.value), got, tc.code)
		}
		if tc.value.Alias() == "" {
			t.Errorf("currency %q alias is empty", tc.code)
		}
	}
	if got := currency.TOP.Alias(); got != "Pa'anga" || strings.Contains(got, "&") {
		t.Errorf("TOP alias = %q", got)
	}
	for offset := 0; offset < 166; offset++ {
		value := currency.Type(int(enum.HeadEnumCurrency) + offset)
		if value.String() == "" || value.Alias() == "" {
			t.Errorf("currency offset %d should be populated, got %q / %q", offset, value.String(), value.Alias())
		}
		if strings.Contains(value.Alias(), "&") {
			t.Errorf("currency offset %d alias contains HTML entity: %q", offset, value.Alias())
		}
	}
	if got := currency.Type(int(enum.HeadEnumCurrency) + 166).String(); got != "" {
		t.Errorf("out-of-range currency = %q", got)
	}
}

func TestInvoiceEnumTypesAndReasonCopy(t *testing.T) {
	checks := map[invoice.Type]string{
		invoice.Satis:         "SATIS",
		invoice.Iade:          "IADE",
		invoice.Tevkifat:      "TEVKIFAT",
		invoice.Istisna:       "ISTISNA",
		invoice.OzelMatrah:    "OZELMATRAH",
		invoice.IhracKayitli:  "IHRACKAYITLI",
		invoice.HksSatis:      "HKSSATIS",
		invoice.HksKomisyoncu: "HKSKOMISYONCU",
	}
	for value, want := range checks {
		if got := value.String(); got != want {
			t.Errorf("invoice type %d String() = %q, want %q", int(value), got, want)
		}
		if value.Alias() == "" {
			t.Errorf("invoice type %q alias is empty", want)
		}
	}
	reasons := invoice.OzelMatrah.Reasons()
	if reasons == nil || reasons[801] == "" {
		t.Fatalf("OzelMatrah reasons = %#v", reasons)
	}
	reasons[801] = "değiştirildi"
	if got := invoice.OzelMatrah.Reasons()[801]; got == "değiştirildi" {
		t.Error("Reasons() must return a defensive copy")
	}
	if got := invoice.Satis.Reasons(); got != nil {
		t.Errorf("non-OzelMatrah Reasons() = %#v, want nil", got)
	}
	if got := invoice.Type(999999).String(); got != "" {
		t.Errorf("invalid invoice type = %q", got)
	}
}

func TestOtherEnumsMatchPortalValues(t *testing.T) {
	if got := arsiv.EArsiv.String(); got != "5000/30000" {
		t.Errorf("arsiv.EArsiv = %q", got)
	}
	if got := arsiv.EArsivBuyuk.String(); got != "Buyuk" {
		t.Errorf("arsiv.EArsivBuyuk = %q", got)
	}
	if arsiv.EArsivBuyuk.Alias() == "" {
		t.Error("arsiv alias should be non-empty")
	}

	if document.Invoice.String() != "FATURA" ||
		document.ProducerReceipt.String() != "MÜSTAHSİL MAKBUZU" ||
		document.SelfEmployedReceipt.String() != "SERBEST MESLEK MAKBUZU" {
		t.Errorf("document enum values: %q %q %q",
			document.Invoice.String(), document.ProducerReceipt.String(), document.SelfEmployedReceipt.String())
	}
	if got := document.Type(999999).String(); got != "" {
		t.Errorf("invalid document type = %q", got)
	}

	if method.Noter.String() != "NOTER" ||
		method.TaahhutluMektup.String() != "TAAHHUTLU_MEKTUP" ||
		method.Telgraf.String() != "TELGRAF" ||
		method.Kep.String() != "KEP" {
		t.Errorf("method enum values: %q %q %q %q",
			method.Noter.String(), method.TaahhutluMektup.String(),
			method.Telgraf.String(), method.Kep.String())
	}
}
