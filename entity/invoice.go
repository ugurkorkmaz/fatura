package entity

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// ReceiptInfo, ödeme kaydedici cihaz (yazar kasa) fişi bilgilerini taşır.
type ReceiptInfo struct {
	Number                   string
	Date                     string
	Time                     string
	Type                     string
	ZReportNumber            string
	CashRegisterSerialNumber string
}

// SpecialBase, özel matrah faturalarına ait alanları taşır. Toplam hesabına
// girmez; olduğu gibi portala iletilir.
type SpecialBase struct {
	Amount    float64
	Rate      float64
	TaxAmount float64
	TaxType   string
}

// InvoiceTotals, fatura düzeyindeki parasal toplamları taşır. Tutarlar lira
// cinsindendir.
type InvoiceTotals struct {
	LineTotal       float64
	TotalDiscount   float64
	TaxBase         float64
	CalculatedVAT   float64
	AdditionalTaxes float64
	TotalTaxes      float64
	GrandTotal      float64
	PayableAmount   float64
}

// InvoiceTotalsOverride, çağıranın hesaplanan toplamların üzerine yazmak
// istediği alanların kısmî kümesidir. Yalnızca işaret edilen alanlar
// uygulanır; sonuç tutarlılık eşitliklerine karşı doğrulanır.
type InvoiceTotalsOverride struct {
	LineTotal       *float64
	TotalDiscount   *float64
	TaxBase         *float64
	CalculatedVAT   *float64
	AdditionalTaxes *float64
	TotalTaxes      *float64
	GrandTotal      *float64
	PayableAmount   *float64
}

// Invoice, EARSIV_PORTAL_FATURA_OLUSTUR komutuna gönderilecek e-Arşiv
// fatura girdisidir. Tutarlar lira cinsindendir ve kuruş hassasiyetinde
// hesaplanır. ETTN/UUID alanı bilinçli olarak yoktur; portal bu alanları
// kendisi üretir.
type Invoice struct {
	DocumentNumber string
	// Date dd/MM/yyyy, dd-MM-yyyy veya yyyy-MM-dd; boşsa bugün.
	Date string
	// Time HH:mm:ss; boşsa şimdiki saat.
	Time          string
	Currency      string
	CurrencyRate  *float64
	InvoiceType   string
	Buyer         Buyer
	LineItems     []InvoiceItem
	Totals        *InvoiceTotalsOverride
	Note          string
	OrderNumber   string
	OrderDate     string
	WaybillNumber string
	WaybillDate   string
	Receipt       *ReceiptInfo
	SpecialBase   *SpecialBase
}

// InvoiceDetail, EARSIV_PORTAL_FATURA_GETIR yanıtından okunan fatura
// detayıdır. Kalem tutarları oranlardan yeniden hesaplanır; belge toplamları
// öncelikle portalın kendi yanıtından okunur.
type InvoiceDetail struct {
	Ettn           string
	DocumentNumber string
	Date           string
	Time           string
	Currency       string
	CurrencyRate   float64
	InvoiceType    string
	Buyer          Buyer
	LineItems      []ComputedInvoiceItem
	Totals         InvoiceTotals
	Note           string
	Raw            map[string]any
}

