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

// CancellationRequestInput is the input for a cancellation request for an
// approved document.
type CancellationRequestInput struct {
	Ettn           string
	Reason         string
	ApprovalStatus string
	DocumentType   string
}

// ObjectionRequest holds the fields of an objection request against an
// approved document. ReferenceDocumentDate is sent to the portal in
// "DD/MM/YYYY" format; Method must be one of the NOTER, TAAHHUTLU_MEKTUP,
// TELGRAF, or KEP values from the entity/enum/method package.
type ObjectionRequest struct {
	Ettn                  string
	Method                method.Type
	ReferenceDocumentID   string
	ReferenceDocumentDate time.Time
	Explanation           string
	ApprovalStatus        string
	DocumentType          string
}

// IncomingObjectionRequest is an objection request against a document issued
// in your name. In addition to the seven-field payload of an objection to your
// own document, it carries four more fields and is sent to the
// RG_ALICI_TASLAKLAR page.
type IncomingObjectionRequest struct {
	ObjectionRequest
	InvoiceOID                string
	TotalAmount               float64
	SellerTaxOrIdentityNumber string
	DocumentNumber            string
}

// DisputeResponseInput is the response to a cancellation/objection request
// received by you. RejectionReason is required for a rejection response.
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
		Message: "Request validation failed: " + strings.Join(parts, " | "),
		Issues:  issues,
	}
}

func validateCancellation(input CancellationRequestInput) error {
	issues := make([]entity.ValidationIssue, 0, 2)
	if isBlank(input.Ettn) {
		issues = append(issues, entity.ValidationIssue{Path: "ettn", Message: "ETTN cannot be empty."})
	}
	if isBlank(input.Reason) {
		issues = append(issues, entity.ValidationIssue{Path: "reason", Message: "Please enter the cancellation reason in the explanation field."})
	}
	return disposeValidationError(issues)
}

func objectionCommonIssues(input ObjectionRequest) []entity.ValidationIssue {
	issues := make([]entity.ValidationIssue, 0, 4)
	if isBlank(input.Ettn) {
		issues = append(issues, entity.ValidationIssue{Path: "ettn", Message: "ETTN cannot be empty."})
	}
	if isBlank(input.ReferenceDocumentID) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "referenceDocumentId",
			Message: "Please enter the document number of the objection notice.",
		})
	}
	if input.ReferenceDocumentDate.IsZero() {
		issues = append(issues, entity.ValidationIssue{
			Path:    "referenceDocumentDate",
			Message: "Please enter the document date of the objection notice.",
		})
	}
	if isBlank(input.Explanation) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "reason",
			Message: "Please enter the objection reason in the explanation field.",
		})
	}
	if input.Method.String() == "" {
		issues = append(issues, entity.ValidationIssue{
			Path:    "method",
			Message: "Objection method must be one of NOTER, TAAHHUTLU_MEKTUP, TELGRAF, or KEP.",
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
			Message: "The invoice's portal record (invoiceOid) cannot be empty.",
		})
	}
	if isBlank(input.SellerTaxOrIdentityNumber) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "sellerTaxOrIdentityNumber",
			Message: "The seller's tax or identity number (VKN/TCKN) that issued the document cannot be empty.",
		})
	}
	if isBlank(input.DocumentNumber) {
		issues = append(issues, entity.ValidationIssue{Path: "documentNumber", Message: "Document number cannot be empty."})
	}
	if math.IsNaN(input.TotalAmount) || math.IsInf(input.TotalAmount, 0) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "totalAmount",
			Message: "Total amount must be a valid, finite number.",
		})
	} else if input.TotalAmount < 0 {
		issues = append(issues, entity.ValidationIssue{
			Path:    "totalAmount",
			Message: "Total amount cannot be negative.",
		})
	}
	return disposeValidationError(issues)
}

func validateDisputeResponse(input DisputeResponseInput) error {
	issues := make([]entity.ValidationIssue, 0, 2)
	if isBlank(input.DisputeID) {
		issues = append(issues, entity.ValidationIssue{Path: "disputeId", Message: "Request ID cannot be empty."})
	}
	if input.Answer != entity.DisputeAnswerAccept && input.Answer != entity.DisputeAnswerReject {
		issues = append(issues, entity.ValidationIssue{
			Path:    "answer",
			Message: "Answer must be \"1\" (accept) or \"2\" (reject).",
		})
	}
	if input.Answer == entity.DisputeAnswerReject && isBlank(input.RejectionReason) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "rejectionReason",
			Message: "Please enter the rejection reason in the explanation field.",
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

// CreateCancellationRequest creates a cancellation request for an approved
// e-Arşiv invoice. The default approval status is Onaylandı (approved) and the
// document type is FATURA. The portal accepts this request only for approved
// documents and only once per document.
func (c *Client) CreateCancellationRequest(ctx context.Context, ettn, explanation string) error {
	return c.CreateCancellation(ctx, CancellationRequestInput{Ettn: ettn, Reason: explanation})
}

// CreateCancellation creates a cancellation request with options.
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

// CreateObjectionRequest creates an objection request against an approved
// document (seven-field payload, RG_TASLAKLAR). For a document issued in your
// name, use CreateIncomingObjectionRequest.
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

// CreateIncomingObjectionRequest creates an objection request against a
// document issued in your name (eleven-field payload, RG_ALICI_TASLAKLAR).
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

// RespondToDisputeRequest accepts (Answer "1") or rejects with a reason
// (Answer "2") a cancellation/objection request received by you.
// RejectionReason is required for a rejection response.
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

// ListRequests returns the incoming cancellation/objection requests in the
// given date range as a raw JSON array (for backward compatibility). Use
// ListDisputeRequests for mapped rows. Error rows returned by the portal inside
// the array are converted to *APIError.
func (c *Client) ListRequests(ctx context.Context, start, end time.Time) (json.RawMessage, error) {
	rows, err := c.fetchDisputeRows(ctx, start, end)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListDisputeRequests returns incoming cancellation/objection requests converted
// to mapped rows. Missing fields fall back to safe defaults.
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
		if trimmed[0] == '{' {
			if msg := rowErrorText(trimmed); msg != "" {
				if isSessionErrorText(msg) {
					c.clearToken()
				}
				return nil, commandMessageError(cmd, trimmed, msg)
			}
		}
		// The portal may return a status text/object instead of an array; in
		// this case the behavior is to return an empty list (actual errors are
		// caught in the envelope layer or by the error-object check above).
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
