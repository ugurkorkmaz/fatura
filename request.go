package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/method"
)

// CancellationRequestInput, onaylanmış bir belge için iptal talebi girdisidir.
type CancellationRequestInput struct {
	Ettn           string
	Reason         string
	ApprovalStatus string
	DocumentType   string
}

// ObjectionRequest, onaylanmış bir belgeye yapılacak itiraz talebinin
// alanlarını taşır. ReferenceDocumentDate portal tarafından "GG/AA/YYYY"
// biçiminde gönderilir; Method, entity/enum/method paketindeki NOTER,
// TAAHHUTLU_MEKTUP, TELGRAF veya KEP değerlerinden biri olmalıdır.
type ObjectionRequest struct {
	Ettn                  string
	Method                method.Type
	ReferenceDocumentID   string
	ReferenceDocumentDate time.Time
	Explanation           string
	ApprovalStatus        string
	DocumentType          string
}

// IncomingObjectionRequest, adınıza düzenlenmiş bir belgeye yapılacak itiraz
// talebidir. Kendi belgenize itirazın yedi alanlı yüküne ek olarak dört alan
// daha taşır ve RG_ALICI_TASLAKLAR sayfasına gönderilir.
type IncomingObjectionRequest struct {
	ObjectionRequest
	InvoiceOID                string
	TotalAmount               float64
	SellerTaxOrIdentityNumber string
	DocumentNumber            string
}

// DisputeResponseInput, size gelen bir iptal/itiraz talebine verilen cevaptır.
// Ret cevabında RejectionReason zorunludur.
type DisputeResponseInput struct {
	DisputeID       string
	Answer          string
	RejectionReason string
	DocumentType    string
}

func isBlank(value string) bool {
	return strings.TrimSpace(value) == ""
}

func disposeValidationError(issues []entity.ValidationIssue) error {
	if len(issues) == 0 {
		return nil
	}
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		parts = append(parts, issue.Message)
	}
	return &entity.ValidationError{
		Message: "Talep doğrulama başarısız: " + strings.Join(parts, " | "),
		Issues:  issues,
	}
}

func validateCancellation(input CancellationRequestInput) error {
	issues := make([]entity.ValidationIssue, 0, 2)
	if isBlank(input.Ettn) {
		issues = append(issues, entity.ValidationIssue{Path: "ettn", Message: "ETTN boş olamaz."})
	}
	if isBlank(input.Reason) {
		issues = append(issues, entity.ValidationIssue{Path: "reason", Message: "Lütfen açıklama alanına iptal gerekçenizi yazınız."})
	}
	return disposeValidationError(issues)
}

func objectionCommonIssues(input ObjectionRequest) []entity.ValidationIssue {
	issues := make([]entity.ValidationIssue, 0, 4)
	if isBlank(input.Ettn) {
		issues = append(issues, entity.ValidationIssue{Path: "ettn", Message: "ETTN boş olamaz."})
	}
	if isBlank(input.ReferenceDocumentID) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "referenceDocumentId",
			Message: "Lütfen itiraz tebligatının belge sayısını giriniz.",
		})
	}
	if input.ReferenceDocumentDate.IsZero() {
		issues = append(issues, entity.ValidationIssue{
			Path:    "referenceDocumentDate",
			Message: "Lütfen itiraz tebligatının belge tarihini giriniz.",
		})
	}
	if isBlank(input.Explanation) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "reason",
			Message: "Lütfen açıklama alanına itiraz gerekçenizi yazınız.",
		})
	}
	return issues
}

func validateObjection(input ObjectionRequest) error {
	return disposeValidationError(objectionCommonIssues(input))
}

func validateIncomingObjection(input IncomingObjectionRequest) error {
	issues := objectionCommonIssues(input.ObjectionRequest)
	if isBlank(input.InvoiceOID) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "invoiceOid",
			Message: "Faturanın portal içi kaydı (invoiceOid) boş olamaz.",
		})
	}
	if isBlank(input.SellerTaxOrIdentityNumber) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "sellerTaxOrIdentityNumber",
			Message: "Belgeyi düzenleyen satıcının VKN veya TCKN bilgisi boş olamaz.",
		})
	}
	if isBlank(input.DocumentNumber) {
		issues = append(issues, entity.ValidationIssue{Path: "documentNumber", Message: "Belge numarası boş olamaz."})
	}
	if math.IsNaN(input.TotalAmount) || math.IsInf(input.TotalAmount, 0) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "totalAmount",
			Message: "Toplam tutar geçerli, sonlu bir sayı olmalı.",
		})
	} else if input.TotalAmount < 0 {
		issues = append(issues, entity.ValidationIssue{
			Path:    "totalAmount",
			Message: "Toplam tutar negatif olamaz.",
		})
	}
	return disposeValidationError(issues)
}

