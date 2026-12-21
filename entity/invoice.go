package entity

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura/entity/enum"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

// ReceiptInfo holds payment recording device (cash register) receipt
// information.
type ReceiptInfo struct {
	Number                   string
	Date                     string
	Time                     string
	Type                     string
	ZReportNumber            string
	CashRegisterSerialNumber string
}

// SpecialBase holds the fields for special tax base invoices. It does not
// participate in the total calculation; it is forwarded to the portal as-is.
type SpecialBase struct {
	Amount    float64
	Rate      float64
	TaxAmount float64
	TaxType   string
}

// InvoiceTotals holds the invoice-level monetary totals. Amounts are in lira.
type InvoiceTotals struct {
	LineTotal       float64
	TotalDiscount   float64
	TaxBase         float64
	CalculatedVAT   float64
	AdditionalTaxes float64
	TotalTaxes      float64
	GrandTotal      float64
	Withholdings    float64
	PayableAmount   float64
}

// InvoiceTotalsOverride is a partial set of fields that the caller wants to
// override on the computed totals. Only the indicated fields are applied; the
// result is validated against consistency equations.
type InvoiceTotalsOverride struct {
	LineTotal       *float64
	TotalDiscount   *float64
	TaxBase         *float64
	CalculatedVAT   *float64
	AdditionalTaxes *float64
	TotalTaxes      *float64
	GrandTotal      *float64
	Withholdings    *float64
	PayableAmount   *float64
}

// Invoice is the e-Arşiv invoice input to be sent to the
// EARSIV_PORTAL_FATURA_OLUSTUR command. Amounts are in lira and are calculated
// with kuruş precision. The ETTN/UUID field is intentionally absent; the
// portal generates those fields itself.
type Invoice struct {
	// Ettn is empty for new drafts. For UpdateInvoice/UpdateDraft, set it to
	// the ETTN of the existing draft together with DocumentNumber; the portal
	// updates that draft in place. It is never sent by the creation methods.
	Ettn           string
	DocumentNumber string
	// Date is dd/MM/yyyy, dd-MM-yyyy, or yyyy-MM-dd; today if empty.
	Date string
	// Time is HH:mm:ss; current time if empty.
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
	// ReturnItems lists the original invoices returned by an IADE (return)
	// invoice.
	ReturnItems []InvoiceReturnItem
}

// InvoiceDetail is the invoice detail read from the
// EARSIV_PORTAL_FATURA_GETIR response. Basic line amounts are recalculated
// from rates, line-level withholding/tax/special-base/GTIP fields are mapped
// from the portal record, and document totals are primarily read from the
// portal's own response.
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
	ReturnItems    []InvoiceReturnItem
	Raw            map[string]any
}

