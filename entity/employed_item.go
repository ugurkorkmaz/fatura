package entity

import (
	"fmt"
	"strings"
)

// SelfEmployedItem, serbest meslek makbuzunun bir kalemidir. Türetilmiş
// tutarlar oranlardan hesaplanır; KDV matrahı brüt ücrettir, net ücret değil.
type SelfEmployedItem struct {
	Description        string
	GrossFee           float64
	VATRate            float64
	WithholdingRate    float64
	VATWithholdingRate float64
}

// ComputedSelfEmployedItem, bir SMM kaleminin hesaplanmış tutarlarını taşır.
type ComputedSelfEmployedItem struct {
	SelfEmployedItem
	WithholdingAmount    float64
	NetFee               float64
	VATAmount            float64
	VATWithholdingAmount float64
	CollectedVAT         float64
	NetReceived          float64
}

// SelfEmployedReceiptTotals, SMM belge düzeyindeki yedi toplamı taşır.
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
		return ComputedSelfEmployedItem{}, singleIssueError("Serbest meslek makbuzu doğrulama başarısız", path, message)
	}

	if strings.TrimSpace(item.Description) == "" {
		return fail(at("description"), "Ücretin ne için alındığı boş olamaz.")
	}
	if !isFinite(item.GrossFee) || item.GrossFee < 0 {
		return fail(at("grossFee"), "Brüt ücret negatif olmayan bir sayı olmalı.")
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
			return fail(at(rate.field), "Oran 0 ile 100 arasında bir yüzde olmalı.")
		}
	}

	grossMinor, err := ToMinor(item.GrossFee)
	if err != nil {
		return fail(at("grossFee"), "Brüt ücret negatif olmayan bir sayı olmalı.")
	}
	withholdingMinor, err := ApplyPercent(grossMinor, item.WithholdingRate)
	if err != nil {
		return fail(at("withholdingRate"), "Oran 0 ile 100 arasında bir yüzde olmalı.")
	}
	netFeeMinor := grossMinor - withholdingMinor
	vatMinor, err := ApplyPercent(grossMinor, item.VATRate)
	if err != nil {
		return fail(at("vatRate"), "Oran 0 ile 100 arasında bir yüzde olmalı.")
	}
	vatWithholdingMinor, err := ApplyPercent(vatMinor, item.VATWithholdingRate)
	if err != nil {
		return fail(at("vatWithholdingRate"), "Oran 0 ile 100 arasında bir yüzde olmalı.")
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

// ComputeSelfEmployedItem, tek bir SMM kalemini doğrulayıp hesaplar.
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

// ComputeSelfEmployedReceiptTotals, kalemleri doğrulayıp yedi belge
// toplamını kuruş üzerinden hesaplar.
func ComputeSelfEmployedReceiptTotals(items []SelfEmployedItem) ([]ComputedSelfEmployedItem, SelfEmployedReceiptTotals, error) {
	if len(items) == 0 {
		return nil, SelfEmployedReceiptTotals{}, singleIssueError(
			"Serbest meslek makbuzu doğrulama başarısız",
			"lineItems",
			"Makbuz en az bir kalem içermeli.",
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
