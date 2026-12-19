package entity

import (
	"fmt"
	"strings"
)

// SelfEmployedPayer, serbest meslek makbuzunun düzenlendiği tarafı temsil
// eder. Tüzel kişi (ünvan) veya gerçek kişi (ad/soyad) olabilir.
type SelfEmployedPayer struct {
	TaxOrIdentityNumber string
	Title               string
	FirstName           string
	LastName            string
	TaxOffice           string
	Address             Address
}

// SelfEmployedReceipt, EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR
// komutuna gönderilecek serbest meslek makbuzu girdisidir.
type SelfEmployedReceipt struct {
	DocumentNumber string
	Date           string
	Time           string
	Currency       string
	CurrencyRate   *float64
	Payer          SelfEmployedPayer
	Description    string
	ForVATAccrual  bool
	LineItems      []SelfEmployedItem
}

// SelfEmployedReceiptDetail, EARSIV_PORTAL_SERBEST_MESLEK_GETIR yanıtından
// okunan makbuz detayıdır. Kalem tutarları oranlardan yeniden hesaplanır;
// belge toplamları portalın kendi kaydından okunur.
type SelfEmployedReceiptDetail struct {
	Ettn           string
	DocumentNumber string
	Date           string
	Time           string
	Currency       string
	CurrencyRate   float64
	Payer          SelfEmployedPayer
	Description    string
	ForVATAccrual  bool
	LineItems      []ComputedSelfEmployedItem
	Totals         SelfEmployedReceiptTotals
	Raw            map[string]any
}

// Validate, serbest meslek makbuzunu portala göndermeden önce doğrular ve tüm
// sorunları tek hatada toplar.
func (s *SelfEmployedReceipt) Validate() error {
	if s == nil {
		return singleIssueError("Serbest meslek makbuzu doğrulama başarısız", "", "Makbuz boş olamaz.")
	}
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if !IsValidTaxOrIdentityNumber(s.Payer.TaxOrIdentityNumber) {
		add("payer.taxOrIdentityNumber", "VKN 10 haneli, TCKN 11 haneli ve yalnızca rakamlardan oluşmalı.")
	}
	hasTitle := strings.TrimSpace(s.Payer.Title) != ""
	hasName := strings.TrimSpace(s.Payer.FirstName) != "" || strings.TrimSpace(s.Payer.LastName) != ""
	if !hasTitle && !hasName {
		add("payer", "Makbuzun düzenlendiği taraf için ya ünvan ya da ad/soyad verilmeli.")
	}
	if len(s.LineItems) == 0 {
		add("lineItems", "Makbuz en az bir kalem içermeli.")
	}
	for index, item := range s.LineItems {
		at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
		if strings.TrimSpace(item.Description) == "" {
			add(at("description"), "Ücretin ne için alındığı boş olamaz.")
		}
		if !isFinite(item.GrossFee) || item.GrossFee < 0 {
			add(at("grossFee"), "Brüt ücret negatif olmayan bir sayı olmalı.")
		}
		rates := []struct {
			field string
			value float64
		}{
			{"vatRate", item.VATRate},
			{"withholdingRate", item.WithholdingRate},
			{"vatWithholdingRate", item.VATWithholdingRate},
		}
		for _, rate := range rates {
			if !isFinite(rate.value) || rate.value < 0 || rate.value > 100 {
				add(at(rate.field), "Oran 0 ile 100 arasında bir yüzde olmalı.")
			}
		}
	}

	currency := s.Currency
	if currency == "" {
		currency = "TRY"
	}
	if currency != "TRY" {
		rate := s.CurrencyRate
		if rate == nil || !isFinite(*rate) || *rate <= 0 {
			add("currencyRate", fmt.Sprintf("%s para biriminde döviz kuru zorunlu ve pozitif olmalı.", currency))
		}
	}

	if len(issues) > 0 {
		return newValidationError("Serbest meslek makbuzu doğrulama başarısız", issues)
	}
	return nil
}

// ComputeTotals, SMM kalemlerini hesaplar ve belge toplamlarını döner.
func (s *SelfEmployedReceipt) ComputeTotals() ([]ComputedSelfEmployedItem, SelfEmployedReceiptTotals, error) {
	if s == nil {
		return nil, SelfEmployedReceiptTotals{}, singleIssueError("Serbest meslek makbuzu doğrulama başarısız", "", "Makbuz boş olamaz.")
	}
	return ComputeSelfEmployedReceiptTotals(s.LineItems)
}