// Validate validates the invoice before sending it to the portal and collects
// all issues in a single error.
func (i *Invoice) Validate() error {
	if i == nil {
		return singleIssueError("Invoice validation failed", "", "Invoice cannot be nil.")
	}
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if !IsValidTaxOrIdentityNumber(i.Buyer.TaxOrIdentityNumber) {
		add("buyer.taxOrIdentityNumber", "VKN must be 10 digits and TCKN 11 digits, containing only digits.")
	}
	hasTitle := strings.TrimSpace(i.Buyer.Title) != ""
	hasName := strings.TrimSpace(i.Buyer.FirstName) != "" || strings.TrimSpace(i.Buyer.LastName) != ""
	if !hasTitle && !hasName {
		add("buyer", "Either a title or a first/last name must be provided for the buyer.")
	}

	invoiceType := strings.ToUpper(strings.TrimSpace(i.InvoiceType))
	if invoiceType == "" {
		invoiceType = "SATIS"
	}

	if len(i.LineItems) == 0 {
		add("lineItems", "Invoice must contain at least one line item.")
	}
	hasWithholding := false
	for index, item := range i.LineItems {
		at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
		if strings.TrimSpace(item.Name) == "" {
			add(at("name"), "Item name cannot be empty.")
		}
		if strings.TrimSpace(item.Unit) == "" {
			add(at("unit"), "Unit code cannot be empty.")
		}
		if !isFinite(item.Quantity) || item.Quantity <= 0 {
			add(at("quantity"), "Quantity must be a positive number.")
		}
		if !isFinite(item.UnitPrice) || item.UnitPrice < 0 {
			add(at("unitPrice"), "Unit price cannot be negative.")
		}
		if !isFinite(item.VATRate) || item.VATRate < 0 || item.VATRate > 100 {
			add(at("vatRate"), "VAT rate must be a percentage between 0 and 100.")
		}
		if !isFinite(item.DiscountRate) || item.DiscountRate < 0 || item.DiscountRate > 100 {
			add(at("discountRate"), "Discount rate must be a percentage between 0 and 100.")
		}
		if !isFinite(item.AdditionalTaxRate) || item.AdditionalTaxRate < 0 || item.AdditionalTaxRate > 100 {
			add(at("additionalTaxRate"), "Additional tax rate must be a percentage between 0 and 100.")
		}
		if item.WithholdingCode != 0 {
			hasWithholding = true
		}
		for _, entry := range item.Taxes {
			if entry.Type == tax.KDVTevkifat {
				hasWithholding = true
			}
		}
		issues = append(issues, invoiceItemExtendedIssues(item, index, invoiceType)...)
	}
	if invoiceType == "TEVKIFAT" && !hasWithholding {
		add("lineItems", "A TEVKIFAT invoice requires at least one line with a withholding code or KDVTevkifat tax.")
	}

	for index, item := range i.ReturnItems {
		at := func(field string) string { return fmt.Sprintf("returnItems.%d.%s", index, field) }
		if strings.TrimSpace(item.FaturaNo) == "" {
			add(at("faturaNo"), "Return invoice number cannot be empty.")
		}
		if strings.TrimSpace(item.DuzenlenmeTarihi) == "" {
			add(at("date"), "Return invoice date is required.")
		} else if _, err := FormatPortalDate(item.DuzenlenmeTarihi); err != nil {
			add(at("date"), "Return invoice date is not a valid date.")
		}
	}
	if invoiceType == "IADE" && len(i.ReturnItems) == 0 {
		add("returnItems", "A return (IADE) invoice requires at least one return item.")
	}
	if invoiceType != "IADE" && len(i.ReturnItems) > 0 {
		add("returnItems", "Return items are only valid for invoiceType IADE.")
	}

	if i.SpecialBase != nil {
		special := i.SpecialBase
		if !isFinite(special.Rate) || special.Rate < 0 || special.Rate > 100 {
			add("specialBase.rate", "Special tax base rate must be a percentage between 0 and 100.")
		}
		if !isFinite(special.Amount) || special.Amount < 0 {
			add("specialBase.amount", "Special tax base amount must be a non-negative number.")
		}
		if !isFinite(special.TaxAmount) || special.TaxAmount < 0 {
			add("specialBase.taxAmount", "Special tax base amount must be a non-negative number.")
		}
	}

	currency := i.Currency
	if currency == "" {
		currency = "TRY"
	}
	if currency != "TRY" {
		rate := i.CurrencyRate
		if rate == nil || !isFinite(*rate) || *rate <= 0 {
			add("currencyRate", fmt.Sprintf("Exchange rate is required and must be positive for currency %s.", currency))
		}
	}

	if len(issues) > 0 {
		return newValidationError("Invoice validation failed", issues)
	}
	return nil
}

// ComputeTotals computes the invoice line items and returns the document
// totals.
func (i *Invoice) ComputeTotals() ([]ComputedInvoiceItem, InvoiceTotals, error) {
	if i == nil {
		return nil, InvoiceTotals{}, singleIssueError("Invoice validation failed", "", "Invoice cannot be nil.")
	}
	return computeInvoiceTotalsForType(i.LineItems, i.effectiveInvoiceType())
}

func (i *Invoice) effectiveInvoiceType() string {
	invoiceType := strings.ToUpper(strings.TrimSpace(i.InvoiceType))
	if invoiceType == "" {
		return "SATIS"
	}
	return invoiceType
}

