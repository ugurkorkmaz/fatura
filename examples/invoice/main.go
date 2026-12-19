// Fatura oluşturma, listeleme, okuma ve belge indirme akışını gösterir.
//
// Çalıştırmak için:
//
//	FATURA_USER=... FATURA_PASS=... go run ./examples/invoice
//
// Test ortamı için FATURA_ENV=test, canlı ortam için FATURA_ENV=production
// (varsayılan) kullanın. Bu örnek portalda gerçek bir taslak oluşturur.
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
		log.Fatal("FATURA_USER ve FATURA_PASS ortam değişkenlerini tanımlayın")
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
	fmt.Printf("Taslak oluşturuldu: ETTN=%s, belge no=%s, tarih=%s, durum=%s\n",
		created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

	detail, err := client.GetInvoice(ctx, created.Ettn)
	if err != nil {
		log.Fatalf("GetInvoice: %v", err)
	}
	fmt.Printf("Genel toplam: %.2f TL, ödenecek: %.2f TL\n", detail.Totals.GrandTotal, detail.Totals.PayableAmount)

	html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
	if err != nil {
		log.Fatalf("GetDocumentHTML: %v", err)
	}
	fmt.Printf("HTML uzunluğu: %d bayt\n", len(html))

	packageBytes, err := client.DownloadDocument(ctx, created.Ettn, created.ApprovalStatus, document.Invoice)
	if err != nil {
		log.Fatalf("DownloadDocument: %v", err)
	}
	fmt.Printf("İndirilen paket: %d bayt (ZIP)\n", len(packageBytes))

	preview := map[string]any{"ettn": created.Ettn, "belgeNo": created.DocumentNumber}
	encoded, _ := json.MarshalIndent(preview, "", "  ")
	fmt.Println(string(encoded))
}
