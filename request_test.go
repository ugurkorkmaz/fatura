package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/method"
)

func TestCreateCancellationRequestPayloadDefaultsAndValidation(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("İptal talebiniz alınmıştır.")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	if err := client.CreateCancellationRequest(context.Background(), "ettn-1", "Yanlış mükellef"); err != nil {
		t.Fatalf("CreateCancellationRequest: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_IPTAL_TALEBI_OLUSTUR")
	assertEqual(t, "page", page, "RG_TASLAKLAR")
	assertEqual(t, "jp", jp, `{"ettn":"ettn-1","onayDurumu":"Onaylandı","belgeTuru":"FATURA","talepAciklama":"Yanlış mükellef"}`)

	if err := client.CreateCancellation(context.Background(), CancellationRequestInput{
		Ettn: "ettn-2", Reason: "Neden", ApprovalStatus: ApprovalNotApproved,
		DocumentType: "MÜSTAHSİL MAKBUZU",
	}); err != nil {
		t.Fatalf("CreateCancellation custom: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(portal.last().Form.Get("jp")), &payload); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "onayDurumu", payload["onayDurumu"], "Onaylanmadı")
	assertEqual(t, "belgeTuru", payload["belgeTuru"], "MÜSTAHSİL MAKBUZU")

	before := portal.count()
	err := client.CreateCancellation(context.Background(), CancellationRequestInput{})
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %T %v", err, err)
	}
	if len(verr.Issues) != 2 || verr.Issues[0].Path != "ettn" || verr.Issues[1].Path != "reason" {
		t.Errorf("issues = %#v", verr.Issues)
	}
	if portal.count() != before {
		t.Error("validation failure hit network")
	}

	// A portal business-rule error (HTTP 200 plain string) should become an APIError.
	_, failPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Bu belge için zaten iptal talebi oluşturulmuştur. Hata kodu: 2-200")
	})
	failClient := NewClient(WithBaseURL(failPortal.URL))
	failClient.setToken("tok")
	err = failClient.CreateCancellationRequest(context.Background(), "ettn", "neden")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "2-200" {
		t.Fatalf("expected APIError code 2-200, got %#v", err)
	}
}

func TestCreateObjectionRequestPayloadPageAndValidation(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("İtiraz talebiniz alınmıştır.")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	req := ObjectionRequest{
		Ettn:                  "ettn-1",
		Method:                method.Kep,
		ReferenceDocumentID:   "2026/1234",
		ReferenceDocumentDate: time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC),
		Explanation:           "Hizmet teslim edilmedi",
	}
	if err := client.CreateObjectionRequest(context.Background(), req); err != nil {
		t.Fatalf("CreateObjectionRequest: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR")
	assertEqual(t, "page", page, "RG_TASLAKLAR")
	assertEqual(t, "jp", jp, `{"ettn":"ettn-1","onayDurumu":"Onaylandı","belgeTuru":"FATURA","itirazYontemi":"KEP","referansBelgeId":"2026/1234","referansBelgeTarihi":"05/09/2026","talepAciklama":"Hizmet teslim edilmedi"}`)

	before := portal.count()
	empty := ObjectionRequest{}
	err := client.CreateObjectionRequest(context.Background(), empty)
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %#v", err)
	}
	paths := make([]string, 0, len(verr.Issues))
	for _, issue := range verr.Issues {
		paths = append(paths, issue.Path)
	}
	want := []string{"ettn", "referenceDocumentId", "referenceDocumentDate", "reason", "method"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Errorf("issue paths = %v, want %v", paths, want)
	}
	if portal.count() != before {
		t.Error("validation failure hit network")
	}
	// A non-zero but out-of-range method is rejected before any network call.
	req.Method = method.Type(999999)
	err = client.CreateObjectionRequest(context.Background(), req)
	if !errors.As(err, &verr) || len(verr.Issues) != 1 || verr.Issues[0].Path != "method" {
		t.Fatalf("invalid method should be rejected, got %v", err)
	}
	if portal.count() != before {
		t.Error("invalid method hit network")
	}
	req.Method = method.Telgraf
	if req.Method.String() != "TELGRAF" {
		t.Errorf("Telgraf method = %q", req.Method.String())
	}
}

