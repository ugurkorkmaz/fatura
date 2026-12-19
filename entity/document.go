package entity

import "encoding/json"

// Document represents a row in the portal's list of draft or signed documents.
// The raw JSON received from the list is preserved to avoid data loss in
// delete and signing requests.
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

// UnmarshalJSON maps the portal's Turkish fields, normalizes the date to
// dd/MM/yyyy format, applies safe defaults for missing fields, and preserves
// the original JSON for delete/sign requests.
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

// RawJSON returns a copy of the document's JSON exactly as received from the
// list. It returns empty for manually created documents.
func (d Document) RawJSON() json.RawMessage {
	if len(d.raw) == 0 {
		return nil
	}
	return append(json.RawMessage(nil), d.raw...)
}
