package entity

// InvoiceReturnItem is a return line on an invoice.
type InvoiceReturnItem struct {
	FaturaNo         string `json:"faturaNo"`
	DuzenlenmeTarihi string `json:"duzenlenmeTarihi"`
}
