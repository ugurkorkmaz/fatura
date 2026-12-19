package entity

import (
	"fmt"
	"strings"
)

// ProducerReceiptTaxRates holds the percentages of the four deductions on a
// producer receipt. Missing fields are treated as zero.
type ProducerReceiptTaxRates struct {
	IncomeTaxWithholding      float64 // 0003 — Income Tax Withholding
	PastureFund               float64 // 9040 — Pasture Fund
	StockExchangeRegistration float64 // 8001 — Stock Exchange Registration Fee
	SocialSecurityPremium     float64 // SGK_PRIM — Social Security Premium Deduction
}

// ProducerReceiptTaxAmounts holds the calculated lira amounts of the four
// deductions.
type ProducerReceiptTaxAmounts struct {
	IncomeTaxWithholding      float64
	PastureFund               float64
	StockExchangeRegistration float64
	SocialSecurityPremium     float64
}

type producerTaxSpec struct {
	code       string
	field      string
	totalField string
}

var producerTaxSpecs = []producerTaxSpec{
	{code: "0003", field: "incomeTaxWithholding", totalField: "hesaplananv0003"},
	{code: "9040", field: "pastureFund", totalField: "hesaplananv9040"},
	{code: "8001", field: "stockExchangeRegistration", totalField: "hesaplananv8001"},
	{code: "SGK_PRIM", field: "socialSecurityPremium", totalField: "hesaplananvSGK_PRIMTutari"},
}

func producerRate(rates ProducerReceiptTaxRates, code string) float64 {
	switch code {
	case "0003":
		return rates.IncomeTaxWithholding
	case "9040":
		return rates.PastureFund
	case "8001":
		return rates.StockExchangeRegistration
	case "SGK_PRIM":
		return rates.SocialSecurityPremium
	default:
		return 0
	}
}

func setProducerRate(rates *ProducerReceiptTaxRates, code string, value float64) {
	switch code {
	case "0003":
		rates.IncomeTaxWithholding = value
	case "9040":
		rates.PastureFund = value
	case "8001":
		rates.StockExchangeRegistration = value
	case "SGK_PRIM":
		rates.SocialSecurityPremium = value
	}
}

func producerAmount(amounts ProducerReceiptTaxAmounts, code string) float64 {
	switch code {
	case "0003":
		return amounts.IncomeTaxWithholding
	case "9040":
		return amounts.PastureFund
	case "8001":
		return amounts.StockExchangeRegistration
	case "SGK_PRIM":
		return amounts.SocialSecurityPremium
	default:
		return 0
	}
}

func setProducerAmount(amounts *ProducerReceiptTaxAmounts, code string, value float64) {
	switch code {
	case "0003":
		amounts.IncomeTaxWithholding = value
	case "9040":
		amounts.PastureFund = value
	case "8001":
		amounts.StockExchangeRegistration = value
	case "SGK_PRIM":
		amounts.SocialSecurityPremium = value
	}
}

// ProducerItem is a line item of a producer receipt. The line amount and the
// four deduction amounts are calculated from quantity, unit price, and rates.
type ProducerItem struct {
	Name      string
	Quantity  float64
	Unit      string
	UnitPrice float64
	TaxRates  ProducerReceiptTaxRates
}

// ComputedProducerItem holds the computed amounts of a producer line item.
type ComputedProducerItem struct {
	ProducerItem
	Amount     float64
	TaxAmounts ProducerReceiptTaxAmounts
	TotalTaxes float64
}

