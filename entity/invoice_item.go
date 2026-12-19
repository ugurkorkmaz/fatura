package entity

import (
	"fmt"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity/enum/invoice"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

// InvoiceTax is an additional named tax or withholding on an invoice line.
// Type is one of the portal tax codes from the tax enum (for example
// tax.Damga, tax.OTV1Liste, or tax.KDVTevkifat). Rate is a percentage between
// 0 and 100. Amount and VATAmount are optional overrides; when they are zero
// the library calculates them from the line amounts and rates.
//
// Taxes for which Type.HasVat() is true also add VAT on the tax amount at the
// line's VATRate, matching the portal's own calculation. Withholding and
// stoppage taxes (for example KDV withholding or income tax withholding) are
// subtracted from the payable amount instead of being added to the tax total.
type InvoiceTax struct {
	Type      tax.Type
	Rate      float64
	Amount    float64
	VATAmount float64
}

// ComputedInvoiceTax is an InvoiceTax with its calculated lira amounts.
type ComputedInvoiceTax struct {
	InvoiceTax
	TaxAmount    float64
	TaxVATAmount float64
}

// InvoiceItem is a goods/service line item on an invoice. Amounts are
// calculated from these fields; callers do not enter amounts separately.
type InvoiceItem struct {
	Name              string
	Quantity          float64
	Unit              string
	UnitPrice         float64
	DiscountRate      float64
	DiscountReason    string
	VATRate           float64
	AdditionalTaxRate float64

	// WithholdingCode is the portal KDV withholding code (601-627 or
	// 801-825) for a TEVKIFAT invoice. When set, the matching KDVTevkifat tax
	// is added automatically with the portal's rate for that code.
	WithholdingCode int
	// SpecialBaseReason and SpecialBaseAmount are the line-level fields for
	// an OZELMATRAH invoice. Reason is one of the codes returned by
	// invoice.OzelMatrah.Reasons().
	SpecialBaseReason int
	SpecialBaseAmount float64
	// GTIP is the 12-digit customs tariff code used on ISTISNA invoices.
	GTIP string
	// Taxes holds named taxes or withholdings for this line.
	Taxes []InvoiceTax
}

// ComputedInvoiceItem holds a line item's computed amounts at kuruş precision
// along with its input fields.
type ComputedInvoiceItem struct {
	InvoiceItem
	GrossAmount         float64
	DiscountAmount      float64
	NetAmount           float64
	VATAmount           float64
	AdditionalTaxAmount float64
	TaxVATAmount        float64
	WithholdingAmount   float64
	Taxes               []ComputedInvoiceTax
}

func invoiceItemExtendedIssues(item InvoiceItem, index int, invoiceType string) []ValidationIssue {
	at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if item.WithholdingCode != 0 {
		if invoiceType != "" && invoiceType != "TEVKIFAT" {
			add(at("withholdingCode"), "Withholding code requires invoiceType TEVKIFAT.")
		}
		if rate, _ := tax.Type(0).Codes(item.WithholdingCode); rate < 0 {
			add(at("withholdingCode"), "Withholding code must be a valid KDV withholding code (601-627 or 801-825).")
		}
	}
	if item.SpecialBaseReason != 0 {
		if invoiceType != "" && invoiceType != "OZELMATRAH" {
			add(at("specialBaseReason"), "Special base reason requires invoiceType OZELMATRAH.")
		}
		reasons := invoice.OzelMatrah.Reasons()
		if _, ok := reasons[item.SpecialBaseReason]; !ok {
			add(at("specialBaseReason"), "Special base reason must be a valid OZELMATRAH reason code (801-812).")
		}
		if !isFinite(item.SpecialBaseAmount) || item.SpecialBaseAmount <= 0 {
			add(at("specialBaseAmount"), "Special base amount must be positive when a special base reason is set.")
		}
	} else if !isFinite(item.SpecialBaseAmount) || item.SpecialBaseAmount < 0 {
		add(at("specialBaseAmount"), "Special base amount cannot be negative.")
	}
	if item.GTIP != "" && !isGTIP(item.GTIP) {
		add(at("gtip"), "GTIP must be exactly 12 digits.")
	}
	seenTaxTypes := make(map[tax.Type]int, len(item.Taxes))
	for taxIndex, entry := range item.Taxes {
		prefix := at(fmt.Sprintf("taxes.%d", taxIndex))
		if entry.Type.String() == "" {
			add(prefix+".type", "Tax type must be a known portal tax code.")
		} else if first, duplicate := seenTaxTypes[entry.Type]; duplicate {
			add(prefix+".type", fmt.Sprintf("Duplicate tax type %s; it is already defined at taxes.%d.", entry.Type.String(), first))
		} else {
			seenTaxTypes[entry.Type] = taxIndex
		}
		if !isFinite(entry.Rate) || entry.Rate < 0 || entry.Rate > 100 {
			add(prefix+".rate", "Tax rate must be a percentage between 0 and 100.")
		}
		if !isFinite(entry.Amount) || entry.Amount < 0 {
			add(prefix+".amount", "Tax amount cannot be negative.")
		}
		if !isFinite(entry.VATAmount) || entry.VATAmount < 0 {
			add(prefix+".vatAmount", "Tax VAT amount cannot be negative.")
		}
		if entry.Type == tax.KDVTevkifat && invoiceType != "" && invoiceType != "TEVKIFAT" {
			add(prefix+".type", "KDV withholding tax requires invoiceType TEVKIFAT.")
		}
	}
	return issues
}

func isGTIP(value string) bool {
	if len(value) != 12 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func computeInvoiceTaxes(item InvoiceItem, index int, invoiceType string, netMinor, baseVATMinor int64) ([]ComputedInvoiceTax, int64, int64, int64, error) {
	at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
	fail := func(path, message string) ([]ComputedInvoiceTax, int64, int64, int64, error) {
		return nil, 0, 0, 0, singleIssueError("Invoice validation failed", at(path), message)
	}

	effective := make([]InvoiceTax, 0, len(item.Taxes)+1)
	effective = append(effective, item.Taxes...)
	if item.WithholdingCode != 0 {
		if invoiceType != "" && invoiceType != "TEVKIFAT" {
			return fail("withholdingCode", "Withholding code requires invoiceType TEVKIFAT.")
		}
		rate, _ := tax.Type(0).Codes(item.WithholdingCode)
		if rate < 0 {
			return fail("withholdingCode", "Withholding code must be a valid KDV withholding code (601-627 or 801-825).")
		}
		hasKDVWithholding := false
		for _, entry := range effective {
			if entry.Type == tax.KDVTevkifat {
				hasKDVWithholding = true
				break
			}
		}
		if !hasKDVWithholding {
			effective = append(effective, InvoiceTax{Type: tax.KDVTevkifat, Rate: float64(rate)})
		}
	}

	for taxIndex, entry := range effective {
		prefix := fmt.Sprintf("taxes.%d", taxIndex)
		if entry.Type.String() == "" {
			return fail(prefix+".type", "Tax type must be a known portal tax code.")
		}
		if !isFinite(entry.Rate) || entry.Rate < 0 || entry.Rate > 100 {
			return fail(prefix+".rate", "Tax rate must be a percentage between 0 and 100.")
		}
		if !isFinite(entry.Amount) || entry.Amount < 0 {
			return fail(prefix+".amount", "Tax amount cannot be negative.")
		}
		if !isFinite(entry.VATAmount) || entry.VATAmount < 0 {
			return fail(prefix+".vatAmount", "Tax VAT amount cannot be negative.")
		}
		if entry.Type == tax.KDVTevkifat && invoiceType != "" && invoiceType != "TEVKIFAT" {
			return fail(prefix+".type", "KDV withholding tax requires invoiceType TEVKIFAT.")
		}
	}

	computed := make([]ComputedInvoiceTax, len(effective))
	taxVATMinor := int64(0)
	for i, entry := range effective {
		if entry.Type == tax.KDVTevkifat {
			continue
		}
		amountMinor := int64(0)
		if entry.Amount != 0 {
			var err error
			amountMinor, err = ToMinor(entry.Amount)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.amount", i), "Tax amount must be a finite number.")
			}
		} else {
			var err error
			amountMinor, err = ApplyPercent(netMinor, entry.Rate)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.rate", i), "Tax rate must be a percentage between 0 and 100.")
			}
			if entry.Type == tax.OTV1ListeTevkifat {
				amountMinor, err = ToMinor(FromMinor(amountMinor) * item.Quantity)
				if err != nil {
					return fail(fmt.Sprintf("taxes.%d.amount", i), "Tax amount must be a finite number.")
				}
			}
		}
		vatMinor := int64(0)
		if entry.VATAmount != 0 {
			var err error
			vatMinor, err = ToMinor(entry.VATAmount)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.vatAmount", i), "Tax VAT amount must be a finite number.")
			}
		} else if entry.Type.HasVat() {
			var err error
			vatMinor, err = ApplyPercent(amountMinor, item.VATRate)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.vatAmount", i), "Tax VAT rate must be a percentage between 0 and 100.")
			}
		}
		taxVATMinor += vatMinor
		computed[i] = ComputedInvoiceTax{
			InvoiceTax:   entry,
			TaxAmount:    FromMinor(amountMinor),
			TaxVATAmount: FromMinor(vatMinor),
		}
	}

	finalVATMinor := baseVATMinor + taxVATMinor
	for i, entry := range effective {
		if entry.Type != tax.KDVTevkifat {
			continue
		}
		amountMinor := int64(0)
		if entry.Amount != 0 {
			var err error
			amountMinor, err = ToMinor(entry.Amount)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.amount", i), "Tax amount must be a finite number.")
			}
		} else {
			var err error
			amountMinor, err = ApplyPercent(finalVATMinor, entry.Rate)
			if err != nil {
				return fail(fmt.Sprintf("taxes.%d.rate", i), "Tax rate must be a percentage between 0 and 100.")
			}
		}
		computed[i] = ComputedInvoiceTax{
			InvoiceTax:   entry,
			TaxAmount:    FromMinor(amountMinor),
			TaxVATAmount: 0,
		}
	}

	additionalNamedMinor := int64(0)
	withholdingMinor := int64(0)
	for _, entry := range computed {
		minor, _ := ToMinor(entry.TaxAmount)
		if !entry.Type.IsStoppage() {
			additionalNamedMinor += minor
		}
		if entry.Type.IsStoppage() || entry.Type.IsWithholding() {
			withholdingMinor += minor
		}
	}
	return computed, taxVATMinor, additionalNamedMinor, withholdingMinor, nil
}

