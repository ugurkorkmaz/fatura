//go:build integration

package fatura

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/tax"
)

// integrationExtendedClient gates the slower/optional live write scenarios
// behind an extra flag so the core write suite stays small.
func integrationExtendedClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("FATURA_INTEGRATION_EXTENDED") != "1" {
		t.Skip("FATURA_INTEGRATION_EXTENDED=1 is required for extended live tests")
	}
	return integrationWriteClient(t)
}

func TestIntegrationUpdateUserPreservesIdentity(t *testing.T) {
	client := integrationExtendedClient(t)
	ctx := context.Background()
	before, err := client.GetUser(ctx)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	wantedWebsite := fmt.Sprintf("https://e2e-%d.example.test", time.Now().UnixNano())
	updated, err := client.UpdateUser(ctx, func(user *entity.User) {
		user.WebSitesiAdresi = wantedWebsite
		user.VknTckn = "9999999999"
	})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.VknTckn != before.VknTckn {
		t.Errorf("updated VknTckn = %q, want %q", updated.VknTckn, before.VknTckn)
	}
	if updated.WebSitesiAdresi != wantedWebsite {
		t.Errorf("updated website = %q, want %q", updated.WebSitesiAdresi, wantedWebsite)
	}
	after, err := client.GetUser(ctx)
	if err != nil {
		t.Fatalf("GetUser after update: %v", err)
	}
	if after.VknTckn != before.VknTckn || after.WebSitesiAdresi != wantedWebsite {
		t.Errorf("readback user = %#v, want VknTckn=%q website=%q", after, before.VknTckn, wantedWebsite)
	}
	if after.Unvan != before.Unvan || after.Il != before.Il || after.EPostaAdresi != before.EPostaAdresi {
		t.Errorf("UpdateUser did not preserve untouched fields: before=%#v after=%#v", before, after)
	}
}