func validateDisputeResponse(input DisputeResponseInput) error {
	issues := make([]entity.ValidationIssue, 0, 1)
	if isBlank(input.DisputeID) {
		issues = append(issues, entity.ValidationIssue{Path: "disputeId", Message: "Talep kimliği boş olamaz."})
	}
	if input.Answer == entity.DisputeAnswerReject && isBlank(input.RejectionReason) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "rejectionReason",
			Message: "Lütfen açıklama alanına ret gerekçenizi yazınız.",
		})
	}
	return disposeValidationError(issues)
}

func defaultApprovalStatus(value string) string {
	if value == "" {
		return ApprovalApproved
	}
	return value
}

func defaultDocumentType(value string) string {
	if value == "" {
		return "FATURA"
	}
	return value
}

// CreateCancellationRequest, onaylanmış bir e-Arşiv faturası için iptal
// talebi oluşturur. Varsayılan onay durumu Onaylandı, belge türü FATURA'dır.
// Portal bu talebi yalnızca onaylı belgelerde ve belge başına bir kez kabul
// eder.
func (c *Client) CreateCancellationRequest(ctx context.Context, ettn, explanation string) error {
	return c.CreateCancellation(ctx, CancellationRequestInput{Ettn: ettn, Reason: explanation})
}

// CreateCancellation, seçenekli iptal talebi oluşturur.
func (c *Client) CreateCancellation(ctx context.Context, input CancellationRequestInput) error {
	if err := validateCancellation(input); err != nil {
		return err
	}
	payload := struct {
		Ettn          string `json:"ettn"`
		OnayDurumu    string `json:"onayDurumu"`
		BelgeTuru     string `json:"belgeTuru"`
		TalepAciklama string `json:"talepAciklama"`
	}{
		Ettn:          input.Ettn,
		OnayDurumu:    defaultApprovalStatus(input.ApprovalStatus),
		BelgeTuru:     defaultDocumentType(input.DocumentType),
		TalepAciklama: input.Reason,
	}
	_, err := c.runCommand(ctx, cmdCancellationRequest, payload)
	return err
}

// CreateObjectionRequest, onaylanmış bir belgeye itiraz talebi oluşturur
// (yedi alanlı yük, RG_TASLAKLAR). Adınıza düzenlenmiş bir belge için
// CreateIncomingObjectionRequest kullanın.
func (c *Client) CreateObjectionRequest(ctx context.Context, req ObjectionRequest) error {
	if err := validateObjection(req); err != nil {
		return err
	}
	payload := struct {
		Ettn                string `json:"ettn"`
		OnayDurumu          string `json:"onayDurumu"`
		BelgeTuru           string `json:"belgeTuru"`
		ItirazYontemi       string `json:"itirazYontemi"`
		ReferansBelgeID     string `json:"referansBelgeId"`
		ReferansBelgeTarihi string `json:"referansBelgeTarihi"`
		TalepAciklama       string `json:"talepAciklama"`
	}{
		Ettn:                req.Ettn,
		OnayDurumu:          defaultApprovalStatus(req.ApprovalStatus),
		BelgeTuru:           defaultDocumentType(req.DocumentType),
		ItirazYontemi:       req.Method.String(),
		ReferansBelgeID:     req.ReferenceDocumentID,
		ReferansBelgeTarihi: req.ReferenceDocumentDate.Format("02/01/2006"),
		TalepAciklama:       req.Explanation,
	}
	_, err := c.runCommand(ctx, cmdObjectionRequest, payload)
	return err
}

// CreateIncomingObjectionRequest, adınıza düzenlenmiş bir belgeye itiraz
// talebi oluşturur (on bir alanlı yük, RG_ALICI_TASLAKLAR).
func (c *Client) CreateIncomingObjectionRequest(ctx context.Context, req IncomingObjectionRequest) error {
	if err := validateIncomingObjection(req); err != nil {
		return err
	}
	total, err := entity.FormatAmount(req.TotalAmount)
	if err != nil {
		return err
	}
	base := req.ObjectionRequest
	payload := struct {
		Ettn                string `json:"ettn"`
		FaturaOid           string `json:"faturaOid"`
		ToplamTutar         string `json:"toplamTutar"`
		SaticiVknTckn       string `json:"saticiVknTckn"`
		BelgeNumarasi       string `json:"belgeNumarasi"`
		OnayDurumu          string `json:"onayDurumu"`
		BelgeTuru           string `json:"belgeTuru"`
		ItirazYontemi       string `json:"itirazYontemi"`
		ReferansBelgeID     string `json:"referansBelgeId"`
		ReferansBelgeTarihi string `json:"referansBelgeTarihi"`
		TalepAciklama       string `json:"talepAciklama"`
	}{
		Ettn:                base.Ettn,
		FaturaOid:           req.InvoiceOID,
		ToplamTutar:         total,
		SaticiVknTckn:       req.SellerTaxOrIdentityNumber,
		BelgeNumarasi:       req.DocumentNumber,
		OnayDurumu:          defaultApprovalStatus(base.ApprovalStatus),
		BelgeTuru:           defaultDocumentType(base.DocumentType),
		ItirazYontemi:       base.Method.String(),
		ReferansBelgeID:     base.ReferenceDocumentID,
		ReferansBelgeTarihi: base.ReferenceDocumentDate.Format("02/01/2006"),
		TalepAciklama:       base.Explanation,
	}
	_, err = c.runCommand(ctx, cmdIncomingObjectionRequest, payload)
	return err
}

