package entity

import (
	"fmt"
	"strings"
)

// SelfEmployedItem is a line item of a self-employed receipt. Derived amounts
// are calculated from rates; the VAT base is the gross fee, not the net fee.
type SelfEmployedItem struct {
	Description        string
	GrossFee           float64
	VATRate            float64
	WithholdingRate    float64
	VATWithholdingRate float64
}

// ComputedSelfEmployedItem holds the computed amounts of a self-employed
// receipt line item.
type ComputedSelfEmployedItem struct {
	SelfEmployedItem
	WithholdingAmount    float64
	NetFee               float64
	VATAmount            float64
	VATWithholdingAmount float64
	CollectedVAT         float64
	NetReceived          float64
}

// SelfEmployedReceiptTotals holds the seven document-level totals of a
// self-employed receipt.
type SelfEmployedReceiptTotals struct {
	GrossFee       float64
	Withholding    float64
	NetFee         float64
	VAT            float64
	VATWithholding float64
	CollectedVAT   float64
	NetReceived    float64
}

func computeSelfEmployedItem(item SelfEmployedItem, index int) (ComputedSelfEmployedItem, error) {
	at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
	fail := func(path, message string) (ComputedSelfEmployedItem, error) {
		return ComputedSelfEmployedItem{}, singleIssueError("Self-employed receipt validation failed", path, message)
	}

	if strings.TrimSpace(item.Description) == "" {
		return fail(at("description"), "The description of what the fee is for cannot be empty.")
	}
	if !isFinite(item.GrossFee) || item.GrossFee < 0 {
		return fail(at("grossFee"), "Gross fee must be a non-negative number.")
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
			return fail(at(rate.field), "Rate must be a percentage between 0 and 100.")
		}
	}

	grossMinor, err := ToMinor(item.GrossFee)
	if err != nil {
		return fail(at("grossFee"), "Gross fee must be a non-negative number.")
	}
	withholdingMinor, err := ApplyPercent(grossMinor, item.WithholdingRate)
	if err != nil {
		return fail(at("withholdingRate"), "Rate must be a percentage between 0 and 100.")
	}
	netFeeMinor := grossMinor - withholdingMinor
	vatMinor, err := ApplyPercent(grossMinor, item.VATRate)
	if err != nil {
		return fail(at("vatRate"), "Rate must be a percentage between 0 and 100.")
	}
	vatWithholdingMinor, err := ApplyPercent(vatMinor, item.VATWithholdingRate)
	if err != nil {
		return fail(at("vatWithholdingRate"), "Rate must be a percentage between 0 and 100.")
	}
	collectedVatMinor := vatMinor - vatWithholdingMinor

	return ComputedSelfEmployedItem{
		SelfEmployedItem:     item,
		WithholdingAmount:    FromMinor(withholdingMinor),
		NetFee:               FromMinor(netFeeMinor),
		VATAmount:            FromMinor(vatMinor),
		VATWithholdingAmount: FromMinor(vatWithholdingMinor),
		CollectedVAT:         FromMinor(collectedVatMinor),
		NetReceived:          FromMinor(netFeeMinor + collectedVatMinor),
	}, nil
}

// ComputeSelfEmployedItem validates and computes a single self-employed
// receipt line item.
func ComputeSelfEmployedItem(item SelfEmployedItem) (ComputedSelfEmployedItem, error) {
	return computeSelfEmployedItem(item, 0)
}

func computeSelfEmployedItemForRead(item SelfEmployedItem) ComputedSelfEmployedItem {
	grossFee := item.GrossFee
	if !(grossFee >= 0) || !isFinite(grossFee) {
		grossFee = 0
	}
	vatRate := clampPercent(item.VATRate)
	withholdingRate := clampPercent(item.WithholdingRate)
	vatWithholdingRate := clampPercent(item.VATWithholdingRate)

	grossMinor := readMinor(grossFee)
	withholdingMinor, _ := ApplyPercent(grossMinor, withholdingRate)
	netFeeMinor := grossMinor - withholdingMinor
	vatMinor, _ := ApplyPercent(grossMinor, vatRate)
	vatWithholdingMinor, _ := ApplyPercent(vatMinor, vatWithholdingRate)
	collectedVatMinor := vatMinor - vatWithholdingMinor

	return ComputedSelfEmployedItem{
		SelfEmployedItem:     item,
		WithholdingAmount:    FromMinor(withholdingMinor),
		NetFee:               FromMinor(netFeeMinor),
		VATAmount:            FromMinor(vatMinor),
		VATWithholdingAmount: FromMinor(vatWithholdingMinor),
		CollectedVAT:         FromMinor(collectedVatMinor),
		NetReceived:          FromMinor(netFeeMinor + collectedVatMinor),
	}
}

// ComputeSelfEmployedReceiptTotals validates the line items and computes the
// seven document totals in kuruş.
func ComputeSelfEmployedReceiptTotals(items []SelfEmployedItem) ([]ComputedSelfEmployedItem, SelfEmployedReceiptTotals, error) {
	if len(items) == 0 {
		return nil, SelfEmployedReceiptTotals{}, singleIssueError(
			"Self-employed receipt validation failed",
			"lineItems",
			"Receipt must contain at least one line item.",
		)
	}
	lines := make([]ComputedSelfEmployedItem, 0, len(items))
	for index, item := range items {
		line, err := computeSelfEmployedItem(item, index)
		if err != nil {
			return nil, SelfEmployedReceiptTotals{}, err
		}
		lines = append(lines, line)
	}
	return lines, sumSelfEmployedTotals(lines), nil
}

func sumSelfEmployedTotals(lines []ComputedSelfEmployedItem) SelfEmployedReceiptTotals {
	sum := func(pick func(ComputedSelfEmployedItem) float64) int64 {
		values := make([]int64, 0, len(lines))
		for _, line := range lines {
			minor, _ := ToMinor(pick(line))
			values = append(values, minor)
		}
		return SumMinor(values)
	}
	return SelfEmployedReceiptTotals{
		GrossFee:       FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.GrossFee })),
		Withholding:    FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.WithholdingAmount })),
		NetFee:         FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.NetFee })),
		VAT:            FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.VATAmount })),
		VATWithholding: FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.VATWithholdingAmount })),
		CollectedVAT:   FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.CollectedVAT })),
		NetReceived:    FromMinor(sum(func(line ComputedSelfEmployedItem) float64 { return line.NetReceived })),
	}
}
