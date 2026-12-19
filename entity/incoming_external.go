package entity

// IncomingExternalDocument is a row from the "Documents issued to me outside
// the portal" (integrator) list. In this list the current user is always the
// buyer, so the row carries the seller's identity and the integrator's invoice
// number separately from the portal document number.
type IncomingExternalDocument struct {
	Ettn                      string
	DocumentNumber            string
	InvoiceNumber             string
	SellerTaxOrIdentityNumber string
	SellerName                string
	Date                      string
	DocumentType              string
	ApprovalStatus            string
}

// ToIncomingExternalDocument maps a raw portal row into
// IncomingExternalDocument with safe defaults.
func ToIncomingExternalDocument(raw map[string]any) IncomingExternalDocument {
	if raw == nil {
		raw = map[string]any{}
	}
	return IncomingExternalDocument{
		Ettn:                      strField(raw, "ettn", ""),
		DocumentNumber:            strField(raw, "belgeNumarasi", ""),
		InvoiceNumber:             strField(raw, "faturaNo", ""),
		SellerTaxOrIdentityNumber: strField(raw, "saticiVknTckn", ""),
		SellerName:                strField(raw, "saticiUnvanAdSoyad", ""),
		Date:                      normalizeSummaryDateRaw(raw, "belgeTarihi"),
		DocumentType:              strField(raw, "belgeTuru", "FATURA"),
		ApprovalStatus:            strField(raw, "onayDurumu", "Onaylanmadı"),
	}
}
