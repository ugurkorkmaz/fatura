//go:build integration

package fatura

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func integrationClient(t *testing.T) *Client {
	t.Helper()
	ctx := context.Background()
	opts := []Option{WithTimeout(45 * time.Second)}
	if fixtureDir := strings.TrimSpace(os.Getenv("FATURA_INTEGRATION_FIXTURES_DIR")); fixtureDir != "" {
		if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
			t.Fatalf("create fixture directory: %v", err)
		}
		opts = append(opts, WithHTTPClient(&http.Client{
			Transport: newFixtureRecorder(http.DefaultTransport, fixtureDir),
		}))
	}
	client := NewTestClient(opts...)
	username := os.Getenv("FATURA_TEST_USER")
	password := os.Getenv("FATURA_TEST_PASS")
	if username == "" || password == "" {
		if os.Getenv("FATURA_INTEGRATION_ALLOCATE") != "1" {
			t.Skip("FATURA_TEST_USER and FATURA_TEST_PASS are not set (or set FATURA_INTEGRATION_ALLOCATE=1 to allocate a test user); skipping live test")
		}
		var err error
		username, password, err = client.GetTestCredentials(ctx)
		if err != nil {
			t.Fatalf("allocate test credentials: %v", err)
		}
	}
	if err := client.Login(ctx, username, password); err != nil {
		t.Fatalf("login: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = client.Logout(cleanupCtx)
	})
	return client
}

func TestIntegrationUserAndListing(t *testing.T) {
	client := integrationClient(t)
	ctx := context.Background()

	user, err := client.GetUser(ctx)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if user.VknTckn == "" {
		t.Error("user VKN/TCKN came back empty")
	}

	now := time.Now()
	docs, err := client.ListDrafts(ctx, now, now)
	if err != nil {
		t.Fatalf("ListDrafts: %v", err)
	}
	t.Logf("drafts listed today: %d", len(docs))
	for _, doc := range docs {
		t.Logf("document: ettn=%s type=%s status=%s date=%s", doc.Ettn, doc.DocumentType, doc.ApprovalStatus, doc.Date)
	}

	buyuk, err := client.ListDrafts(ctx, now, now, WithHangiTip(HangiTipBuyuk))
	if err != nil {
		t.Fatalf("ListDrafts(Buyuk): %v", err)
	}
	for _, doc := range buyuk {
		switch doc.DocumentType {
		case document.Invoice.String(), document.ProducerReceipt.String(), document.SelfEmployedReceipt.String():
		default:
			t.Errorf("unexpected document type in Buyuk list: %q", doc.DocumentType)
		}
	}
	receipts, err := client.ListDrafts(ctx, now, now,
		WithHangiTip(HangiTipBuyuk), WithDocumentType(document.ProducerReceipt))
	if err != nil {
		t.Fatalf("ListDrafts(ProducerReceipt): %v", err)
	}
	for _, doc := range receipts {
		if doc.DocumentType != document.ProducerReceipt.String() {
			t.Errorf("producer receipt filter returned %q", doc.DocumentType)
		}
	}
	if _, err := client.ListIncomingDocuments(ctx, now, now); err != nil {
		t.Fatalf("ListIncomingDocuments: %v", err)
	}

	if _, err := client.ListDisputeRequests(ctx, now, now); err != nil {
		t.Fatalf("ListDisputeRequests: %v", err)
	}
}

func TestIntegrationLookupRecipient(t *testing.T) {
	client := integrationClient(t)
	info, err := client.LookupRecipient(context.Background(), "1111111111")
	if err != nil {
		t.Fatalf("LookupRecipient: %v", err)
	}
	t.Logf("recipient lookup: title=%q first=%q last=%q", info.Unvan, info.Adi, info.Soyadi)
}

func integrationWriteClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("FATURA_INTEGRATION_WRITE") != "1" {
		t.Skip("FATURA_INTEGRATION_WRITE=1 is required for write tests")
	}
	return integrationClient(t)
}

