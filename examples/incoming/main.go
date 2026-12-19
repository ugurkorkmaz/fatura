// This example lists documents issued to the current user for the current
// month: both documents issued through the portal and documents issued through
// external integrators. It only performs read-only requests.
//
// Run it with credentials for the test or production portal:
//
//	FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/incoming
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ugurkorkmaz/fatura"
)

func main() {
	user, pass := os.Getenv("FATURA_USER"), os.Getenv("FATURA_PASS")
	if user == "" || pass == "" {
		log.Fatal("set FATURA_USER and FATURA_PASS environment variables")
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
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	incoming, err := client.ListIncomingDocuments(ctx, start, end)
	if err != nil {
		log.Fatalf("incoming documents: %v", err)
	}
	fmt.Printf("Documents issued through the portal this month: %d\n", len(incoming))
	for _, doc := range incoming {
		fmt.Printf("  ettn=%s number=%s type=%s status=%s date=%s\n",
			doc.Ettn, doc.DocumentNumber, doc.DocumentType, doc.ApprovalStatus, doc.Date)
	}

	external, err := client.ListIncomingExternal(ctx, start, end, fatura.IncomingExternalFilters{})
	if err != nil {
		log.Fatalf("incoming external documents: %v", err)
	}
	fmt.Printf("Documents issued through integrators this month: %d\n", len(external))
	for _, doc := range external {
		fmt.Printf("  ettn=%s seller=%s invoice=%s date=%s\n",
			doc.Ettn, doc.SellerName, doc.InvoiceNumber, doc.Date)
	}
}
