package entity

import (
	"fmt"
	"strings"
)

// Producer, müstahsil makbuzunda üreticiyi (portalda alici* alanları)
// temsil eder.
type Producer struct {
	TaxOrIdentityNumber string
	FirstName           string
	LastName            string
}

// ProducerReceiptTotals, müstahsil makbuzunun belge düzeyi toplamlarını
// taşır. Faturadan farklı olarak kesintiler toplama eklenmez, ödenecek
// tutardan düşülür.
type ProducerReceiptTotals struct {
	LineTotal     float64
	TaxAmounts    ProducerReceiptTaxAmounts
	TotalTaxes    float64
	GrandTotal    float64
	PayableAmount float64
}

// ProducerReceipt, EARSIV_PORTAL_MUSTAHSIL_OLUSTUR komutuna gönderilecek
// müstahsil makbuzu girdisidir. ETTN/UUID ve hesaplanan belge toplamları
// payload'da yer almaz.
type ProducerReceipt struct {
	DocumentNumber string
	Date           string
	Time           string
	Producer       Producer
	City           string
	Website        string
	Note           string
	DeliveryDate   string
	LineItems      []ProducerItem
}

// ProducerReceiptDetail, EARSIV_PORTAL_MUSTAHSIL_GETIR yanıtından okunan
// makbuz detayıdır. Tutarlar yeniden hesaplanmaz; portalın kaydı okunur.
type ProducerReceiptDetail struct {
	Ettn           string
	DocumentNumber string
	Date           string
	Time           string
	Producer       Producer
	City           string
	Website        string
	Note           string
	DeliveryDate   string
	LineItems      []ComputedProducerItem
	Totals         ProducerReceiptTotals
	Raw            map[string]any
}

// Validate, müstahsil makbuzunu portala göndermeden önce doğrular ve tüm
// sorunları tek hatada toplar.
func (p *ProducerReceipt) Validate() error {
	if p == nil {
		return singleIssueError("Müstahsil makbuzu doğrulama başarısız", "", "Makbuz boş olamaz.")
	}
	issues := make([]ValidationIssue, 0)
	add := func(path, message string) {
		issues = append(issues, ValidationIssue{Path: path, Message: message})
	}

	if !IsValidTaxOrIdentityNumber(p.Producer.TaxOrIdentityNumber) {
		add("producer.taxOrIdentityNumber", "VKN 10 haneli, TCKN 11 haneli ve yalnızca rakamlardan oluşmalı.")
	}
	hasName := strings.TrimSpace(p.Producer.FirstName) != "" || strings.TrimSpace(p.Producer.LastName) != ""
	if !hasName {
		add("producer", "Müstahsilin adı veya soyadı verilmeli.")
	}
	if len(p.LineItems) == 0 {
		add("lineItems", "Makbuz en az bir kalem içermeli.")
	}
	for index, item := range p.LineItems {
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
		for _, spec := range producerTaxSpecs {
			rate := producerRate(item.TaxRates, spec.code)
			if !isFinite(rate) || rate < 0 || rate > 100 {
				add(at("taxRates."+spec.field), "Kesinti oranı 0 ile 100 arasında bir yüzde olmalı.")
			}
		}
	}

	if len(issues) > 0 {
		return newValidationError("Müstahsil makbuzu doğrulama başarısız", issues)
	}
	return nil
}

// ComputeTotals, makbuz kalemlerini hesaplar ve belge toplamlarını döner.
func (p *ProducerReceipt) ComputeTotals() ([]ComputedProducerItem, ProducerReceiptTotals, error) {
	if p == nil {
		return nil, ProducerReceiptTotals{}, singleIssueError("Müstahsil makbuzu doğrulama başarısız", "", "Makbuz boş olamaz.")
	}
	return ComputeProducerReceiptTotals(p.LineItems)
}

// PortalPayload, makbuzu portalın beklediği Türkçe anahtarlı yüke çevirir.
func (p *ProducerReceipt) PortalPayload() (map[string]any, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	date, err := FormatPortalDate(p.Date)
	if err != nil {
		return nil, err
	}
	clock, err := FormatPortalTime(p.Time)
	if err != nil {
		return nil, err
	}
	deliveryDate := date
	if p.DeliveryDate != "" {
		deliveryDate, err = FormatPortalDate(p.DeliveryDate)
		if err != nil {
			return nil, err
		}
	}
	lines, totals, err := ComputeProducerReceiptTotals(p.LineItems)
	if err != nil {
		return nil, err
	}

	table := make([]any, 0, len(lines))
	for _, line := range lines {
		row := map[string]any{
			"malHizmet":       line.Name,
			"miktar":          line.Quantity,
			"birim":           line.Unit,
			"birimFiyat":      mustFormatAmount(line.UnitPrice),
			"malHizmetTutari": mustFormatAmount(line.Amount),
		}
		for _, spec := range producerTaxSpecs {
			row["v"+spec.code+"Orani"] = producerRate(line.TaxRates, spec.code)
			row["v"+spec.code+"Tutari"] = mustFormatAmount(producerAmount(line.TaxAmounts, spec.code))
		}
		table = append(table, row)
	}

	return map[string]any{
		"vknTckn":                  p.Producer.TaxOrIdentityNumber,
		"aliciAdi":                 p.Producer.FirstName,
		"aliciSoyadi":              p.Producer.LastName,
		"belgeNumarasi":            p.DocumentNumber,
		"tarih":                    date,
		"saat":                     clock,
		"sehir":                    p.City,
		"websitesi":                p.Website,
		"not":                      p.Note,
		"teslimTarih":              deliveryDate,
		"mustahsilTable":           table,
		"malhizmetToplamTutari":    mustFormatAmount(totals.LineTotal),
		"vergilerDahilToplamTutar": mustFormatAmount(totals.GrandTotal),
		"odenecekTutar":            mustFormatAmount(totals.PayableAmount),
	}, nil
}

