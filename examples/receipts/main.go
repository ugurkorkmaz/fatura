// Shows how producer and self-employed receipt payloads are calculated locally.
// It makes no network calls; it only performs validation and payload
// generation.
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
		log.Fatalf("producer receipt payload: %v", err)
	}
	printJSON("Producer receipt payload", producerPayload)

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
		log.Fatalf("self-employed receipt payload: %v", err)
	}
	printJSON("Self-employed receipt payload", smmPayload)
}

func printJSON(title string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("=== " + title + " ===")
	fmt.Println(string(data))
}