// Validate, faturayı portala göndermeden önce doğrular ve tüm sorunları tek
// hatada toplar.
func (i *Invoice) Validate() error {
	if i == nil {
		return singleIssueError("Fatura doğrulama başarısız", "", "Fatura boş olamaz.")
	}
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if !IsValidTaxOrIdentityNumber(i.Buyer.TaxOrIdentityNumber) {
		add("buyer.taxOrIdentityNumber", "VKN 10 haneli, TCKN 11 haneli ve yalnızca rakamlardan oluşmalı.")
	}
	hasTitle := strings.TrimSpace(i.Buyer.Title) != ""
	hasName := strings.TrimSpace(i.Buyer.FirstName) != "" || strings.TrimSpace(i.Buyer.LastName) != ""
	if !hasTitle && !hasName {
		add("buyer", "Alıcı için ya ünvan ya da ad/soyad verilmeli.")
	}

	if len(i.LineItems) == 0 {
		add("lineItems", "Fatura en az bir kalem içermeli.")
	}
	for index, item := range i.LineItems {
		at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
		if strings.TrimSpace(item.Name) == "" {
			add(at("name"), "Kalem adı boş olamaz.")
		}
		if strings.TrimSpace(item.Unit) == "" {
			add(at("unit"), "Birim kodu boş olamaz.")
		}
		if !isFinite(item.Quantity) || item.Quantity <= 0 {
			add(at("quantity"), "Miktar pozitif bir sayı olmalı.")
		}
		if !isFinite(item.UnitPrice) || item.UnitPrice < 0 {
			add(at("unitPrice"), "Birim fiyat negatif olamaz.")
		}
		if !isFinite(item.VATRate) || item.VATRate < 0 || item.VATRate > 100 {
			add(at("vatRate"), "KDV oranı 0 ile 100 arasında bir yüzde olmalı.")
		}
		if !isFinite(item.DiscountRate) || item.DiscountRate < 0 || item.DiscountRate > 100 {
			add(at("discountRate"), "İskonto oranı 0 ile 100 arasında bir yüzde olmalı.")
		}
		if !isFinite(item.AdditionalTaxRate) || item.AdditionalTaxRate < 0 || item.AdditionalTaxRate > 100 {
			add(at("additionalTaxRate"), "Ek vergi oranı 0 ile 100 arasında bir yüzde olmalı.")
		}
	}

	if i.SpecialBase != nil {
		special := i.SpecialBase
		if !isFinite(special.Rate) || special.Rate < 0 || special.Rate > 100 {
			add("specialBase.rate", "Özel matrah oranı 0 ile 100 arasında bir yüzde olmalı.")
		}
		if !isFinite(special.Amount) || special.Amount < 0 {
			add("specialBase.amount", "Özel matrah tutarı negatif olmayan bir sayı olmalı.")
		}
		if !isFinite(special.TaxAmount) || special.TaxAmount < 0 {
			add("specialBase.taxAmount", "Özel matrah tutarı negatif olmayan bir sayı olmalı.")
		}
	}

	currency := i.Currency
	if currency == "" {
		currency = "TRY"
	}
	if currency != "TRY" {
		rate := i.CurrencyRate
		if rate == nil || !isFinite(*rate) || *rate <= 0 {
			add("currencyRate", fmt.Sprintf("%s para biriminde döviz kuru zorunlu ve pozitif olmalı.", currency))
		}
	}

	if len(issues) > 0 {
		return newValidationError("Fatura doğrulama başarısız", issues)
	}
	return nil
}

// ComputeTotals, fatura kalemlerini hesaplar ve belge toplamlarını döner.
func (i *Invoice) ComputeTotals() ([]ComputedInvoiceItem, InvoiceTotals, error) {
	if i == nil {
		return nil, InvoiceTotals{}, singleIssueError("Fatura doğrulama başarısız", "", "Fatura boş olamaz.")
	}
	return computeInvoiceTotals(i.LineItems)
}

