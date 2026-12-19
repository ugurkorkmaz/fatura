// Demonstrates the invoice creation, listing, reading, and document download flow.
//
// To run:
//
//	FATURA_USER=... FATURA_PASS=... go run ./examples/invoice
//
// Use FATURA_ENV=test for the test environment and FATURA_ENV=production
// (the default) for production. This example creates a real draft on the portal.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ugurkorkmaz/fatura"
	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
	user, pass := os.Getenv("FATURA_USER"), os.Getenv("FATURA_PASS")
	if user == "" || pass == "" {
		log.Fatal("set the FATURA_USER and FATURA_PASS environment variables")
	}

	var client *fatura.Client
	if os.Getenv("FATURA_ENV") == "test" {
		client = fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))
	} else {
		client = fatura.NewClient(fatura.WithTimeout(30 * time.Second))
	}

	ctx := context.Background()
	if err := client.Login(ctx, user, pass); err != nil {
		log.Fatalf("login: %v", err)
	}
	defer func() { _ = client.Logout(ctx) }()

	now := time.Now()
	invoice := &entity.Invoice{
		Date: now.Format("02/01/2006"),
		Time: now.Format("15:04:05"),
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			FirstName:           "Ali",
			LastName:            "Yılmaz",
			Address: entity.Address{
				City:     "İstanbul",
				District: "Maltepe",
			},
		},
		LineItems: []entity.InvoiceItem{{
			Name:      "Danışmanlık hizmeti",
			Quantity:  2,
			Unit:      "C62",
			UnitPrice: 500,
			VATRate:   20,
		}},
		Note: "Örnek fatura",
	}

	created, err := client.CreateInvoice(ctx, invoice)
	if err != nil {
		log.Fatalf("CreateInvoice: %v", err)
	}
	fmt.Printf("Draft created: ETTN=%s, document no=%s, date=%s, status=%s\n",
		created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

	detail, err := client.GetInvoice(ctx, created.Ettn)
	if err != nil {
		log.Fatalf("GetInvoice: %v", err)
	}
	fmt.Printf("Grand total: %.2f TL, payable: %.2f TL\n", detail.Totals.GrandTotal, detail.Totals.PayableAmount)

	html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
	if err != nil {
		log.Fatalf("GetDocumentHTML: %v", err)
	}
	fmt.Printf("HTML length: %d bytes\n", len(html))

	packageBytes, err := client.DownloadDocument(ctx, created.Ettn, created.ApprovalStatus, document.Invoice)
	if err != nil {
		log.Fatalf("DownloadDocument: %v", err)
	}
	fmt.Printf("Downloaded package: %d bytes (ZIP)\n", len(packageBytes))

	preview := map[string]any{"ettn": created.Ettn, "belgeNo": created.DocumentNumber}
	encoded, _ := json.MarshalIndent(preview, "", "  ")
	fmt.Println(string(encoded))
}
