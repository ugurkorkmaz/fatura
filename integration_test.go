//go:build integration

package fatura

import (
	"context"
	"os"
	"testing"
	"time"
)

func integrationClient(t *testing.T) *Client {
	t.Helper()
	username := os.Getenv("FATURA_TEST_USER")
	password := os.Getenv("FATURA_TEST_PASS")
	if username == "" || password == "" {
		t.Skip("FATURA_TEST_USER ve FATURA_TEST_PASS tanımlı değil; canlı test atlandı")
	}
	client := NewTestClient(WithTimeout(45 * time.Second))
	if err := client.Login(context.Background(), username, password); err != nil {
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
		t.Error("kullanıcı VKN/TCKN boş döndü")
	}

	now := time.Now()
	docs, err := client.ListDrafts(ctx, now, now)
	if err != nil {
		t.Fatalf("ListDrafts: %v", err)
	}
	t.Logf("bugün listelenen taslak sayısı: %d", len(docs))
	for _, doc := range docs {
		t.Logf("belge: ettn=%s tür=%s durum=%s tarih=%s", doc.Ettn, doc.DocumentType, doc.ApprovalStatus, doc.Date)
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
	t.Logf("alıcı sorgusu: unvan=%q adi=%q soyadi=%q", info.Unvan, info.Adi, info.Soyadi)
}
