// Command update updates an existing draft invoice in place using its ETTN
// and document number. Run it against the test or production portal:
//
//	FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
//	  go run ./examples/update -ettn <ettn> -number GIB2026000005813 -note "New note"
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura"
	"github.com/ugurkorkmaz/fatura/entity"
)

func main() {
	ettn := flag.String("ettn", "", "ETTN of the existing draft")
	number := flag.String("number", "", "document number of the existing draft")
	note := flag.String("note", "Updated from examples/update", "new invoice note")
	flag.Parse()

	user, pass := os.Getenv("FATURA_USER"), os.Getenv("FATURA_PASS")
	if user == "" || pass == "" {
		log.Fatal("set FATURA_USER and FATURA_PASS environment variables")
	}
	if strings.TrimSpace(*ettn) == "" || strings.TrimSpace(*number) == "" {
		log.Fatal("pass both -ettn and -number for the draft to update")
	}

	var client *fatura.Client
	if os.Getenv("FATURA_ENV") == "test" {
		client = fatura.NewTestClient(fatura.WithTimeout(45 * time.Second))
	} else {
		client = fatura.NewClient(fatura.WithTimeout(45 * time.Second))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.Login(ctx, user, pass); err != nil {
		log.Fatalf("login: %v", err)
	}
	defer func() { _ = client.Logout(context.Background()) }()

	invoice := &entity.Invoice{
		Ettn:           strings.TrimSpace(*ettn),
		DocumentNumber: strings.TrimSpace(*number),
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               "Example Buyer",
			Address:             entity.Address{City: "İstanbul"},
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Consulting", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		Note: *note,
	}
	if err := client.UpdateInvoice(ctx, invoice); err != nil {
		log.Fatalf("update invoice: %v", err)
	}
	fmt.Printf("Draft %s (%s) updated\n", invoice.Ettn, invoice.DocumentNumber)
}
