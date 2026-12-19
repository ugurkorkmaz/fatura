package entity

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

func TestInvoicePayloadGoldenFixtures(t *testing.T) {
	buyer := Buyer{TaxOrIdentityNumber: "11111111111", Title: "ÖRNEK A.Ş.", Address: Address{City: "İstanbul"}}

	tevkifat := &Invoice{
		Date: "05/09/2026", Time: "14:35:00", InvoiceType: "TEVKIFAT", Buyer: buyer,
		LineItems: []InvoiceItem{
			{Name: "Bakım onarım", Quantity: 1, Unit: "C62", UnitPrice: 10000, VATRate: 20, WithholdingCode: 613},
			{Name: "Malzeme", Quantity: 2, Unit: "C62", UnitPrice: 500, VATRate: 20, Taxes: []InvoiceTax{{Type: tax.OTV1Liste, Rate: 10}}},
		},
		Note: "golden TEVKIFAT",
	}
	iade := &Invoice{
		Date: "05/09/2026", Time: "14:35:00", InvoiceType: "IADE", Buyer: buyer,
		LineItems:   []InvoiceItem{{Name: "İade kalemi", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20}},
		ReturnItems: []InvoiceReturnItem{{FaturaNo: "GIB2026000001416", DuzenlenmeTarihi: "31/12/2026"}},
		Note:        "golden IADE",
	}

	for _, tc := range []struct {
		name    string
		invoice *Invoice
		path    string
	}{
		{"tevkifat", tevkifat, "../testdata/invoice_tevkifat_payload.json"},
		{"iade", iade, "../testdata/invoice_iade_payload.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectedData, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			var expected any
			if err := json.Unmarshal(expectedData, &expected); err != nil {
				t.Fatal(err)
			}
			payload, err := tc.invoice.PortalPayload()
			if err != nil {
				t.Fatalf("PortalPayload: %v", err)
			}
			actualData, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			var actual any
			if err := json.Unmarshal(actualData, &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("payload differs from %s\nactual:   %s\nexpected: %s", tc.path, actualData, expectedData)
			}
		})
	}
}