// MergeAndVerifyTotals, kısmî toplam override'ını hesaplanan toplamların
// üzerine uygular ve tutarlılık eşitliklerini doğrular.
func MergeAndVerifyTotals(computed InvoiceTotals, override *InvoiceTotalsOverride) (InvoiceTotals, error) {
	if override == nil {
		return computed, nil
	}
	merged := computed
	if override.LineTotal != nil {
		merged.LineTotal = *override.LineTotal
	}
	if override.TotalDiscount != nil {
		merged.TotalDiscount = *override.TotalDiscount
	}
	if override.TaxBase != nil {
		merged.TaxBase = *override.TaxBase
	}
	if override.CalculatedVAT != nil {
		merged.CalculatedVAT = *override.CalculatedVAT
	}
	if override.AdditionalTaxes != nil {
		merged.AdditionalTaxes = *override.AdditionalTaxes
	}
	if override.TotalTaxes != nil {
		merged.TotalTaxes = *override.TotalTaxes
	}
	if override.GrandTotal != nil {
		merged.GrandTotal = *override.GrandTotal
	}
	if override.PayableAmount != nil {
		merged.PayableAmount = *override.PayableAmount
	}

	issues := make([]ValidationIssue, 0)
	check := func(field string, actual, expected float64) {
		if !isFinite(actual) || !isFinite(expected) || math.Abs(actual-expected) > 1e-6 {
			issues = append(issues, ValidationIssue{
				Path:    "totals." + field,
				Message: fmt.Sprintf("%s tutarsız: verilen %s, hesaplanan %s.", field, formatJSFloat(actual), formatJSFloat(expected)),
			})
		}
	}
	check("taxBase", merged.TaxBase, merged.LineTotal-merged.TotalDiscount)
	check("totalTaxes", merged.TotalTaxes, merged.CalculatedVAT+merged.AdditionalTaxes)
	check("grandTotal", merged.GrandTotal, merged.TaxBase+merged.TotalTaxes)
	check("payableAmount", merged.PayableAmount, merged.GrandTotal)

	if len(issues) > 0 {
		return InvoiceTotals{}, newValidationError(
			"Verilen toplamlar kendi içinde tutarsız. Alanları düzeltin veya totals alanını hiç vermeyin.",
			issues,
		)
	}
	return merged, nil
}

