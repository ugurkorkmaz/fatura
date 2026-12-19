// Command taxes prints offline payload and calculation summaries for a
// TEVKIFAT invoice with a named tax and a return invoice. It never touches the
// network.
package main

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

func main() {
	buyer := entity.Buyer{TaxOrIdentityNumber: "11111111111", Title: "Example Buyer"}

	invoice := &entity.Invoice{
		InvoiceType: "TEVKIFAT",
		Buyer:       buyer,
		LineItems: []entity.InvoiceItem{
			{
				Name: "Bakım onarım", Quantity: 1, Unit: "C62", UnitPrice: 10000,
				VATRate: 20, WithholdingCode: 613,
			},
			{
				Name: "Malzeme", Quantity: 2, Unit: "C62", UnitPrice: 500,
				VATRate: 20, Taxes: []entity.InvoiceTax{{Type: tax.OTV1Liste, Rate: 10}},
			},
		},
	}
	_, totals, err := invoice.ComputeTotals()
	if err != nil {
		log.Fatal(err)
	}
	payload, err := invoice.PortalPayload()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("TEVKIFAT payable=%.2f withholdings=%.2f taxType=%s\n",
		totals.PayableAmount, totals.Withholdings, payload["vergiCesidi"])

	returnInvoice := &entity.Invoice{
		InvoiceType: "IADE",
		Buyer:       buyer,
		LineItems: []entity.InvoiceItem{{
			Name: "İade kalemi", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		ReturnItems: []entity.InvoiceReturnItem{{
			FaturaNo: "GIB2026000001416", DuzenlenmeTarihi: "31/12/2026",
		}},
	}
	returnPayload, err := returnInvoice.PortalPayload()
	if err != nil {
		log.Fatal(err)
	}
	returnTable, _ := json.Marshal(returnPayload["iadeTable"])
	fmt.Printf("IADE iadeTable=%s\n", returnTable)

	specialBaseInvoice := &entity.Invoice{
		InvoiceType: "OZELMATRAH",
		Buyer:       buyer,
		LineItems: []entity.InvoiceItem{{
			Name: "Özel matrah kalemi", Quantity: 1, Unit: "C62", UnitPrice: 500,
			VATRate: 20, SpecialBaseReason: 805, SpecialBaseAmount: 1000,
		}},
	}
	_, specialTotals, err := specialBaseInvoice.ComputeTotals()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("OZELMATRAH vat=%.2f grand=%.2f\n",
		specialTotals.CalculatedVAT, specialTotals.GrandTotal)
}
