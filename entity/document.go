package entity

import "encoding/json"

// Document, portalın taslak veya adıma kesilen belgeler listesindeki bir
// satırı temsil eder. Listeden gelen ham JSON, silme ve imzalama isteklerinde
// kaybın önlenmesi için saklanır.
type Document struct {
	Ettn                     string `json:"ettn"`
	DocumentNumber           string `json:"belgeNumarasi"`
	BuyerTaxOrIdentityNumber string `json:"aliciVknTckn"`
	BuyerName                string `json:"aliciUnvanAdSoyad"`
	Date                     string `json:"belgeTarihi"`
	DocumentType             string `json:"belgeTuru"`
	ApprovalStatus           string `json:"onayDurumu"`

	raw json.RawMessage
}

// UnmarshalJSON, portalın Türkçe alanlarını eşler, tarihi dd/MM/yyyy
// biçimine normalize eder, eksik alanlara güvenli varsayılanları uygular ve
// özgün JSON'u silme/imzalama istekleri için saklar.
func (d *Document) UnmarshalJSON(data []byte) error {
	raw, err := decodeRawObject(data)
	if err != nil {
		return err
	}
	*d = Document{
		Ettn:                     strField(raw, "ettn", ""),
		DocumentNumber:           strField(raw, "belgeNumarasi", ""),
		BuyerTaxOrIdentityNumber: strField(raw, "aliciVknTckn", ""),
		BuyerName:                strField(raw, "aliciUnvanAdSoyad", ""),
		Date:                     normalizeSummaryDateRaw(raw, "belgeTarihi"),
		DocumentType:             strField(raw, "belgeTuru", "FATURA"),
		ApprovalStatus:           strField(raw, "onayDurumu", "Onaylanmadı"),
		raw:                      append(json.RawMessage(nil), data...),
	}
	return nil
}

// RawJSON, belgenin listeden geldiği haliyle JSON kopyasını döner.
// Elle oluşturulmuş belgelerde boş döner.
func (d Document) RawJSON() json.RawMessage {
	if len(d.raw) == 0 {
		return nil
	}
	return append(json.RawMessage(nil), d.raw...)
}