// MergeAndVerifyTotals applies the partial totals override onto the computed
// totals and validates the consistency equations.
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
	if override.Withholdings != nil {
		merged.Withholdings = *override.Withholdings
	}
	if override.PayableAmount != nil {
		merged.PayableAmount = *override.PayableAmount
	}

	issues := make([]ValidationIssue, 0)
	check := func(field string, actual, expected float64) {
		if !isFinite(actual) || !isFinite(expected) || math.Abs(actual-expected) > 1e-6 {
			issues = append(issues, ValidationIssue{
				Path:    "totals." + field,
				Message: fmt.Sprintf("%s is inconsistent: given %s, calculated %s.", field, formatJSFloat(actual), formatJSFloat(expected)),
			})
		}
	}
	check("taxBase", merged.TaxBase, merged.LineTotal-merged.TotalDiscount)
	check("totalTaxes", merged.TotalTaxes, merged.CalculatedVAT+merged.AdditionalTaxes)
	check("grandTotal", merged.GrandTotal, merged.TaxBase+merged.TotalTaxes)
	check("payableAmount", merged.PayableAmount, merged.GrandTotal-merged.Withholdings)

	if len(issues) > 0 {
		return InvoiceTotals{}, newValidationError(
			"The provided totals are internally inconsistent. Fix the fields or omit the totals field entirely.",
			issues,
		)
	}
	return merged, nil
}

// PortalPayload converts the invoice into the payload with Turkish keys
// expected by the portal. If validation fails, it returns a ValidationError
// without making a network call.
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
	invoiceType := i.effectiveInvoiceType()
	lines, computed, err := computeInvoiceTotalsForType(i.LineItems, invoiceType)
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
	country := i.Buyer.Address.Country
	if country == "" {
		country = "Türkiye"
	}

	table := make([]any, 0, len(lines))
	hasKDVWithholding := false
	tevkifatBaseMinor := int64(0)
	tevkifatVATMinor := int64(0)
	tevkifatAmountMinor := int64(0)
	for _, line := range lines {
		ozelMatrah := "0.00"
		if line.SpecialBaseReason != 0 || line.SpecialBaseAmount != 0 {
			ozelMatrah = mustFormatAmount(line.SpecialBaseAmount)
		}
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
			"ozelMatrahTutari":  ozelMatrah,
		}
		if line.WithholdingCode != 0 {
			row["tevkifatKodu"] = strconv.Itoa(line.WithholdingCode)
		}
		if line.SpecialBaseReason != 0 {
			row["ozelMatrahNedeni"] = line.SpecialBaseReason
		}
		if line.GTIP != "" {
			row["gtip"] = line.GTIP
		}
		lineHasKDVWithholding := false
		for _, entry := range line.Taxes {
			code := entry.Type.String()
			row["V"+code+"Orani"] = entry.Rate
			row["V"+code+"Tutari"] = mustFormatAmount(entry.TaxAmount)
			if entry.Type.HasVat() {
				row["V"+code+"KdvTutari"] = mustFormatAmount(entry.TaxVATAmount)
			}
			if entry.Type == tax.KDVTevkifat {
				lineHasKDVWithholding = true
				hasKDVWithholding = true
				amountMinor, _ := ToMinor(entry.TaxAmount)
				tevkifatAmountMinor += amountMinor
			}
		}
		if lineHasKDVWithholding {
			baseMinor, _ := ToMinor(line.NetAmount)
			vatMinor, _ := ToMinor(line.VATAmount)
			tevkifatBaseMinor += baseMinor
			tevkifatVATMinor += vatMinor
		}
		table = append(table, row)
	}

	iadeTable := make([]any, 0, len(i.ReturnItems))
	for _, item := range i.ReturnItems {
		returnDate, err := FormatPortalDate(item.DuzenlenmeTarihi)
		if err != nil {
			return nil, err
		}
		iadeTable = append(iadeTable, map[string]any{
			"faturaNo":         item.FaturaNo,
			"duzenlenmeTarihi": returnDate,
		})
	}

	special := SpecialBase{}
	if i.SpecialBase != nil {
		special = *i.SpecialBase
	}
	taxType := special.TaxType
	if taxType == "" {
		if hasKDVWithholding {
			taxType = "V9015"
		} else {
			taxType = " "
		}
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

	payload := map[string]any{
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

		"iadeTable":             iadeTable,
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
	}
	if hasKDVWithholding {
		payload["tevkifataTabiIslemTutar"] = FormatMinor(tevkifatBaseMinor)
		payload["tevkifataTabiIslemKdv"] = FormatMinor(tevkifatVATMinor)
		payload["hesaplananV9015"] = FormatMinor(tevkifatAmountMinor)
	}
	return payload, nil
}

