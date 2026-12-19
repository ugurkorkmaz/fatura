// Müstahsil ve serbest meslek makbuzu payload'larının yerel olarak nasıl
// hesaplandığını gösterir. Ağa çıkmaz; yalnızca doğrulama ve payload üretimi
// yapar.
package main

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/ugurkorkmaz/fatura/entity"
)

func main() {
	producer := &entity.ProducerReceipt{
		Date:     "05/09/2026",
		Time:     "10:00:00",
		Producer: entity.Producer{TaxOrIdentityNumber: "11111111111", FirstName: "Ayşe", LastName: "Demir"},
		City:     "Konya",
		Note:     "Eylül alımı",
		LineItems: []entity.ProducerItem{{
			Name: "Buğday", Quantity: 100, Unit: "KGM", UnitPrice: 12,
			TaxRates: entity.ProducerReceiptTaxRates{IncomeTaxWithholding: 2, PastureFund: 1},
		}},
	}
	producerPayload, err := producer.PortalPayload()
	if err != nil {
		log.Fatalf("müstahsil payload: %v", err)
	}
	printJSON("Müstahsil makbuzu payload'ı", producerPayload)

	smm := &entity.SelfEmployedReceipt{
		Date:        "05/09/2026",
		Time:        "11:00:00",
		Payer:       entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "ÖRNEK A.Ş."},
		Description: "Eylül danışmanlık",
		LineItems: []entity.SelfEmployedItem{{
			Description: "Mali müşavirlik", GrossFee: 10000,
			VATRate: 20, WithholdingRate: 20, VATWithholdingRate: 50,
		}},
	}
	smmPayload, err := smm.PortalPayload()
	if err != nil {
		log.Fatalf("SMM payload: %v", err)
	}
	printJSON("Serbest meslek makbuzu payload'ı", smmPayload)
}

func printJSON(title string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("=== " + title + " ===")
	fmt.Println(string(data))
}