// PortalPayload, SMM'yi portalın beklediği Türkçe anahtarlı yüke çevirir.
// ETTN/UUID, xxx ve hesaplanmayan türetilmiş alanlar gönderilmez; ancak
// portalın hesaplamadığı netUcret/netAlinan kalem alanları gönderilir.
func (s *SelfEmployedReceipt) PortalPayload() (map[string]any, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	date, err := FormatPortalDate(s.Date)
	if err != nil {
		return nil, err
	}
	clock, err := FormatPortalTime(s.Time)
	if err != nil {
		return nil, err
	}
	lines, totals, err := ComputeSelfEmployedReceiptTotals(s.LineItems)
	if err != nil {
		return nil, err
	}

	currency := s.Currency
	if currency == "" {
		currency = "TRY"
	}
	rate := "0"
	if s.CurrencyRate != nil {
		rate = formatJSFloat(*s.CurrencyRate)
	}
	country := s.Payer.Address.Country
	if country == "" {
		country = "Türkiye"
	}

	table := make([]any, 0, len(lines))
	for _, line := range lines {
		table = append(table, map[string]any{
			"neIcinAlindigi":   line.Description,
			"brutUcret":        mustFormatAmount(line.GrossFee),
			"kdv":              line.VATRate,
			"stopaj":           line.WithholdingRate,
			"netUcret":         mustFormatAmount(line.NetFee),
			"kdvTevkifatOrani": line.VATWithholdingRate,
			"netAlinan":        mustFormatAmount(line.NetReceived),
		})
	}

	return map[string]any{
		"vknTckn":       s.Payer.TaxOrIdentityNumber,
		"belgeNumarasi": s.DocumentNumber,
		"tarih":         date,
		"saat":          clock,
		"paraBirimi":    currency,
		"kur":           rate,

		"unvan":        s.Payer.Title,
		"adi":          s.Payer.FirstName,
		"soyadi":       s.Payer.LastName,
		"vergiDairesi": s.Payer.TaxOffice,

		"bulvarCaddeSokak": s.Payer.Address.Street,
		"binaAdi":          s.Payer.Address.BuildingName,
		"binaNo":           s.Payer.Address.BuildingNumber,
		"kapiNo":           s.Payer.Address.DoorNumber,
		"kasabaKoy":        s.Payer.Address.Town,
		"mahalleSemtIlce":  s.Payer.Address.District,
		"sehir":            s.Payer.Address.City,
		"ulke":             country,
		"postaKodu":        s.Payer.Address.PostalCode,

		"aciklama":        s.Description,
		"kdvTahakkukIcin": s.ForVATAccrual,
		"serbestTable":    table,

		"brtUcret":        mustFormatAmount(totals.GrossFee),
		"gvStpjTtari":     mustFormatAmount(totals.Withholding),
		"netUcretTtr":     mustFormatAmount(totals.NetFee),
		"kdvTtri":         mustFormatAmount(totals.VAT),
		"kdvTvkftTtri":    mustFormatAmount(totals.VATWithholding),
		"thsilEdilenKdv":  mustFormatAmount(totals.CollectedVAT),
		"netAlinanToplam": mustFormatAmount(totals.NetReceived),
	}, nil
}

// ToSelfEmployedReceiptDetail, portalın ham SMM detay yanıtını
// SelfEmployedReceiptDetail'e çevirir.
func ToSelfEmployedReceiptDetail(raw map[string]any, requestedEttn string) SelfEmployedReceiptDetail {
	if raw == nil {
		raw = map[string]any{}
	}
	table := asRawSlice(raw["serbestTable"])
	lineItems := make([]ComputedSelfEmployedItem, 0, len(table))
	for _, entry := range table {
		row := asRawMap(entry)
		item := SelfEmployedItem{
			Description:        strField(row, "neIcinAlindigi", ""),
			GrossFee:           numField(row, "brutUcret", 0),
			VATRate:            numField(row, "kdv", 0),
			WithholdingRate:    numField(row, "stopaj", 0),
			VATWithholdingRate: numField(row, "kdvTevkifatOrani", 0),
		}
		lineItems = append(lineItems, computeSelfEmployedItemForRead(item))
	}

	country := strField(raw, "ulke", "Türkiye")
	payer := SelfEmployedPayer{
		TaxOrIdentityNumber: strField(raw, "vknTckn", ""),
		Title:               strField(raw, "unvan", ""),
		FirstName:           strField(raw, "adi", ""),
		LastName:            strField(raw, "soyadi", ""),
		TaxOffice:           strField(raw, "vergiDairesi", ""),
		Address: Address{
			Country:        country,
			City:           strField(raw, "sehir", ""),
			District:       strField(raw, "mahalleSemtIlce", ""),
			Street:         strField(raw, "bulvarCaddeSokak", ""),
			BuildingName:   strField(raw, "binaAdi", ""),
			BuildingNumber: strField(raw, "binaNo", ""),
			DoorNumber:     strField(raw, "kapiNo", ""),
			Town:           strField(raw, "kasabaKoy", ""),
			PostalCode:     strField(raw, "postaKodu", ""),
		},
	}
	forVATAccrual := false
	if rawBool, ok := raw["kdvTahakkukIcin"].(bool); ok && rawBool {
		forVATAccrual = true
	}

	totals := SelfEmployedReceiptTotals{
		GrossFee:       numField(raw, "brtUcret", 0),
		Withholding:    numField(raw, "gvStpjTtari", 0),
		NetFee:         numField(raw, "netUcretTtr", 0),
		VAT:            numField(raw, "kdvTtri", 0),
		VATWithholding: numField(raw, "kdvTvkftTtri", 0),
		CollectedVAT:   numField(raw, "thsilEdilenKdv", 0),
		NetReceived:    numField(raw, "netAlinanToplam", 0),
	}

	return SelfEmployedReceiptDetail{
		Ettn:           strField(raw, "ettn", requestedEttn),
		DocumentNumber: strField(raw, "belgeNumarasi", ""),
		Date:           normalizeSummaryDateRaw(raw, "tarih"),
		Time:           strField(raw, "saat", ""),
		Currency:       strField(raw, "paraBirimi", "TRY"),
		CurrencyRate:   numField(raw, "kur", 0),
		Payer:          payer,
		Description:    strField(raw, "aciklama", ""),
		ForVATAccrual:  forVATAccrual,
		LineItems:      lineItems,
		Totals:         totals,
		Raw:            raw,
	}
}

// DecodeSelfEmployedReceiptDetail, ham JSON yanıtını çözer.
func DecodeSelfEmployedReceiptDetail(data []byte, ettn string) (SelfEmployedReceiptDetail, error) {
	raw, err := decodeRawObject(data)
	if err != nil {
		return SelfEmployedReceiptDetail{}, err
	}
	return ToSelfEmployedReceiptDetail(raw, ettn), nil
}