// RespondToDisputeRequest, size gelen bir iptal/itiraz talebini kabul eder
// (Answer "1") veya gerekçeyle reddeder (Answer "2"). Ret cevabında
// RejectionReason zorunludur.
func (c *Client) RespondToDisputeRequest(ctx context.Context, input DisputeResponseInput) error {
	if err := validateDisputeResponse(input); err != nil {
		return err
	}
	payload := struct {
		IptalItirazOid string `json:"iptalItirazOid"`
		TalepCevabi    string `json:"talepCevabi"`
		BelgeTuru      string `json:"belgeTuru"`
		RetAciklama    string `json:"retAciklama"`
	}{
		IptalItirazOid: input.DisputeID,
		TalepCevabi:    input.Answer,
		BelgeTuru:      defaultDocumentType(input.DocumentType),
		RetAciklama:    input.RejectionReason,
	}
	_, err := c.runCommand(ctx, cmdDisputeRespond, payload)
	return err
}

// ListRequests, verilen tarih aralığındaki gelen iptal/itiraz taleplerini
// ham JSON dizisi olarak döner (geriye dönük uyumluluk için). Eşlenmiş
// satırlar için ListDisputeRequests kullanın. Portalın dizi içinde
// döndürdüğü hata satırları *APIError'e çevrilir.
func (c *Client) ListRequests(ctx context.Context, start, end time.Time) (json.RawMessage, error) {
	rows, err := c.fetchDisputeRows(ctx, start, end)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListDisputeRequests, gelen iptal/itiraz taleplerini eşlenmiş satırlara
// çevirerek döner. Eksik alanlar güvenli varsayılanlara düşer.
func (c *Client) ListDisputeRequests(ctx context.Context, start, end time.Time) ([]entity.DisputeRequest, error) {
	rawRows, err := c.fetchDisputeRows(ctx, start, end)
	if err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(rawRows, &rows); err != nil {
		return nil, &APIError{
			Op:       "ListDisputeRequests",
			Command:  cmdRequestList.Name,
			PageName: cmdRequestList.Page,
			Body:     truncateText(string(rawRows), 2048),
			Err:      fmt.Errorf("decode dispute list: %w", err),
		}
	}
	result := make([]entity.DisputeRequest, 0, len(rows))
	for _, row := range rows {
		var raw map[string]any
		if err := json.Unmarshal(row, &raw); err != nil {
			return nil, &APIError{
				Op:       "ListDisputeRequests",
				Command:  cmdRequestList.Name,
				PageName: cmdRequestList.Page,
				Body:     truncateText(string(row), 2048),
				Err:      fmt.Errorf("decode dispute row: %w", err),
			}
		}
		result = append(result, entity.ToDisputeRequest(raw))
	}
	return result, nil
}

func (c *Client) fetchDisputeRows(ctx context.Context, start, end time.Time) (json.RawMessage, error) {
	s, e, err := normalizeDateRange(start, end)
	if err != nil {
		return nil, err
	}
	payload := struct {
		Baslangic string `json:"baslangic"`
		Bitis     string `json:"bitis"`
	}{
		Baslangic: s.Format("02/01/2006"),
		Bitis:     e.Format("02/01/2006"),
	}
	data, err := c.runCommand(ctx, cmdRequestList, payload)
	if err != nil {
		return nil, err
	}
	return c.normalizeRequestList(cmdRequestList, data)
}

func (c *Client) normalizeRequestList(cmd gibCommand, data json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage("[]"), nil
	}
	if trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil {
			innerTrimmed := bytes.TrimSpace([]byte(inner))
			if len(innerTrimmed) > 0 && innerTrimmed[0] == '[' {
				return c.normalizeRequestList(cmd, json.RawMessage(inner))
			}
			return json.RawMessage("[]"), nil
		}
	}
	if trimmed[0] != '[' {
		// Portal dizi yerine bir durum metni/nesnesi döndürebilir; Y
		// davranışı bu durumda boş liste döner (gerçek hatalar zarf
		// katmanında yakalanır).
		return json.RawMessage("[]"), nil
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, &APIError{
			Op:       "ListRequests",
			Command:  cmd.Name,
			PageName: cmd.Page,
			Body:     truncateText(string(trimmed), 2048),
			Err:      fmt.Errorf("decode request list: %w", err),
		}
	}
	for _, row := range rows {
		if msg := rowErrorText(row); msg != "" {
			if isSessionErrorText(msg) {
				c.clearToken()
			}
			return nil, commandMessageError(cmd, trimmed, msg)
		}
	}
	return append(json.RawMessage(nil), trimmed...), nil
}
