package entity

import (
	"fmt"
	"strings"
)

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
}

func computeLineItem(item InvoiceItem, index int) (ComputedInvoiceItem, error) {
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

	grossMinor, err := ToMinor(item.Quantity * item.UnitPrice)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("unitPrice"), "Unit price must be a finite number.")
	}
	discountMinor, err := ApplyPercent(grossMinor, item.DiscountRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("discountRate"), "Discount rate must be a percentage between 0 and 100.")
	}
	netMinor := grossMinor - discountMinor
	vatMinor, err := ApplyPercent(netMinor, item.VATRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("vatRate"), "VAT rate must be a percentage between 0 and 100.")
	}
	additionalMinor, err := ApplyPercent(netMinor, item.AdditionalTaxRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Invoice validation failed", at("additionalTaxRate"), "Additional tax rate must be a percentage between 0 and 100.")
	}

	return ComputedInvoiceItem{
		InvoiceItem:         item,
		GrossAmount:         FromMinor(grossMinor),
		DiscountAmount:      FromMinor(discountMinor),
		NetAmount:           FromMinor(netMinor),
		VATAmount:           FromMinor(vatMinor),
		AdditionalTaxAmount: FromMinor(additionalMinor),
	}, nil
}

// ComputeLineItem validates and computes a single invoice line item.
func ComputeLineItem(item InvoiceItem) (ComputedInvoiceItem, error) {
	return computeLineItem(item, 0)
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
	vatMinor, _ := ApplyPercent(netMinor, clampPercent(item.VATRate))
	additionalMinor, _ := ApplyPercent(netMinor, clampPercent(item.AdditionalTaxRate))

	return ComputedInvoiceItem{
		InvoiceItem:         item,
		GrossAmount:         FromMinor(grossMinor),
		DiscountAmount:      FromMinor(discountMinor),
		NetAmount:           FromMinor(netMinor),
		VATAmount:           FromMinor(vatMinor),
		AdditionalTaxAmount: FromMinor(additionalMinor),
	}
}

func computeInvoiceTotals(items []InvoiceItem) ([]ComputedInvoiceItem, InvoiceTotals, error) {
	if len(items) == 0 {
		return nil, InvoiceTotals{}, singleIssueError("Invoice validation failed", "lineItems", "Invoice must contain at least one line item.")
	}
	lines := make([]ComputedInvoiceItem, 0, len(items))
	for index, item := range items {
		line, err := computeLineItem(item, index)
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
	totalTaxesMinor := vatMinor + additionalMinor
	grandTotalMinor := taxBaseMinor + totalTaxesMinor

	return InvoiceTotals{
		LineTotal:       FromMinor(lineTotalMinor),
		TotalDiscount:   FromMinor(discountMinor),
		TaxBase:         FromMinor(taxBaseMinor),
		CalculatedVAT:   FromMinor(vatMinor),
		AdditionalTaxes: FromMinor(additionalMinor),
		TotalTaxes:      FromMinor(totalTaxesMinor),
		GrandTotal:      FromMinor(grandTotalMinor),
		PayableAmount:   FromMinor(grandTotalMinor),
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