func TestIntegrationSpecialInvoicesAndReturnLifecycle(t *testing.T) {
	client := integrationExtendedClient(t)
	ctx := context.Background()
	now := time.Now()
	stamp := fmt.Sprintf("E2E-EXT-%d", now.UnixNano())
	buyer := entity.Buyer{
		TaxOrIdentityNumber: "11111111111",
		Title:               stamp,
		Address:             entity.Address{City: "İstanbul", District: "Maltepe"},
	}

	original, err := client.CreateInvoice(ctx, &entity.Invoice{
		Buyer: buyer,
		LineItems: []entity.InvoiceItem{{
			Name: "Orijinal kalem", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		Note: "E2E extended original",
	})
	if err != nil {
		t.Fatalf("create original invoice: %v", err)
	}

	tevkifat := &entity.Invoice{
		InvoiceType: "TEVKIFAT",
		Buyer:       buyer,
		LineItems: []entity.InvoiceItem{
			{
				Name: "Bakım onarım", Quantity: 1, Unit: "C62", UnitPrice: 10000,
				VATRate: 20, WithholdingCode: 613,
			},
			{
				Name: "Malzeme", Quantity: 2, Unit: "C62", UnitPrice: 500, VATRate: 20,
				Taxes: []entity.InvoiceTax{{Type: tax.OTV1Liste, Rate: 10}},
			},
		},
		Note: "E2E extended TEVKIFAT",
	}
	createdTevkifat, err := client.CreateInvoice(ctx, tevkifat)
	if err != nil {
		t.Fatalf("create TEVKIFAT invoice: %v", err)
	}
	detailTevkifat, err := client.GetInvoice(ctx, createdTevkifat.Ettn)
	if err != nil {
		t.Fatalf("GetInvoice TEVKIFAT: %v", err)
	}
	if detailTevkifat.InvoiceType != "TEVKIFAT" {
		t.Errorf("TEVKIFAT type = %q", detailTevkifat.InvoiceType)
	}
	if len(detailTevkifat.LineItems) != 2 {
		t.Fatalf("TEVKIFAT lines = %d, want 2", len(detailTevkifat.LineItems))
	}
	first := detailTevkifat.LineItems[0]
	if first.WithholdingCode != 613 || len(first.Taxes) != 1 || first.Taxes[0].Type != tax.KDVTevkifat ||
		first.Taxes[0].TaxAmount != 1800 {
		t.Errorf("TEVKIFAT first line = %#v", first)
	}
	second := detailTevkifat.LineItems[1]
	if len(second.Taxes) != 1 || second.Taxes[0].Type != tax.OTV1Liste ||
		second.Taxes[0].TaxAmount != 100 || second.Taxes[0].TaxVATAmount != 20 {
		t.Errorf("TEVKIFAT second line = %#v", second)
	}
	if detailTevkifat.Totals.Withholdings != 1800 || detailTevkifat.Totals.AdditionalTaxes != 100 ||
		detailTevkifat.Totals.GrandTotal != 13320 || detailTevkifat.Totals.PayableAmount != 11520 {
		t.Errorf("TEVKIFAT totals = %#v", detailTevkifat.Totals)
	}

	rate := 37.42
	createdFX, err := client.CreateInvoice(ctx, &entity.Invoice{
		Currency: "EUR", CurrencyRate: &rate, Buyer: buyer,
		LineItems: []entity.InvoiceItem{{
			Name: "Lisans", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 0,
		}},
		Note: "E2E extended EUR",
	})
	if err != nil {
		t.Fatalf("create EUR invoice: %v", err)
	}
	detailFX, err := client.GetInvoice(ctx, createdFX.Ettn)
	if err != nil {
		t.Fatalf("GetInvoice EUR: %v", err)
	}
	if detailFX.Currency != "EUR" || detailFX.CurrencyRate != 37.42 {
		t.Errorf("EUR detail currency=%q rate=%v", detailFX.Currency, detailFX.CurrencyRate)
	}

	createdReturn, err := client.CreateInvoice(ctx, &entity.Invoice{
		InvoiceType: "IADE",
		Buyer:       buyer,
		LineItems: []entity.InvoiceItem{{
			Name: "İade kalemi", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		ReturnItems: []entity.InvoiceReturnItem{{
			FaturaNo:         original.DocumentNumber,
			DuzenlenmeTarihi: original.Date,
		}},
		Note: "E2E extended IADE",
	})
	if err != nil {
		t.Fatalf("create IADE invoice: %v", err)
	}
	detailReturn, err := client.GetInvoice(ctx, createdReturn.Ettn)
	if err != nil {
		t.Fatalf("GetInvoice IADE: %v", err)
	}
	if detailReturn.InvoiceType != "IADE" || len(detailReturn.ReturnItems) != 1 ||
		detailReturn.ReturnItems[0].FaturaNo != original.DocumentNumber ||
		detailReturn.ReturnItems[0].DuzenlenmeTarihi != original.Date {
		t.Errorf("IADE detail type=%q returnItems=%#v, want ref %s / %s",
			detailReturn.InvoiceType, detailReturn.ReturnItems, original.DocumentNumber, original.Date)
	}
}

func TestIntegrationDeleteDraftLifecycle(t *testing.T) {
	client := integrationExtendedClient(t)
	ctx := context.Background()
	now := time.Now()
	stamp := fmt.Sprintf("E2E-DEL-%d", now.UnixNano())
	created, err := client.CreateInvoice(ctx, &entity.Invoice{
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               stamp,
			Address:             entity.Address{City: "İstanbul"},
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Silinecek kalem", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		Note: "E2E delete candidate",
	})
	if err != nil {
		if errors.Is(err, ErrPortalBusy) {
			t.Skipf("test portal rate-limited the write while creating delete candidate: %v", err)
		}
		t.Fatalf("create draft for deletion: %v", err)
	}
	if err := client.CancelDraft(ctx, created.Ettn, "E2E cleanup", now); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && strings.Contains(apiErr.Message, "Silinirken bir sorun oluştu") {
			t.Skipf("test portal still rejects draft deletion: %v", err)
		}
		t.Fatalf("CancelDraft: %v", err)
	}
	docs, err := client.ListDrafts(ctx, now, now)
	if err != nil {
		t.Fatalf("ListDrafts after delete: %v", err)
	}
	for _, doc := range docs {
		if doc.Ettn == created.Ettn && doc.ApprovalStatus == ApprovalNotApproved {
			t.Errorf("deleted draft still appears as unsigned: %#v", doc)
		}
	}
}
