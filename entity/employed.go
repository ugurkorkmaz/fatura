package entity

import (
	"fmt"
	"strings"
)

// SelfEmployedPayer represents the party for whom the self-employed receipt
// is issued. It may be a legal entity (title) or an individual (first/last
// name).
type SelfEmployedPayer struct {
	TaxOrIdentityNumber string
	Title               string
	FirstName           string
	LastName            string
	TaxOffice           string
	Address             Address
}

// SelfEmployedReceipt is the self-employed receipt input to be sent to the
// EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR command.
type SelfEmployedReceipt struct {
	// Ettn is empty for new drafts. For UpdateSelfEmployedReceipt/UpdateDraft,
	// set it to the ETTN of the existing draft together with DocumentNumber;
	// the portal updates that draft in place. It is never sent by CreateDraft.
	Ettn           string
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

// SelfEmployedReceiptDetail is the receipt detail read from the
// EARSIV_PORTAL_SERBEST_MESLEK_GETIR response. Line item amounts are
// recalculated from rates; document totals are read from the portal's own
// record.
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

// Validate validates the self-employed receipt before sending it to the
// portal and collects all issues in a single error.
func (s *SelfEmployedReceipt) Validate() error {
	if s == nil {
		return singleIssueError("Self-employed receipt validation failed", "", "Receipt cannot be nil.")
	}
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if !IsValidTaxOrIdentityNumber(s.Payer.TaxOrIdentityNumber) {
		add("payer.taxOrIdentityNumber", "VKN must be 10 digits and TCKN 11 digits, containing only digits.")
	}
	hasTitle := strings.TrimSpace(s.Payer.Title) != ""
	hasName := strings.TrimSpace(s.Payer.FirstName) != "" || strings.TrimSpace(s.Payer.LastName) != ""
	if !hasTitle && !hasName {
		add("payer", "Either a title or a first/last name must be provided for the payer of the receipt.")
	}
	if len(s.LineItems) == 0 {
		add("lineItems", "Receipt must contain at least one line item.")
	}
	for index, item := range s.LineItems {
		at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
		if strings.TrimSpace(item.Description) == "" {
			add(at("description"), "The description of what the fee is for cannot be empty.")
		}
		if !isFinite(item.GrossFee) || item.GrossFee < 0 {
			add(at("grossFee"), "Gross fee must be a non-negative number.")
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
				add(at(rate.field), "Rate must be a percentage between 0 and 100.")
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
			add("currencyRate", fmt.Sprintf("Exchange rate is required and must be positive for currency %s.", currency))
		}
	}

	if len(issues) > 0 {
		return newValidationError("Self-employed receipt validation failed", issues)
	}
	return nil
}

// ComputeTotals computes the self-employed receipt line items and returns the
// document totals.
func (s *SelfEmployedReceipt) ComputeTotals() ([]ComputedSelfEmployedItem, SelfEmployedReceiptTotals, error) {
	if s == nil {
		return nil, SelfEmployedReceiptTotals{}, singleIssueError("Self-employed receipt validation failed", "", "Receipt cannot be nil.")
	}
	return ComputeSelfEmployedReceiptTotals(s.LineItems)
}

// PortalPayload converts the self-employed receipt into the payload with
// Turkish keys expected by the portal. ETTN/UUID, xxx, and derived fields that
// are not calculated are not sent; however, the netUcret/netAlinan line fields
// that the portal does not calculate are sent.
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

// ToSelfEmployedReceiptDetail converts the portal's raw self-employed receipt
// detail response into SelfEmployedReceiptDetail.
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

// DecodeSelfEmployedReceiptDetail decodes the raw JSON response.
func DecodeSelfEmployedReceiptDetail(data []byte, ettn string) (SelfEmployedReceiptDetail, error) {
	raw, err := decodeRawObject(data)
	if err != nil {
		return SelfEmployedReceiptDetail{}, err
	}
	return ToSelfEmployedReceiptDetail(raw, ettn), nil
}
