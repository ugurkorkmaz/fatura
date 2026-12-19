package entity_test

import (
	"fmt"

	"github.com/ugurkorkmaz/fatura/entity"
)

func ExampleInvoiceDetail_ToInvoice() {
	detail := entity.ToInvoiceDetail(map[string]any{
		"belgeNumarasi": "GIB2026000005813",
		"faturaTarihi":  "05/09/2026",
		"saat":          "14:35:00",
		"vknTckn":       "11111111111",
		"aliciUnvan":    "EXAMPLE INC.",
		"malHizmetTable": []any{map[string]any{
			"malHizmet": "Consulting", "miktar": 1, "birim": "C62",
			"birimFiyat": "100.00", "kdvOrani": 20,
		}},
	}, "b1537ec7-020d-47e2-9bb7-8e2b72c441ad")

	invoice := detail.ToInvoice()
	invoice.Note = "Updated note"
	fmt.Println(invoice.Ettn, invoice.DocumentNumber, invoice.LineItems[0].Name, invoice.Note)
	// Output: b1537ec7-020d-47e2-9bb7-8e2b72c441ad GIB2026000005813 Consulting Updated note
}