func computeProducerItem(item ProducerItem, index int) (ComputedProducerItem, error) {
	at := func(field string) string { return fmt.Sprintf("lineItems.%d.%s", index, field) }
	fail := func(path, message string) (ComputedProducerItem, error) {
		return ComputedProducerItem{}, singleIssueError("Producer receipt validation failed", path, message)
	}

	if strings.TrimSpace(item.Name) == "" {
		return fail(at("name"), "Item name cannot be empty.")
	}
	if strings.TrimSpace(item.Unit) == "" {
		return fail(at("unit"), "Unit code cannot be empty.")
	}
	if !isFinite(item.Quantity) || item.Quantity <= 0 {
		return fail(at("quantity"), "Quantity must be a positive number.")
	}
	if !isFinite(item.UnitPrice) || item.UnitPrice < 0 {
		return fail(at("unitPrice"), "Unit price cannot be negative.")
	}

	amountMinor, err := ToMinor(item.Quantity * item.UnitPrice)
	if err != nil {
		return fail(at("unitPrice"), "Unit price must be a finite number.")
	}
	taxAmounts := ProducerReceiptTaxAmounts{}
	taxMinors := make([]int64, 0, len(producerTaxSpecs))
	for _, spec := range producerTaxSpecs {
		rate := producerRate(item.TaxRates, spec.code)
		if !isFinite(rate) || rate < 0 || rate > 100 {
			return fail(at("taxRates."+spec.field), "Deduction rate must be a percentage between 0 and 100.")
		}
		taxMinor, err := ApplyPercent(amountMinor, rate)
		if err != nil {
			return fail(at("taxRates."+spec.field), "Deduction rate must be a percentage between 0 and 100.")
		}
		setProducerAmount(&taxAmounts, spec.code, FromMinor(taxMinor))
		taxMinors = append(taxMinors, taxMinor)
	}

	return ComputedProducerItem{
		ProducerItem: item,
		Amount:       FromMinor(amountMinor),
		TaxAmounts:   taxAmounts,
		TotalTaxes:   FromMinor(SumMinor(taxMinors)),
	}, nil
}

// ComputeProducerItem validates and computes a single producer line item.
func ComputeProducerItem(item ProducerItem) (ComputedProducerItem, error) {
	return computeProducerItem(item, 0)
}

// ComputeProducerReceiptTotals validates the line items and computes the
// document-level totals. All four deductions are rounded separately over the
// full line amount.
func ComputeProducerReceiptTotals(items []ProducerItem) ([]ComputedProducerItem, ProducerReceiptTotals, error) {
	if len(items) == 0 {
		return nil, ProducerReceiptTotals{}, singleIssueError(
			"Producer receipt validation failed",
			"lineItems",
			"Receipt must contain at least one line item.",
		)
	}
	lines := make([]ComputedProducerItem, 0, len(items))
	for index, item := range items {
		line, err := computeProducerItem(item, index)
		if err != nil {
			return nil, ProducerReceiptTotals{}, err
		}
		lines = append(lines, line)
	}
	return lines, sumProducerReceiptTotals(lines), nil
}

func sumProducerReceiptTotals(lines []ComputedProducerItem) ProducerReceiptTotals {
	lineTotalMinor := sumProducerMinors(lines, func(line ComputedProducerItem) float64 { return line.Amount })
	taxAmounts := ProducerReceiptTaxAmounts{}
	taxMinors := make([]int64, 0, len(producerTaxSpecs))
	for _, spec := range producerTaxSpecs {
		values := make([]int64, 0, len(lines))
		for _, line := range lines {
			minor, _ := ToMinor(producerAmount(line.TaxAmounts, spec.code))
			values = append(values, minor)
		}
		totalMinor := SumMinor(values)
		setProducerAmount(&taxAmounts, spec.code, FromMinor(totalMinor))
		taxMinors = append(taxMinors, totalMinor)
	}
	totalTaxesMinor := SumMinor(taxMinors)
	return ProducerReceiptTotals{
		LineTotal:     FromMinor(lineTotalMinor),
		TaxAmounts:    taxAmounts,
		TotalTaxes:    FromMinor(totalTaxesMinor),
		GrandTotal:    FromMinor(lineTotalMinor),
		PayableAmount: FromMinor(lineTotalMinor - totalTaxesMinor),
	}
}

func sumProducerMinors(lines []ComputedProducerItem, pick func(ComputedProducerItem) float64) int64 {
	values := make([]int64, 0, len(lines))
	for _, line := range lines {
		minor, _ := ToMinor(pick(line))
		values = append(values, minor)
	}
	return SumMinor(values)
}