func mustFormatAmount(value float64) string {
	minor, _ := ToMinor(value)
	return FormatMinor(minor)
}

// ToInvoiceDetail converts the portal's raw invoice detail response into
// InvoiceDetail. The read path performs no validation and produces no errors;
// malformed fields fall back to safe defaults.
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
			SpecialBaseReason: int(numField(row, "ozelMatrahNedeni", 0)),
			SpecialBaseAmount: numField(row, "ozelMatrahTutari", 0),
			GTIP:              strField(row, "gtip", ""),
		}
		if code, err := strconv.Atoi(strings.TrimSpace(strField(row, "tevkifatKodu", ""))); err == nil {
			item.WithholdingCode = code
		}
		item.Taxes = readInvoiceTaxes(row)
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

	returnItems := make([]InvoiceReturnItem, 0)
	for _, entry := range asRawSlice(raw["iadeTable"]) {
		row := asRawMap(entry)
		returnItems = append(returnItems, InvoiceReturnItem{
			FaturaNo:         strField(row, "faturaNo", ""),
			DuzenlenmeTarihi: normalizeSummaryDateRaw(row, "duzenlenmeTarihi"),
		})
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
		ReturnItems:    returnItems,
		Raw:            raw,
	}
}

// ToInvoice rebuilds an invoice input from a detail read from the portal.
// Ettn and DocumentNumber are copied so the result can be reviewed and passed
// to UpdateInvoice (for a draft) without retyping the document. Totals are
// left nil so they are recalculated and validated from the line items when
// the update payload is built.
func (d InvoiceDetail) ToInvoice() *Invoice {
	lines := make([]InvoiceItem, 0, len(d.LineItems))
	for _, line := range d.LineItems {
		item := line.InvoiceItem
		if len(item.Taxes) > 0 {
			item.Taxes = append([]InvoiceTax(nil), item.Taxes...)
		}
		lines = append(lines, item)
	}
	returnItems := append([]InvoiceReturnItem(nil), d.ReturnItems...)
	var currencyRate *float64
	if d.CurrencyRate != 0 {
		rate := d.CurrencyRate
		currencyRate = &rate
	}
	raw := d.Raw
	invoice := &Invoice{
		Ettn:           d.Ettn,
		DocumentNumber: d.DocumentNumber,
		Date:           d.Date,
		Time:           d.Time,
		Currency:       d.Currency,
		CurrencyRate:   currencyRate,
		InvoiceType:    d.InvoiceType,
		Buyer:          d.Buyer,
		LineItems:      lines,
		Note:           d.Note,
		OrderNumber:    strField(raw, "siparisNumarasi", ""),
		OrderDate:      strings.TrimSpace(strField(raw, "siparisTarihi", "")),
		WaybillNumber:  strField(raw, "irsaliyeNumarasi", ""),
		WaybillDate:    strings.TrimSpace(strField(raw, "irsaliyeTarihi", "")),
		ReturnItems:    returnItems,
		Receipt:        receiptInfoFromRaw(raw),
		SpecialBase:    specialBaseFromRaw(raw),
	}
	return invoice
}