func TestCreateIncomingObjectionRequestPayloadAndValidation(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("İtiraz talebiniz alınmıştır.")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	req := IncomingObjectionRequest{
		ObjectionRequest: ObjectionRequest{
			Ettn:                  "ettn-1",
			Method:                method.Kep,
			ReferenceDocumentID:   "2026/1234",
			ReferenceDocumentDate: time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC),
			Explanation:           "Sipariş edilmedi",
		},
		InvoiceOID:                "4021",
		TotalAmount:               1200,
		SellerTaxOrIdentityNumber: "1111111111",
		DocumentNumber:            "EAR2026000000123",
	}
	if err := client.CreateIncomingObjectionRequest(context.Background(), req); err != nil {
		t.Fatalf("CreateIncomingObjectionRequest: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR")
	assertEqual(t, "page", page, "RG_ALICI_TASLAKLAR")
	wantOrder := `{"ettn":"ettn-1","faturaOid":"4021","toplamTutar":"1200.00","saticiVknTckn":"1111111111","belgeNumarasi":"EAR2026000000123","onayDurumu":"Onaylandı","belgeTuru":"FATURA","itirazYontemi":"KEP","referansBelgeId":"2026/1234","referansBelgeTarihi":"05/09/2026","talepAciklama":"Sipariş edilmedi"}`
	assertEqual(t, "jp", jp, wantOrder)

	var payload map[string]any
	if err := json.Unmarshal([]byte(jp), &payload); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "incoming objection keys", payload,
		"ettn", "faturaOid", "toplamTutar", "saticiVknTckn", "belgeNumarasi",
		"onayDurumu", "belgeTuru", "itirazYontemi", "referansBelgeId",
		"referansBelgeTarihi", "talepAciklama")

	before := portal.count()
	bad := IncomingObjectionRequest{
		ObjectionRequest: ObjectionRequest{},
		TotalAmount:      math.NaN(),
	}
	err := client.CreateIncomingObjectionRequest(context.Background(), bad)
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %#v", err)
	}
	paths := make([]string, 0, len(verr.Issues))
	for _, issue := range verr.Issues {
		paths = append(paths, issue.Path)
	}
	want := []string{
		"ettn", "referenceDocumentId", "referenceDocumentDate", "reason", "method",
		"invoiceOid", "sellerTaxOrIdentityNumber", "documentNumber", "totalAmount",
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Errorf("issue paths = %v, want %v", paths, want)
	}
	bad.TotalAmount = -1
	err = client.CreateIncomingObjectionRequest(context.Background(), bad)
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %#v", err)
	}
	foundNegative := false
	for _, issue := range verr.Issues {
		if issue.Path == "totalAmount" && strings.Contains(issue.Message, "negative") {
			foundNegative = true
		}
	}
	if !foundNegative {
		t.Errorf("negative total issue missing: %#v", verr.Issues)
	}
	if portal.count() != before {
		t.Error("validation failure hit network")
	}
}