func computeInvoiceLine(item InvoiceItem, index int, invoiceType string) (ComputedInvoiceItem, error) {
	at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }

	if strings.TrimSpace(item.Name) == "" {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("name"), "Item name cannot be empty.")
	}
	if strings.TrimSpace(item.Unit) == "" {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("unit"), "Unit code cannot be empty.")
	}
	if !isFinite(item.Quantity) || item.Quantity <= 0 {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("quantity"), "Quantity must be a positive number.")
	}
	if !isFinite(item.UnitPrice) || item.UnitPrice < 0 {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("unitPrice"), "Unit price cannot be negative.")
	}
	if issues := invoiceItemExtendedIssues(item, index, invoiceType); len(issues) > 0 {
		return ComputedInvoiceItem{}, newValidationError("Invoice validation failed", issues)
	}

	grossMinor, err := ToMinor(item.Quantity * item.UnitPrice)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("unitPrice"), "Unit price must be a finite number.")
	}
	discountMinor, err := ApplyPercent(grossMinor, item.DiscountRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("discountRate"), "Discount rate must be a percentage between 0 and 100.")
	}
	netMinor := grossMinor - discountMinor

	vatBaseMinor := netMinor
	if item.SpecialBaseReason != 0 {
		vatBaseMinor, err = ToMinor(item.SpecialBaseAmount)
		if err != nil {
			return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("specialBaseAmount"), "Special base amount must be a finite number.")
		}
	}
	vatMinor, err := ApplyPercent(vatBaseMinor, item.VATRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("vatRate"), "VAT rate must be a percentage between 0 and 100.")
	}
	additionalMinor, err := ApplyPercent(netMinor, item.AdditionalTaxRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("additionalTaxRate"), "Additional tax rate must be a percentage between 0 and 100.")
	}

	taxes, taxVATMinor, _, withholdingMinor, err := computeInvoiceTaxes(item, index, invoiceType, netMinor, vatMinor)
	if err != nil {
		return ComputedInvoiceItem{}, err
	}

	return ComputedInvoiceItem{
		InvoiceItem:         item,
		GrossAmount:         FromMinor(grossMinor),
		DiscountAmount:      FromMinor(discountMinor),
		NetAmount:           FromMinor(netMinor),
		VATAmount:           FromMinor(vatMinor + taxVATMinor),
		AdditionalTaxAmount: FromMinor(additionalMinor),
		TaxVATAmount:        FromMinor(taxVATMinor),
		WithholdingAmount:   FromMinor(withholdingMinor),
		Taxes:               taxes,
	}, nil
}