func receiptInfoFromRaw(raw map[string]any) *ReceiptInfo {
	number := strField(raw, "fisNo", "")
	date := strings.TrimSpace(strField(raw, "fisTarihi", ""))
	clock := strings.TrimSpace(strField(raw, "fisSaati", ""))
	typ := strings.TrimSpace(strField(raw, "fisTipi", ""))
	zReport := strField(raw, "zRaporNo", "")
	cashRegister := strField(raw, "okcSeriNo", "")
	if number == "" && date == "" && clock == "" && typ == "" && zReport == "" && cashRegister == "" {
		return nil
	}
	return &ReceiptInfo{
		Number:                   number,
		Date:                     date,
		Time:                     clock,
		Type:                     typ,
		ZReportNumber:            zReport,
		CashRegisterSerialNumber: cashRegister,
	}
}

func specialBaseFromRaw(raw map[string]any) *SpecialBase {
	amount := numField(raw, "ozelMatrahTutari", 0)
	rate := numField(raw, "ozelMatrahOrani", 0)
	taxAmount := numField(raw, "ozelMatrahVergiTutari", 0)
	taxType := strField(raw, "vergiCesidi", "")
	if amount == 0 && rate == 0 && taxAmount == 0 && strings.TrimSpace(taxType) == "" {
		return nil
	}
	return &SpecialBase{
		Amount:    amount,
		Rate:      rate,
		TaxAmount: taxAmount,
		TaxType:   taxType,
	}
}

func portalInvoiceTotals(raw map[string]any, computed InvoiceTotals) InvoiceTotals {
	pick := func(key string, fallback float64) float64 {
		value, ok := raw[key]
		if !ok {
			return fallback
		}
		parsed := numValue(value, fallback)
		// The test portal can return zero top-level VAT/tax totals even when
		// line items carry VAT. Treat an explicit zero as missing when the
		// line-derived fallback is non-zero so the read model stays consistent.
		if parsed == 0 && fallback != 0 {
			return fallback
		}
		return parsed
	}
	return InvoiceTotals{
		LineTotal:       pick("malhizmetToplamTutari", computed.LineTotal),
		TotalDiscount:   pick("toplamIskonto", computed.TotalDiscount),
		TaxBase:         pick("matrah", computed.TaxBase),
		CalculatedVAT:   pick("hesaplanankdv", computed.CalculatedVAT),
		AdditionalTaxes: computed.AdditionalTaxes,
		TotalTaxes:      pick("vergilerToplami", computed.TotalTaxes),
		GrandTotal:      pick("vergilerDahilToplamTutar", computed.GrandTotal),
		Withholdings:    computed.Withholdings,
		PayableAmount:   pick("odenecekTutar", computed.PayableAmount),
	}
}

// readInvoiceTaxes reads the V<code>Orani / V<code>Tutari / V<code>KdvTutari
// fields from a portal invoice detail row into InvoiceTax entries. Only tax
// types with at least one matching field are added.
func readInvoiceTaxes(row map[string]any) []InvoiceTax {
	var taxes []InvoiceTax
	for offset := 0; offset < 64; offset++ {
		taxType := tax.Type(int(enum.HeadEnumTax) + offset)
		code := taxType.String()
		if code == "" {
			break
		}
		rateRaw, hasRate := row["V"+code+"Orani"]
		amountRaw, hasAmount := row["V"+code+"Tutari"]
		vatRaw, hasVAT := row["V"+code+"KdvTutari"]
		if !hasRate && !hasAmount && !hasVAT {
			continue
		}
		entry := InvoiceTax{Type: taxType}
		if hasRate {
			entry.Rate = numValue(rateRaw, 0)
		}
		if hasAmount {
			entry.Amount = numValue(amountRaw, 0)
		}
		if hasVAT {
			entry.VATAmount = numValue(vatRaw, 0)
		}
		if entry.Rate == 0 && entry.Amount == 0 && entry.VATAmount == 0 {
			continue
		}
		taxes = append(taxes, entry)
	}
	return taxes
}

// DecodeInvoiceDetail decodes the raw JSON response into InvoiceDetail.
func DecodeInvoiceDetail(data []byte, ettn string) (InvoiceDetail, error) {
	raw, err := decodeRawObject(data)
	if err != nil {
		return InvoiceDetail{}, err
	}
	return ToInvoiceDetail(raw, ettn), nil
}