func TestRespondToDisputeRequestPayloadAndValidation(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Talep cevabınız kaydedilmiştir.")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	if err := client.RespondToDisputeRequest(context.Background(), DisputeResponseInput{
		DisputeID: "1001", Answer: entity.DisputeAnswerAccept,
	}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_IPTAL_ITIRAZ_TALEP_DURUM_GUNCELLE")
	assertEqual(t, "page", page, "RG_IPTALITIRAZTASLAKLAR")
	assertEqual(t, "jp", jp, `{"iptalItirazOid":"1001","talepCevabi":"1","belgeTuru":"FATURA","retAciklama":""}`)

	if err := client.RespondToDisputeRequest(context.Background(), DisputeResponseInput{
		DisputeID: "1002", Answer: entity.DisputeAnswerReject,
		RejectionReason: "Belge doğru", DocumentType: "MÜSTAHSİL MAKBUZU",
	}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(portal.last().Form.Get("jp")), &payload); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "answer", payload["talepCevabi"], "2")
	assertEqual(t, "belgeTuru", payload["belgeTuru"], "MÜSTAHSİL MAKBUZU")
	assertEqual(t, "retAciklama", payload["retAciklama"], "Belge doğru")

	before := portal.count()
	err := client.RespondToDisputeRequest(context.Background(), DisputeResponseInput{
		Answer: entity.DisputeAnswerReject,
	})
	var verr *entity.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %#v", err)
	}
	if len(verr.Issues) != 2 || verr.Issues[0].Path != "disputeId" || verr.Issues[1].Path != "rejectionReason" {
		t.Errorf("issues = %#v", verr.Issues)
	}
	if portal.count() != before {
		t.Error("validation failure hit network")
	}

	// Missing and unknown answers are rejected before any network call.
	for _, answer := range []string{"", "9"} {
		err = client.RespondToDisputeRequest(context.Background(), DisputeResponseInput{
			DisputeID: "1003", Answer: answer,
		})
		var answerErr *entity.ValidationError
		if !errors.As(err, &answerErr) || len(answerErr.Issues) != 1 || answerErr.Issues[0].Path != "answer" {
			t.Errorf("answer %q should yield one answer issue, got %v", answer, err)
		}
	}
	if portal.count() != before {
		t.Error("invalid answer hit network")
	}
}

func TestListDisputeRequestsMappingAndRawCompatibility(t *testing.T) {
	fixture, err := os.ReadFile("testdata/dispute_list.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(json.RawMessage(fixture))
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	requests, err := client.ListDisputeRequests(context.Background(), start, end)
	if err != nil {
		t.Fatalf("ListDisputeRequests: %v", err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_GELEN_IPTAL_ITIRAZ_TALEPLERINI_GETIR")
	assertEqual(t, "page", page, "RG_IPTALITIRAZTASLAKLAR")
	assertEqual(t, "jp", jp, `{"baslangic":"01/09/2026","bitis":"30/09/2026"}`)
	if len(requests) != 3 {
		t.Fatalf("requests = %#v", requests)
	}
	assertEqual(t, "row0", requests[0], entity.DisputeRequest{
		DisputeID: "1001", DocumentNumber: "EAR2026000000123",
		DocumentType: "FATURA", Kind: "0", Status: "0", Method: "",
	})
	assertEqual(t, "row1", requests[1], entity.DisputeRequest{
		DisputeID: "1002", DocumentNumber: "EAR2026000000124",
		DocumentType: "FATURA", Kind: "1", Status: "2", Method: "KEP",
	})
	assertEqual(t, "row2", requests[2], entity.DisputeRequest{
		DisputeID: "", DocumentNumber: "", DocumentType: "FATURA",
		Kind: "0", Status: "0", Method: "",
	})

	raw, err := client.ListRequests(context.Background(), start, end)
	if err != nil {
		t.Fatalf("ListRequests: %v", err)
	}
	var rows []any
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 3 {
		t.Fatalf("raw rows = %s, %v", raw, err)
	}

	if _, err := client.ListDisputeRequests(context.Background(), end, start); err == nil {
		t.Fatal("expected end-before-start error")
	}
}

func TestListDisputeRequestsRowErrorsAndNonArray(t *testing.T) {
	_, errorPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK([]any{map[string]any{"hata": "Liste alınamadı"}})
	})
	errorClient := NewClient(WithBaseURL(errorPortal.URL))
	errorClient.setToken("tok")
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	_, err := errorClient.ListDisputeRequests(context.Background(), day, day)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "Liste alınamadı" {
		t.Fatalf("expected row error, got %#v", err)
	}

	_, plainPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Liste boş")
	})
	plainClient := NewClient(WithBaseURL(plainPortal.URL))
	plainClient.setToken("tok")
	requests, err := plainClient.ListDisputeRequests(context.Background(), day, day)
	if err != nil || len(requests) != 0 {
		t.Fatalf("non-array should be empty list, got %#v, %v", requests, err)
	}
	raw, err := plainClient.ListRequests(context.Background(), day, day)
	if err != nil || string(raw) != "[]" {
		t.Fatalf("raw non-array = %s, %v", raw, err)
	}
}
