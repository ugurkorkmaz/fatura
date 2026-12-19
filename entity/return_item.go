package entity

// InvoiceReturnItem, faturadaki iade satırıdır.
type InvoiceReturnItem struct {
	FaturaNo         string `json:"faturaNo"`
	DuzenlenmeTarihi string `json:"duzenlenmeTarihi"`
}
