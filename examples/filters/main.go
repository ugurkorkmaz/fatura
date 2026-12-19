// Command filters demonstrates the chainable DocumentList helpers offline.
package main

import (
	"fmt"

	"github.com/ugurkorkmaz/fatura"
	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
	docs := []entity.Document{
		{
			Ettn: "e-1", DocumentNumber: "GIB-100", BuyerName: "Mehmet Yılmaz",
			Date: "03/09/2026", DocumentType: document.Invoice.String(),
			ApprovalStatus: fatura.ApprovalNotApproved,
		},
		{
			Ettn: "e-2", DocumentNumber: "GIB-200", BuyerName: "Mehmet Kaya",
			Date: "01/09/2026", DocumentType: document.Invoice.String(),
			ApprovalStatus: fatura.ApprovalApproved,
		},
		{
			Ettn: "e-3", DocumentNumber: "GIB-300", BuyerName: "Mehmet Demir",
			Date: "02/09/2026", DocumentType: document.Invoice.String(),
			ApprovalStatus: fatura.ApprovalNotApproved,
		},
	}

	pending := fatura.FilterDocuments(docs).
		OnlyInvoices().
		OnlyUnsigned().
		FindRecipientName("mehmet").
		SortByDateDesc().
		Limit(10, 0)

	for _, doc := range pending.All() {
		fmt.Printf("%s %s %s %s\n", doc.Ettn, doc.DocumentNumber, doc.BuyerName, doc.Date)
	}
}