// ComputeLineItem validates and computes a single invoice line item.
func ComputeLineItem(item InvoiceItem) (ComputedInvoiceItem, error) {
	return computeInvoiceLine(item, 0, "")
}

func clampPercent(value float64) float64 {
	if !isFinite(value) {
		return 0
	}
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func computeLineItemForRead(item InvoiceItem) ComputedInvoiceItem {
	quantity := item.Quantity
	if !isFinite(quantity) || quantity < 0 {
		quantity = 0
	}
	unitPrice := item.UnitPrice
	if !isFinite(unitPrice) || unitPrice < 0 {
		unitPrice = 0
	}

	grossMinor, _ := ToMinor(quantity * unitPrice)
	discountMinor, _ := ApplyPercent(grossMinor, clampPercent(item.DiscountRate))
	netMinor := grossMinor - discountMinor
	vatBaseMinor := netMinor
	if item.SpecialBaseReason != 0 && isFinite(item.SpecialBaseAmount) && item.SpecialBaseAmount > 0 {
		if baseMinor, err := ToMinor(item.SpecialBaseAmount); err == nil {
			vatBaseMinor = baseMinor
		}
	}
	vatMinor, _ := ApplyPercent(vatBaseMinor, clampPercent(item.VATRate))
	additionalMinor, _ := ApplyPercent(netMinor, clampPercent(item.AdditionalTaxRate))

	// Named taxes are read from the portal row; their stored amounts are
	// authoritative. The withholding tax (KDV tevkifat) is computed from the
	// final VAT when its amount is absent, matching the write calculation.
	taxes := make([]ComputedInvoiceTax, len(item.Taxes))
	taxVATMinor := int64(0)
	withholdingMinor := int64(0)
	for index, entry := range item.Taxes {
		if entry.Type == tax.KDVTevkifat {
			continue
		}
		amountMinor := int64(0)
		if entry.Amount != 0 {
			amountMinor, _ = ToMinor(entry.Amount)
		} else {
			amountMinor, _ = ApplyPercent(netMinor, clampPercent(entry.Rate))
			if entry.Type == tax.OTV1ListeTevkifat {
				if scaled, err := ToMinor(FromMinor(amountMinor) * quantity); err == nil {
					amountMinor = scaled
				}
			}
		}
		if amountMinor < 0 {
			amountMinor = 0
		}
		vatAmountMinor := int64(0)
		if entry.VATAmount != 0 {
			vatAmountMinor, _ = ToMinor(entry.VATAmount)
		} else if entry.Type.HasVat() {
			vatAmountMinor, _ = ApplyPercent(amountMinor, clampPercent(item.VATRate))
		}
		if vatAmountMinor < 0 {
			vatAmountMinor = 0
		}
		taxVATMinor += vatAmountMinor
		taxes[index] = ComputedInvoiceTax{
			InvoiceTax:   entry,
			TaxAmount:    FromMinor(amountMinor),
			TaxVATAmount: FromMinor(vatAmountMinor),
		}
		if entry.Type.IsStoppage() || entry.Type.IsWithholding() {
			withholdingMinor += amountMinor
		}
	}
	finalVATMinor := vatMinor + taxVATMinor
	for index, entry := range item.Taxes {
		if entry.Type != tax.KDVTevkifat {
			continue
		}
		amountMinor := int64(0)
		if entry.Amount != 0 {
			amountMinor, _ = ToMinor(entry.Amount)
		} else {
			amountMinor, _ = ApplyPercent(finalVATMinor, clampPercent(entry.Rate))
		}
		if amountMinor < 0 {
			amountMinor = 0
		}
		taxes[index] = ComputedInvoiceTax{
			InvoiceTax:   entry,
			TaxAmount:    FromMinor(amountMinor),
			TaxVATAmount: 0,
		}
		withholdingMinor += amountMinor
	}
	if withholdingMinor < 0 {
		withholdingMinor = 0
	}

	return ComputedInvoiceItem{
		InvoiceItem:         item,
		GrossAmount:         FromMinor(grossMinor),
		DiscountAmount:      FromMinor(discountMinor),
		NetAmount:           FromMinor(netMinor),
		VATAmount:           FromMinor(vatMinor + taxVATMinor),
		AdditionalTaxAmount: FromMinor(additionalMinor),
		TaxVATAmount:        FromMinor(taxVATMinor),
		WithholdingAmount:   FromMinor(withholdingMinor),
		Taxes:               taxes,
	}
}

func computeInvoiceTotals(items []InvoiceItem) ([]ComputedInvoiceItem, InvoiceTotals, error) {
	return computeInvoiceTotalsForType(items, "")
}

func computeInvoiceTotalsForType(items []InvoiceItem, invoiceType string) ([]ComputedInvoiceItem, InvoiceTotals, error) {
	if len(items) == 0 {
		return nil, InvoiceTotals{}, singleIssueError("Invoice validation failed", "lineItems", "Invoice must contain at least one line item.")
	}
	lines := make([]ComputedInvoiceItem, 0, len(items))
	for index, item := range items {
		line, err := computeInvoiceLine(item, index, invoiceType)
		if err != nil {
			return nil, InvoiceTotals{}, err
		}
		lines = append(lines, line)
	}
	return lines, sumInvoiceTotals(lines), nil
}

func sumInvoiceTotals(lines []ComputedInvoiceItem) InvoiceTotals {
	lineTotalMinor := sumLineMinors(lines, func(line ComputedInvoiceItem) float64 { return line.GrossAmount })
	discountMinor := sumLineMinors(lines, func(line ComputedInvoiceItem) float64 { return line.DiscountAmount })
	taxBaseMinor := sumLineMinors(lines, func(line ComputedInvoiceItem) float64 { return line.NetAmount })
	vatMinor := sumLineMinors(lines, func(line ComputedInvoiceItem) float64 { return line.VATAmount })
	additionalMinor := sumLineMinors(lines, func(line ComputedInvoiceItem) float64 { return line.AdditionalTaxAmount })
	withholdingMinor := int64(0)
	for _, line := range lines {
		for _, entry := range line.Taxes {
			if !entry.Type.IsStoppage() {
				minor, _ := ToMinor(entry.TaxAmount)
				additionalMinor += minor
			}
		}
		minor, _ := ToMinor(line.WithholdingAmount)
		withholdingMinor += minor
	}
	totalTaxesMinor := vatMinor + additionalMinor
	grandTotalMinor := taxBaseMinor + totalTaxesMinor
	payableMinor := grandTotalMinor - withholdingMinor

	return InvoiceTotals{
		LineTotal:       FromMinor(lineTotalMinor),
		TotalDiscount:   FromMinor(discountMinor),
		TaxBase:         FromMinor(taxBaseMinor),
		CalculatedVAT:   FromMinor(vatMinor),
		AdditionalTaxes: FromMinor(additionalMinor),
		TotalTaxes:      FromMinor(totalTaxesMinor),
		GrandTotal:      FromMinor(grandTotalMinor),
		Withholdings:    FromMinor(withholdingMinor),
		PayableAmount:   FromMinor(payableMinor),
	}
}

func sumLineMinors(lines []ComputedInvoiceItem, pick func(ComputedInvoiceItem) float64) int64 {
	values := make([]int64, 0, len(lines))
	for _, line := range lines {
		minor, _ := ToMinor(pick(line))
		values = append(values, minor)
	}
	return SumMinor(values)
}
