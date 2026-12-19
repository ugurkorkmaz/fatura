package fatura_test

import (
	"context"
	"fmt"

	"github.com/ugurkorkmaz/fatura"
	"github.com/ugurkorkmaz/fatura/entity"
)

func ExampleInvoice_PortalPayload() {
	invoice := &entity.Invoice{
		Date: "05/09/2026",
		Time: "14:35:00",
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               "EXAMPLE INC.",
		},
		LineItems: []entity.InvoiceItem{{
			Name:      "Consulting",
			Quantity:  4,
			Unit:      "HUR",
			UnitPrice: 500,
			VATRate:   20,
		}},
	}
	_, totals, err := invoice.ComputeTotals()
	if err != nil {
		panic(err)
	}
	fmt.Printf("tax base=%.2f vat=%.2f grand total=%.2f\n",
		totals.TaxBase, totals.CalculatedVAT, totals.GrandTotal)
	// Output: tax base=2000.00 vat=400.00 grand total=2400.00
}

func ExampleProducerReceipt_PortalPayload() {
	receipt := &entity.ProducerReceipt{
		Date:     "05/09/2026",
		Time:     "10:00:00",
		Producer: entity.Producer{TaxOrIdentityNumber: "11111111111", FirstName: "Ayşe"},
		LineItems: []entity.ProducerItem{{
			Name: "Wheat", Quantity: 100, Unit: "KGM", UnitPrice: 12,
			TaxRates: entity.ProducerReceiptTaxRates{IncomeTaxWithholding: 2},
		}},
	}
	_, totals, err := receipt.ComputeTotals()
	if err != nil {
		panic(err)
	}
	fmt.Printf("line total=%.2f deductions=%.2f payable=%.2f\n",
		totals.LineTotal, totals.TotalTaxes, totals.PayableAmount)
	// Output: line total=1200.00 deductions=24.00 payable=1176.00
}

func ExampleInvoice_withholding() {
	invoice := &entity.Invoice{
		InvoiceType: "TEVKIFAT",
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               "EXAMPLE INC.",
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Bakım onarım", Quantity: 1, Unit: "C62", UnitPrice: 10000,
			VATRate: 20, WithholdingCode: 613,
		}},
	}
	_, totals, err := invoice.ComputeTotals()
	if err != nil {
		panic(err)
	}
	fmt.Printf("grand total=%.2f withholdings=%.2f payable=%.2f\n",
		totals.GrandTotal, totals.Withholdings, totals.PayableAmount)
	// Output: grand total=12000.00 withholdings=1800.00 payable=10200.00
}

func ExampleFilterDocuments() {
	docs := []entity.Document{
		{
			Ettn: "etn-1", DocumentNumber: "GIB-100", BuyerName: "Mehmet Yılmaz",
			Date: "03/09/2026", DocumentType: "FATURA", ApprovalStatus: fatura.ApprovalNotApproved,
		},
		{
			Ettn: "etn-2", DocumentNumber: "GIB-200", BuyerName: "Mehmet Kaya",
			Date: "01/09/2026", DocumentType: "FATURA", ApprovalStatus: fatura.ApprovalApproved,
		},
	}
	pending := fatura.FilterDocuments(docs).
		OnlyUnsigned().
		FindRecipientName("mehmet").
		SortByDateDesc().
		Limit(10, 0)
	for _, doc := range pending.All() {
		fmt.Println(doc.DocumentNumber)
	}
	// Output: GIB-100
}

func ExampleClient_SetToken() {
	client := fatura.NewClient(fatura.WithToken("session-token"))
	_ = client.SetToken("new-session-token")
	fmt.Println(client.Token())
	// Output: new-session-token
}

func ExampleWithTokenRefresher() {
	client := fatura.NewClient(
		fatura.WithToken("initial-token"),
		fatura.WithTokenRefresher(func(ctx context.Context) (string, error) {
			// Ask your authentication service for a fresh portal token.
			return "refreshed-token", nil
		}),
	)
	fmt.Println(client.Token())
	// Output: initial-token
}

func ExampleClient_Dispatch() {
	// Exported command/page constants avoid guessing portal identifiers when
	// a raw Dispatch call is needed.
	fmt.Println(fatura.CommandInvoiceGet, fatura.PageInvoiceForm)
	// Output: EARSIV_PORTAL_FATURA_GETIR RG_BASITFATURA
}

func ExampleSelfEmployedReceipt_PortalPayload() {
	receipt := &entity.SelfEmployedReceipt{
		Date:  "05/09/2026",
		Time:  "11:00:00",
		Payer: entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "EXAMPLE INC."},
		LineItems: []entity.SelfEmployedItem{{
			Description: "Accounting", GrossFee: 10000, VATRate: 20,
			WithholdingRate: 20, VATWithholdingRate: 50,
		}},
	}
	_, totals, err := receipt.ComputeTotals()
	if err != nil {
		panic(err)
	}
	fmt.Printf("net fee=%.2f collected vat=%.2f net received=%.2f\n",
		totals.NetFee, totals.CollectedVAT, totals.NetReceived)
	// Output: net fee=8000.00 collected vat=1000.00 net received=9000.00
}