// PortalPayload, faturayı portalın beklediği Türkçe anahtarlı yüke çevirir.
// Doğrulama başarısızsa ağa çıkılmadan ValidationError döner.
func (i *Invoice) PortalPayload() (map[string]any, error) {
	if err := i.Validate(); err != nil {
		return nil, err
	}
	date, err := FormatPortalDate(i.Date)
	if err != nil {
		return nil, err
	}
	clock, err := FormatPortalTime(i.Time)
	if err != nil {
		return nil, err
	}
	lines, computed, err := computeInvoiceTotals(i.LineItems)
	if err != nil {
		return nil, err
	}
	totals, err := MergeAndVerifyTotals(computed, i.Totals)
	if err != nil {
		return nil, err
	}

	currency := i.Currency
	if currency == "" {
		currency = "TRY"
	}
	currencyRate := "0"
	if i.CurrencyRate != nil {
		currencyRate = formatJSFloat(*i.CurrencyRate)
	}
	invoiceType := i.InvoiceType
	if invoiceType == "" {
		invoiceType = "SATIS"
	}
	country := i.Buyer.Address.Country
	if country == "" {
		country = "Türkiye"
	}

	table := make([]any, 0, len(lines))
	for _, line := range lines {
		row := map[string]any{
			"malHizmet":         line.Name,
			"miktar":            line.Quantity,
			"birim":             line.Unit,
			"birimFiyat":        mustFormatAmount(line.UnitPrice),
			"fiyat":             mustFormatAmount(line.GrossAmount),
			"iskontoOrani":      line.DiscountRate,
			"iskontoTutari":     mustFormatAmount(line.DiscountAmount),
			"iskontoNedeni":     line.DiscountReason,
			"malHizmetTutari":   mustFormatAmount(line.NetAmount),
			"kdvOrani":          line.VATRate,
			"kdvTutari":         mustFormatAmount(line.VATAmount),
			"vergiOrani":        line.AdditionalTaxRate,
			"vergininKdvTutari": mustFormatAmount(line.AdditionalTaxAmount),
			"ozelMatrahTutari":  "0.00",
		}
		table = append(table, row)
	}

	special := SpecialBase{}
	if i.SpecialBase != nil {
		special = *i.SpecialBase
	}
	taxType := special.TaxType
	if taxType == "" {
		taxType = " "
	}

	not := i.Note
	orderNumber := i.OrderNumber
	orderDate := ""
	if i.OrderDate != "" {
		orderDate, err = FormatPortalDate(i.OrderDate)
		if err != nil {
			return nil, err
		}
	}
	waybillNumber := i.WaybillNumber
	waybillDate := ""
	if i.WaybillDate != "" {
		waybillDate, err = FormatPortalDate(i.WaybillDate)
		if err != nil {
			return nil, err
		}
	}

	receiptNumber, receiptDate, receiptTime, receiptType, zReport, cashRegister := "", "", " ", " ", "", ""
	if i.Receipt != nil {
		receiptNumber = i.Receipt.Number
		receiptTime = i.Receipt.Time
		if receiptTime == "" {
			receiptTime = " "
		}
		receiptType = i.Receipt.Type
		if receiptType == "" {
			receiptType = " "
		}
		zReport = i.Receipt.ZReportNumber
		cashRegister = i.Receipt.CashRegisterSerialNumber
		if i.Receipt.Date != "" {
			receiptDate, err = FormatPortalDate(i.Receipt.Date)
			if err != nil {
				return nil, err
			}
		}
	}

	return map[string]any{
		"belgeNumarasi": i.DocumentNumber,
		"faturaTarihi":  date,
		"saat":          clock,
		"paraBirimi":    currency,
		"dovzTLkur":     currencyRate,
		"faturaTipi":    invoiceType,
		"hangiTip":      "5000/30000",

		"vknTckn":      i.Buyer.TaxOrIdentityNumber,
		"aliciUnvan":   i.Buyer.Title,
		"aliciAdi":     i.Buyer.FirstName,
		"aliciSoyadi":  i.Buyer.LastName,
		"vergiDairesi": i.Buyer.TaxOffice,

		"ulke":             country,
		"sehir":            i.Buyer.Address.City,
		"mahalleSemtIlce":  i.Buyer.Address.District,
		"bulvarcaddesokak": i.Buyer.Address.Street,
		"binaAdi":          i.Buyer.Address.BuildingName,
		"binaNo":           i.Buyer.Address.BuildingNumber,
		"kapiNo":           i.Buyer.Address.DoorNumber,
		"kasabaKoy":        i.Buyer.Address.Town,
		"postaKodu":        i.Buyer.Address.PostalCode,

		"tel":       i.Buyer.Contact.Phone,
		"fax":       i.Buyer.Contact.Fax,
		"eposta":    i.Buyer.Contact.Email,
		"websitesi": i.Buyer.Contact.Website,

		"iadeTable":             []any{},
		"ozelMatrahTutari":      mustFormatAmount(special.Amount),
		"ozelMatrahOrani":       special.Rate,
		"ozelMatrahVergiTutari": mustFormatAmount(special.TaxAmount),
		"vergiCesidi":           taxType,

		"malHizmetTable": table,

		"tip":                      "İskonto",
		"matrah":                   mustFormatAmount(totals.TaxBase),
		"malhizmetToplamTutari":    mustFormatAmount(totals.LineTotal),
		"toplamIskonto":            mustFormatAmount(totals.TotalDiscount),
		"hesaplanankdv":            mustFormatAmount(totals.CalculatedVAT),
		"vergilerToplami":          mustFormatAmount(totals.TotalTaxes),
		"vergilerDahilToplamTutar": mustFormatAmount(totals.GrandTotal),
		"odenecekTutar":            mustFormatAmount(totals.PayableAmount),

		"not":              not,
		"siparisNumarasi":  orderNumber,
		"siparisTarihi":    orderDate,
		"irsaliyeNumarasi": waybillNumber,
		"irsaliyeTarihi":   waybillDate,
		"fisNo":            receiptNumber,
		"fisTarihi":        receiptDate,
		"fisSaati":         receiptTime,
		"fisTipi":          receiptType,
		"zRaporNo":         zReport,
		"okcSeriNo":        cashRegister,
	}, nil
}

func mustFormatAmount(value float64) string {
	minor, _ := ToMinor(value)
	return FormatMinor(minor)
}

