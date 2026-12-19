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

	if err := client.CreateInvoice(ctx, invoice); err != nil {
		log.Fatalf("CreateInvoice: %v", err)
	}
	fmt.Println("Taslak oluşturuldu")

	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	docs, err := client.ListDrafts(ctx, day, day)
	if err != nil {
		log.Fatalf("ListDrafts: %v", err)
	}
	if len(docs) == 0 {
		log.Fatal("oluşturulan taslak listede bulunamadı (portal listeyi gecikmeli güncelleyebilir)")
	}

	// Oluşan kaydı belge numarası/notuyla eşleştirmek yerine son taslağı
	// örnek olarak okuyun; gerçek uygulamada kendi belgeNumarasi'nızı verin.
	target := docs[len(docs)-1]
	fmt.Printf("ETTN: %s, belge no: %s, tür: %s\n", target.Ettn, target.DocumentNumber, target.DocumentType)

	detail, err := client.GetInvoice(ctx, target.Ettn)
	if err != nil {
		log.Fatalf("GetInvoice: %v", err)
	}
	fmt.Printf("Genel toplam: %.2f TL, ödenecek: %.2f TL\n", detail.Totals.GrandTotal, detail.Totals.PayableAmount)

	html, err := client.GetDocumentHTML(ctx, target.Ettn, fatura.ApprovalNotApproved)
	if err != nil {
		log.Fatalf("GetDocumentHTML: %v", err)
	}
	fmt.Printf("HTML uzunluğu: %d bayt\n", len(html))

	packageBytes, err := client.DownloadDocument(ctx, target.Ettn, fatura.ApprovalNotApproved, document.Invoice)
	if err != nil {
		log.Fatalf("DownloadDocument: %v", err)
	}
	fmt.Printf("İndirilen paket: %d bayt (ZIP)\n", len(packageBytes))

	preview := map[string]any{"ettn": target.Ettn, "tur": target.DocumentType}
	encoded, _ := json.MarshalIndent(preview, "", "  ")
	fmt.Println(string(encoded))
}