// ToProducerReceiptDetail, portalın ham müstahsil makbuzu detay yanıtını
// ProducerReceiptDetail'e çevirir. Tutarlar yeniden hesaplanmaz; portalın
// kaydı okunur.
func ToProducerReceiptDetail(raw map[string]any, requestedEttn string) ProducerReceiptDetail {
	if raw == nil {
		raw = map[string]any{}
	}
	table := asRawSlice(raw["mustahsilTable"])
	lineItems := make([]ComputedProducerItem, 0, len(table))
	for _, entry := range table {
		row := asRawMap(entry)
		rates := ProducerReceiptTaxRates{}
		amounts := ProducerReceiptTaxAmounts{}
		taxMinors := make([]int64, 0, len(producerTaxSpecs))
		for _, spec := range producerTaxSpecs {
			setProducerRate(&rates, spec.code, numField(row, "v"+spec.code+"Orani", 0))
			minor := readMinor(numField(row, "v"+spec.code+"Tutari", 0))
			setProducerAmount(&amounts, spec.code, FromMinor(minor))
			taxMinors = append(taxMinors, minor)
		}
		lineItems = append(lineItems, ComputedProducerItem{
			ProducerItem: ProducerItem{
				Name:      strField(row, "malHizmet", ""),
				Quantity:  numField(row, "miktar", 0),
				Unit:      strField(row, "birim", "C62"),
				UnitPrice: numField(row, "birimFiyat", 0),
				TaxRates:  rates,
			},
			Amount:     numField(row, "malHizmetTutari", 0),
			TaxAmounts: amounts,
			TotalTaxes: FromMinor(SumMinor(taxMinors)),
		})
	}

	taxAmounts := ProducerReceiptTaxAmounts{}
	taxMinors := make([]int64, 0, len(producerTaxSpecs))
	for _, spec := range producerTaxSpecs {
		minor := readMinor(numField(raw, spec.totalField, 0))
		setProducerAmount(&taxAmounts, spec.code, FromMinor(minor))
		taxMinors = append(taxMinors, minor)
	}
	totals := ProducerReceiptTotals{
		LineTotal:     numField(raw, "malhizmetToplamTutari", 0),
		TaxAmounts:    taxAmounts,
		TotalTaxes:    FromMinor(SumMinor(taxMinors)),
		GrandTotal:    numField(raw, "vergilerDahilToplamTutar", 0),
		PayableAmount: numField(raw, "odenecekTutar", 0),
	}

	note := strField(raw, "not", "")
	note = strings.TrimSuffix(note, "\n")

	return ProducerReceiptDetail{
		Ettn:           strField(raw, "uuid", requestedEttn),
		DocumentNumber: strField(raw, "belgeNumarasi", ""),
		Date:           normalizeSummaryDateRaw(raw, "tarih"),
		Time:           strField(raw, "saat", ""),
		Producer: Producer{
			TaxOrIdentityNumber: strField(raw, "vknTckn", ""),
			FirstName:           strField(raw, "aliciAdi", ""),
			LastName:            strField(raw, "aliciSoyadi", ""),
		},
		City:         strField(raw, "sehir", ""),
		Website:      strField(raw, "websitesi", ""),
		Note:         note,
		DeliveryDate: strField(raw, "teslimTarih", ""),
		LineItems:    lineItems,
		Totals:       totals,
		Raw:          raw,
	}
}

// DecodeProducerReceiptDetail, ham JSON yanıtını ProducerReceiptDetail'e çözer.
func DecodeProducerReceiptDetail(data []byte, ettn string) (ProducerReceiptDetail, error) {
	raw, err := decodeRawObject(data)
	if err != nil {
		return ProducerReceiptDetail{}, err
	}
	return ToProducerReceiptDetail(raw, ettn), nil
}

func readMinor(value float64) int64 {
	minor, err := ToMinor(value)
	if err != nil {
		return 0
	}
	return minor
}