func TestIntegrationCreateInvoiceLifecycle(t *testing.T) {
	client := integrationWriteClient(t)
	ctx := context.Background()
	now := time.Now()
	stamp := fmt.Sprintf("E2E-%d", now.UnixNano())

	invoice := &entity.Invoice{
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			Title:               stamp,
			Address: entity.Address{
				City:     "İstanbul",
				District: "Maltepe",
				Street:   "Test Sk.",
			},
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Yazılım Geliştirme", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
		}},
		Note: "E2E fatura testi",
	}
	created, err := client.CreateInvoice(ctx, invoice)
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	if len(created.Ettn) != 36 || created.DocumentNumber == "" {
		t.Fatalf("created = %#v", created)
	}
	t.Logf("created invoice: ettn=%s documentNo=%s date=%s status=%s",
		created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

	rawDetail, err := client.GetDocument(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if !strings.Contains(string(rawDetail), created.DocumentNumber) {
		t.Errorf("raw detail does not contain document number %q", created.DocumentNumber)
	}

	detail, err := client.GetInvoice(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetInvoice: %v", err)
	}
	if detail.Buyer.TaxOrIdentityNumber != "11111111111" {
		t.Errorf("buyer VKN = %q", detail.Buyer.TaxOrIdentityNumber)
	}
	if detail.Totals.TaxBase != 100 || detail.Totals.CalculatedVAT != 20 ||
		detail.Totals.TotalTaxes != 20 || detail.Totals.GrandTotal != 120 ||
		detail.Totals.PayableAmount != 120 {
		t.Errorf("invoice totals = %#v", detail.Totals)
	}

	html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
	if err != nil {
		t.Fatalf("GetDocumentHTML: %v", err)
	}
	if len(html) < 1000 {
		t.Errorf("HTML is shorter than expected: %d", len(html))
	}

	zipBytes, err := client.DownloadDocument(ctx, created.Ettn, created.ApprovalStatus, document.Invoice)
	if err != nil {
		t.Fatalf("DownloadDocument: %v", err)
	}
	if len(zipBytes) < 4 || string(zipBytes[:2]) != "PK" {
		t.Errorf("downloaded package is not a ZIP: %q", zipBytes[:minInt(4, len(zipBytes))])
	}

	// Update the draft in place and verify the portal kept the change.
	invoice.Ettn = created.Ettn
	invoice.DocumentNumber = created.DocumentNumber
	invoice.Note = "E2E güncellenmiş fatura notu"
	if err := client.UpdateInvoice(ctx, invoice); err != nil {
		t.Fatalf("UpdateInvoice: %v", err)
	}
	updated, err := client.GetInvoice(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetInvoice after update: %v", err)
	}
	if !strings.Contains(updated.Note, "E2E güncellenmiş fatura notu") {
		t.Errorf("updated note = %q", updated.Note)
	}

	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	docs, err := client.ListDrafts(ctx, day, day)
	if err != nil {
		t.Fatalf("ListDrafts: %v", err)
	}
	found := false
	for _, doc := range docs {
		if doc.Ettn == created.Ettn {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("created invoice not found in list: %s", created.Ettn)
	}
}

func TestIntegrationCreateProducerReceiptLifecycle(t *testing.T) {
	client := integrationWriteClient(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("E2E-%d", time.Now().UnixNano())
	receipt := &entity.ProducerReceipt{
		Producer: entity.Producer{
			TaxOrIdentityNumber: "11111111111",
			FirstName:           "E2E",
			LastName:            stamp,
		},
		City:    "İstanbul",
		Website: "https://ornek.test",
		Note:    "E2E müstahsil notu",
		LineItems: []entity.ProducerItem{{
			Name: "Ceviz", Quantity: 10, Unit: "KGM", UnitPrice: 100,
			TaxRates: entity.ProducerReceiptTaxRates{
				IncomeTaxWithholding: 2, PastureFund: 1,
				StockExchangeRegistration: 0.5, SocialSecurityPremium: 1,
			},
		}},
	}
	created, err := client.CreateProducerReceipt(ctx, receipt)
	if err != nil {
		t.Fatalf("CreateProducerReceipt: %v", err)
	}
	detail, err := client.GetProducerReceipt(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetProducerReceipt: %v", err)
	}
	if detail.Producer.TaxOrIdentityNumber != "11111111111" {
		t.Errorf("producer VKN = %q", detail.Producer.TaxOrIdentityNumber)
	}
	if detail.Totals.PayableAmount != 955 {
		t.Errorf("payable amount = %v, want 955", detail.Totals.PayableAmount)
	}
	receipt.Ettn = created.Ettn
	receipt.DocumentNumber = created.DocumentNumber
	receipt.Note = "E2E güncellenmiş müstahsil notu"
	if err := client.UpdateProducerReceipt(ctx, receipt); err != nil {
		t.Fatalf("UpdateProducerReceipt: %v", err)
	}
	updated, err := client.GetProducerReceipt(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetProducerReceipt after update: %v", err)
	}
	if !strings.Contains(updated.Note, "E2E güncellenmiş müstahsil notu") {
		t.Errorf("updated producer note = %q", updated.Note)
	}
	zipBytes, err := client.DownloadDocument(ctx, created.Ettn, created.ApprovalStatus, document.ProducerReceipt)
	if err != nil {
		t.Fatalf("DownloadDocument(ProducerReceipt): %v", err)
	}
	if len(zipBytes) < 2 || string(zipBytes[:2]) != "PK" {
		t.Errorf("producer receipt package is not a ZIP")
	}
}

func TestIntegrationCreateSelfEmployedReceiptLifecycle(t *testing.T) {
	client := integrationWriteClient(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("E2E-%d", time.Now().UnixNano())
	receipt := &entity.SelfEmployedReceipt{
		Payer: entity.SelfEmployedPayer{
			TaxOrIdentityNumber: "11111111111",
			FirstName:           "E2E",
			LastName:            stamp,
			TaxOffice:           "Maltepe",
			Address:             entity.Address{City: "İstanbul", Street: "Test Sk."},
		},
		Description: "E2E serbest meslek makbuzu",
		LineItems: []entity.SelfEmployedItem{{
			Description: "Danışmanlık", GrossFee: 1000,
			VATRate: 20, WithholdingRate: 20, VATWithholdingRate: 50,
		}},
	}
	created, err := client.CreateSelfEmployedReceipt(ctx, receipt)
	if err != nil {
		t.Fatalf("CreateSelfEmployedReceipt: %v", err)
	}
	detail, err := client.GetSelfEmployedReceipt(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetSelfEmployedReceipt: %v", err)
	}
	if detail.Description != "E2E serbest meslek makbuzu" {
		t.Errorf("description = %q", detail.Description)
	}
	if detail.Totals.NetReceived != 900 {
		t.Errorf("net received = %v, want 900", detail.Totals.NetReceived)
	}
	receipt.Ettn = created.Ettn
	receipt.DocumentNumber = created.DocumentNumber
	receipt.Description = "E2E güncellenmiş serbest meslek makbuzu"
	if err := client.UpdateSelfEmployedReceipt(ctx, receipt); err != nil {
		t.Fatalf("UpdateSelfEmployedReceipt: %v", err)
	}
	updated, err := client.GetSelfEmployedReceipt(ctx, created.Ettn)
	if err != nil {
		t.Fatalf("GetSelfEmployedReceipt after update: %v", err)
	}
	if !strings.Contains(updated.Description, "E2E güncellenmiş serbest meslek makbuzu") {
		t.Errorf("updated SMM description = %q", updated.Description)
	}
	pdfBytes, err := client.DownloadDocument(ctx, created.Ettn, created.ApprovalStatus, document.SelfEmployedReceipt)
	if err != nil {
		t.Fatalf("DownloadDocument(SelfEmployedReceipt): %v", err)
	}
	if len(pdfBytes) < 5 || string(pdfBytes[:5]) != "%PDF-" {
		t.Errorf("self-employed receipt download is not a PDF")
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestIntegrationPermissionProbePreservesToken(t *testing.T) {
	client := integrationClient(t)
	ctx := context.Background()
	before := client.Token()
	if before == "" {
		t.Fatal("expected an active token after login")
	}
	smsPhone, err := client.GetSMSPhone(ctx)
	if err != nil {
		if errors.Is(err, ErrSessionExpired) {
			t.Fatalf("permission probe incorrectly cleared live token: %v", err)
		}
		t.Logf("SMS phone query denied as expected on this environment: %v", err)
	} else {
		t.Logf("SMS phone query allowed: %q", smsPhone)
	}
	if client.Token() == "" {
		t.Fatal("token was cleared after a permission-denied command")
	}
	if _, err := client.GetUser(ctx); err != nil {
		t.Fatalf("token is not usable after permission probe: %v", err)
	}
}
