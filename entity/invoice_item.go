package entity

import (
	"fmt"
	"strings"
)

// InvoiceItem, faturadaki bir mal/hizmet kalemidir. Tutarlar bu alanlardan
// hesaplanır; çağıran ayrıca tutar girmez.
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

// ComputedInvoiceItem, bir kalemin girdi alanlarıyla birlikte kuruş
// hassasiyetinde hesaplanmış tutarlarını taşır.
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
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("name"), "Kalem adı boş olamaz.")
	}
	if strings.TrimSpace(item.Unit) == "" {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("unit"), "Birim kodu boş olamaz.")
	}
	if !isFinite(item.Quantity) || item.Quantity <= 0 {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("quantity"), "Miktar pozitif bir sayı olmalı.")
	}
	if !isFinite(item.UnitPrice) || item.UnitPrice < 0 {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("unitPrice"), "Birim fiyat negatif olamaz.")
	}

	grossMinor, err := ToMinor(item.Quantity * item.UnitPrice)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("unitPrice"), "Birim fiyat sonlu bir sayı olmalı.")
	}
	discountMinor, err := ApplyPercent(grossMinor, item.DiscountRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("discountRate"), "İskonto oranı 0 ile 100 arasında bir yüzde olmalı.")
	}
	netMinor := grossMinor - discountMinor
	vatMinor, err := ApplyPercent(netMinor, item.VATRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("vatRate"), "KDV oranı 0 ile 100 arasında bir yüzde olmalı.")
	}
	additionalMinor, err := ApplyPercent(netMinor, item.AdditionalTaxRate)
	if err != nil {
		return ComputedInvoiceItem{}, singleIssueError("Fatura doğrulama başarısız", at("additionalTaxRate"), "Ek vergi oranı 0 ile 100 arasında bir yüzde olmalı.")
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

// ComputeLineItem, tek bir fatura kalemini doğrulayıp hesaplar.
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
		return nil, InvoiceTotals{}, singleIssueError("Fatura doğrulama başarısız", "lineItems", "Fatura en az bir kalem içermeli.")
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