// ToInvoiceDetail, portalın ham fatura detay yanıtını InvoiceDetail'e çevirir.
// Okuma yolu doğrulama yapmaz ve hata üretmez; bozuk alanlar güvenli
// varsayılanlara düşer.
func ToInvoiceDetail(raw map[string]any, ettn string) InvoiceDetail {
	if raw == nil {
		raw = map[string]any{}
	}
	table := asRawSlice(raw["malHizmetTable"])
	lineItems := make([]ComputedInvoiceItem, 0, len(table))
	for _, entry := range table {
		row := asRawMap(entry)
		item := InvoiceItem{
			Name:              strField(row, "malHizmet", ""),
			Quantity:          numField(row, "miktar", 1),
			Unit:              strField(row, "birim", "C62"),
			UnitPrice:         numField(row, "birimFiyat", 0),
			DiscountRate:      numField(row, "iskontoOrani", 0),
			DiscountReason:    strField(row, "iskontoNedeni", ""),
			VATRate:           numField(row, "kdvOrani", 0),
			AdditionalTaxRate: numField(row, "vergiOrani", 0),
		}
		lineItems = append(lineItems, computeLineItemForRead(item))
	}
	computed := sumInvoiceTotals(lineItems)
	totals := portalInvoiceTotals(raw, computed)

	country := strField(raw, "ulke", "Türkiye")
	buyer := Buyer{
		TaxOrIdentityNumber: strField(raw, "vknTckn", ""),
		Title:               strField(raw, "aliciUnvan", ""),
		FirstName:           strField(raw, "aliciAdi", ""),
		LastName:            strField(raw, "aliciSoyadi", ""),
		TaxOffice:           strField(raw, "vergiDairesi", ""),
		Address: Address{
			Country:        country,
			City:           strField(raw, "sehir", ""),
			District:       strField(raw, "mahalleSemtIlce", ""),
			Street:         strField(raw, "bulvarcaddesokak", ""),
			BuildingName:   strField(raw, "binaAdi", ""),
			BuildingNumber: strField(raw, "binaNo", ""),
			DoorNumber:     strField(raw, "kapiNo", ""),
			Town:           strField(raw, "kasabaKoy", ""),
			PostalCode:     strField(raw, "postaKodu", ""),
		},
		Contact: Contact{
			Phone:   strField(raw, "tel", ""),
			Fax:     strField(raw, "fax", ""),
			Email:   strField(raw, "eposta", ""),
			Website: strField(raw, "websitesi", ""),
		},
	}

	return InvoiceDetail{
		Ettn:           ettn,
		DocumentNumber: strField(raw, "belgeNumarasi", ""),
		Date:           normalizeSummaryDateRaw(raw, "faturaTarihi"),
		Time:           strField(raw, "saat", time.Now().Format("15:04:05")),
		Currency:       strField(raw, "paraBirimi", "TRY"),
		CurrencyRate:   numField(raw, "dovzTLkur", 0),
		InvoiceType:    strField(raw, "faturaTipi", "SATIS"),
		Buyer:          buyer,
		LineItems:      lineItems,
		Totals:         totals,
		Note:           strField(raw, "not", ""),
		Raw:            raw,
	}
}

func portalInvoiceTotals(raw map[string]any, computed InvoiceTotals) InvoiceTotals {
	pick := func(key string, fallback float64) float64 {
		value, ok := raw[key]
		if !ok {
			return fallback
		}
		return numValue(value, fallback)
	}
	return InvoiceTotals{
		LineTotal:       pick("malhizmetToplamTutari", computed.LineTotal),
		TotalDiscount:   pick("toplamIskonto", computed.TotalDiscount),
		TaxBase:         pick("matrah", computed.TaxBase),
		CalculatedVAT:   pick("hesaplanankdv", computed.CalculatedVAT),
		AdditionalTaxes: computed.AdditionalTaxes,
		TotalTaxes:      pick("vergilerToplami", computed.TotalTaxes),
		GrandTotal:      pick("vergilerDahilToplamTutar", computed.GrandTotal),
		PayableAmount:   pick("odenecekTutar", computed.PayableAmount),
	}
}

// DecodeInvoiceDetail, ham JSON yanıtını InvoiceDetail'e çözer.
func DecodeInvoiceDetail(data []byte, ettn string) (InvoiceDetail, error) {
	raw, err := decodeRawObject(data)
	if err != nil {
		return InvoiceDetail{}, err
	}
	return ToInvoiceDetail(raw, ettn), nil
}
