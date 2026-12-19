package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

// CreateDraft creates a new draft document in the portal and resolves the ETTN
// assigned by the portal. model must be one of the following types:
//
//   - *entity.Invoice (or entity.Invoice)
//   - *entity.ProducerReceipt (or entity.ProducerReceipt)
//   - *entity.SelfEmployedReceipt (or entity.SelfEmployedReceipt)
//
// The input is validated and amounts are computed with kuruş (cent) precision
// before being sent to the portal. The portal generates the ETTN itself; no
// ETTN/UUID is sent in the payload. Therefore the draft list is fetched before
// and after creation, and the new record is found by snapshot diff. Concurrent
// creates on the same client are serialized.
//
// The create command (a mutation) is NEVER retried automatically; on a network
// error the draft may already have been created. If the diff does not narrow
// down to a single record, the document was most likely created and
// *AmbiguousResultError (errors.Is(err, ErrAmbiguousResult)) is returned; check
// via Candidates/ListDrafts instead of retrying.
func (c *Client) CreateDraft(ctx context.Context, model any) (*entity.CreatedDocument, error) {
	spec, err := buildCreateSpec(model)
	if err != nil {
		return nil, err
	}
	return c.createAndResolve(ctx, spec)
}

// CreateInvoice is the type-safe shortcut to CreateDraft for invoices.
func (c *Client) CreateInvoice(ctx context.Context, invoice *entity.Invoice) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, invoice)
}

// CreateProducerReceipt is the type-safe shortcut to CreateDraft for producer
// receipts (müstahsil makbuzu).
func (c *Client) CreateProducerReceipt(ctx context.Context, receipt *entity.ProducerReceipt) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, receipt)
}

// CreateSelfEmployedReceipt is the type-safe shortcut to CreateDraft for
// self-employed receipts (Serbest Meslek Makbuzu).
func (c *Client) CreateSelfEmployedReceipt(ctx context.Context, receipt *entity.SelfEmployedReceipt) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, receipt)
}

// UpdateInvoice updates an existing draft invoice in place. Set invoice.Ettn
// to the draft's ETTN and invoice.DocumentNumber to its document number; the
// remaining invoice fields replace the draft's content. The portal reports
// success with the same message as creation and keeps the ETTN and document
// number unchanged.
//
// Updating is a mutation and is sent at most once; it is never retried
// automatically.
func (c *Client) UpdateInvoice(ctx context.Context, invoice *entity.Invoice) error {
	return c.UpdateDraft(ctx, invoice)
}

// UpdateProducerReceipt updates an existing producer receipt (müstahsil
// makbuzu) draft in place. Set receipt.Ettn and receipt.DocumentNumber to the
// existing draft's identifiers; the other fields replace its content.
func (c *Client) UpdateProducerReceipt(ctx context.Context, receipt *entity.ProducerReceipt) error {
	return c.UpdateDraft(ctx, receipt)
}

// UpdateSelfEmployedReceipt updates an existing self-employed receipt (serbest
// meslek makbuzu) draft in place. Set receipt.Ettn and receipt.DocumentNumber
// to the existing draft's identifiers; the other fields replace its content.
func (c *Client) UpdateSelfEmployedReceipt(ctx context.Context, receipt *entity.SelfEmployedReceipt) error {
	return c.UpdateDraft(ctx, receipt)
}

// UpdateDraft updates an existing draft document in place. Pass a pointer or
// value of entity.Invoice, entity.ProducerReceipt, or
// entity.SelfEmployedReceipt with Ettn and DocumentNumber set. Other models
// return ErrUnsupportedModel.
func (c *Client) UpdateDraft(ctx context.Context, model any) error {
	switch v := model.(type) {
	case *entity.Invoice:
		if v == nil {
			return errors.New("fatura: invoice is required")
		}
		return c.updateDocument(ctx,
			"Invoice update validation failed", "faturaUuid", cmdInvoiceCreate,
			v.Ettn, v.DocumentNumber, v.PortalPayload)
	case entity.Invoice:
		return c.UpdateDraft(ctx, &v)
	case *entity.ProducerReceipt:
		if v == nil {
			return errors.New("fatura: producer receipt is required")
		}
		return c.updateDocument(ctx,
			"Producer receipt update validation failed", "uuid", cmdProducerReceiptCreate,
			v.Ettn, v.DocumentNumber, v.PortalPayload)
	case entity.ProducerReceipt:
		return c.UpdateDraft(ctx, &v)
	case *entity.SelfEmployedReceipt:
		if v == nil {
			return errors.New("fatura: self-employed receipt is required")
		}
		return c.updateDocument(ctx,
			"Self-employed receipt update validation failed", "ettn", cmdSelfEmployedCreate,
			v.Ettn, v.DocumentNumber, v.PortalPayload)
	case entity.SelfEmployedReceipt:
		return c.UpdateDraft(ctx, &v)
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedModel, model)
	}
}

func (c *Client) updateDocument(ctx context.Context, validationMessage, identifierKey string, cmd gibCommand, ettn, documentNumber string, buildPayload func() (map[string]any, error)) error {
	issues := make([]entity.ValidationIssue, 0, 2)
	ettn = strings.TrimSpace(ettn)
	documentNumber = strings.TrimSpace(documentNumber)
	if ettn == "" {
		issues = append(issues, entity.ValidationIssue{
			Path:    "ettn",
			Message: "ETTN is required to update an existing draft.",
		})
	} else if !entity.IsValidUUID(ettn) {
		issues = append(issues, entity.ValidationIssue{
			Path:    "ettn",
			Message: "ETTN must be a valid 36-character UUID.",
		})
	}
	if documentNumber == "" {
		issues = append(issues, entity.ValidationIssue{
			Path:    "documentNumber",
			Message: "Document number is required to update an existing draft.",
		})
	}
	if len(issues) > 0 {
		return &entity.ValidationError{Message: validationMessage, Issues: issues}
	}

	payload, err := buildPayload()
	if err != nil {
		return err
	}
	payload[identifierKey] = ettn
	payload["belgeNumarasi"] = documentNumber
	// Serialize with document creations on the same client: an update can
	// change the draft's date and would otherwise appear as a new row in an
	// in-flight create snapshot diff.
	release, err := c.acquireDocumentLock(ctx, "UpdateDraft")
	if err != nil {
		return err
	}
	defer release()
	_, err = c.runCommand(ctx, cmd, payload)
	return err
}

type createHint struct {
	BuyerTaxOrIdentityNumber string
	BuyerName                string
	Date                     string
}

type createSpec struct {
	cmd      gibCommand
	payload  map[string]any
	dateText string
	hint     createHint
	listOpts []ListOption
}

func buildCreateSpec(model any) (createSpec, error) {
	switch v := model.(type) {
	case *entity.Invoice:
		if v == nil {
			return createSpec{}, errors.New("fatura: invoice is required")
		}
		if strings.TrimSpace(v.Ettn) != "" {
			return createSpec{}, &entity.ValidationError{
				Message: "Invoice validation failed",
				Issues: []entity.ValidationIssue{{
					Path:    "ettn",
					Message: "ETTN is only used for updating an existing draft; use UpdateInvoice or clear Ettn to create a new draft.",
				}},
			}
		}
		payload, err := v.PortalPayload()
		if err != nil {
			return createSpec{}, err
		}
		date := payloadString(payload, "faturaTarihi")
		return createSpec{
			cmd:      cmdInvoiceCreate,
			payload:  payload,
			dateText: date,
			hint: createHint{
				BuyerTaxOrIdentityNumber: v.Buyer.TaxOrIdentityNumber,
				BuyerName:                buyerNameHint(v.Buyer.Title, v.Buyer.FirstName, v.Buyer.LastName),
				Date:                     date,
			},
		}, nil
	case entity.Invoice:
		return buildCreateSpec(&v)
	case *entity.ProducerReceipt:
		if v == nil {
			return createSpec{}, errors.New("fatura: producer receipt is required")
		}
		if strings.TrimSpace(v.Ettn) != "" {
			return createSpec{}, &entity.ValidationError{
				Message: "Producer receipt validation failed",
				Issues: []entity.ValidationIssue{{
					Path:    "ettn",
					Message: "ETTN is only used for updating an existing draft; use UpdateProducerReceipt or clear Ettn to create a new draft.",
				}},
			}
		}
		payload, err := v.PortalPayload()
		if err != nil {
			return createSpec{}, err
		}
		date := payloadString(payload, "tarih")
		return createSpec{
			cmd:      cmdProducerReceiptCreate,
			payload:  payload,
			dateText: date,
			hint: createHint{
				BuyerTaxOrIdentityNumber: v.Producer.TaxOrIdentityNumber,
				BuyerName:                joinName(v.Producer.FirstName, v.Producer.LastName),
				Date:                     date,
			},
			listOpts: []ListOption{
				WithHangiTip(HangiTipBuyuk),
				WithDocumentType(document.ProducerReceipt),
			},
		}, nil
	case entity.ProducerReceipt:
		return buildCreateSpec(&v)
	case *entity.SelfEmployedReceipt:
		if v == nil {
			return createSpec{}, errors.New("fatura: self-employed receipt is required")
		}
		if strings.TrimSpace(v.Ettn) != "" {
			return createSpec{}, &entity.ValidationError{
				Message: "Self-employed receipt validation failed",
				Issues: []entity.ValidationIssue{{
					Path:    "ettn",
					Message: "ETTN is only used for updating an existing draft; use UpdateSelfEmployedReceipt or clear Ettn to create a new draft.",
				}},
			}
		}
		payload, err := v.PortalPayload()
		if err != nil {
			return createSpec{}, err
		}
		date := payloadString(payload, "tarih")
		return createSpec{
			cmd:      cmdSelfEmployedCreate,
			payload:  payload,
			dateText: date,
			hint: createHint{
				BuyerTaxOrIdentityNumber: v.Payer.TaxOrIdentityNumber,
				// In a self-employed receipt (SMM) list row, the name field is
				// the combined first and last name, not a title.
				BuyerName: joinName(v.Payer.FirstName, v.Payer.LastName),
				Date:      date,
			},
			listOpts: []ListOption{
				WithHangiTip(HangiTipBuyuk),
				WithDocumentType(document.SelfEmployedReceipt),
			},
		}, nil
	case entity.SelfEmployedReceipt:
		return buildCreateSpec(&v)
	default:
		return createSpec{}, fmt.Errorf("%w: %T", ErrUnsupportedModel, model)
	}
}

func payloadString(payload map[string]any, key string) string {
	if value, ok := payload[key].(string); ok {
		return value
	}
	return ""
}

func buyerNameHint(title, firstName, lastName string) string {
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		return trimmed
	}
	return joinName(firstName, lastName)
}

func joinName(firstName, lastName string) string {
	return strings.TrimSpace(strings.TrimSpace(firstName) + " " + strings.TrimSpace(lastName))
}

func (c *Client) createAndResolve(ctx context.Context, spec createSpec) (*entity.CreatedDocument, error) {
	release, err := c.acquireCreateLock(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	day, err := time.ParseInLocation("02/01/2006", spec.dateText, time.Local)
	if err != nil {
		return nil, &APIError{
			Op:       "CreateDraft",
			Command:  spec.cmd.Name,
			PageName: spec.cmd.Page,
			Message:  "could not parse document date: " + spec.dateText,
			Err:      err,
		}
	}

	beforeDocs, err := c.ListDrafts(ctx, day, day, spec.listOpts...)
	if err != nil {
		return nil, err
	}
	before := make(map[string]struct{}, len(beforeDocs))
	for _, doc := range beforeDocs {
		before[doc.Ettn] = struct{}{}
	}

	if _, err := c.runCommand(ctx, spec.cmd, spec.payload); err != nil {
		if !isAmbiguousCreateError(err) {
			return nil, err
		}
		return nil, &AmbiguousResultError{
			Command: spec.cmd.Name,
			Message: "the document creation request ended with an ambiguous transport or server error; " +
				"the document may have been created in the portal. Do not create it again until you check with ListDrafts " +
				"or inspect the wrapped cause.",
			Cause: err,
		}
	}

	afterDocs, err := c.ListDrafts(ctx, day, day, spec.listOpts...)
	if err != nil {
		return nil, &AmbiguousResultError{
			Command: spec.cmd.Name,
			Message: "the document creation request was accepted, but the list could not be fetched to verify the ETTN; " +
				"the document may have been created in the portal. Check with ListDrafts before creating it again.",
			Cause: err,
		}
	}
	return resolveCreatedDocument(spec, before, afterDocs)
}

// isAmbiguousCreateError reports whether a failed create command could still
// have created a draft in the portal. Explicit portal rejections (business
// rules, busy density, expired session, 4xx except 408) are definitive; lost
// responses, timeouts, cancellations, decode failures, and 5xx responses are
// ambiguous and must be treated as "may have been created".
func isAmbiguousCreateError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotLoggedIn) || errors.Is(err, ErrSessionExpired) ||
		errors.Is(err, ErrPortalBusy) || errors.Is(err, ErrPortalDefect) {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return true
	}
	if apiErr.StatusCode != 0 {
		if apiErr.StatusCode == http.StatusRequestTimeout {
			return true
		}
		if apiErr.StatusCode == http.StatusTooManyRequests {
			return false
		}
		if apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 {
			return false
		}
		return true
	}
	// A non-empty portal message/code means the portal explicitly rejected
	// the command with a business-rule error. Otherwise the response was lost,
	// decoded incorrectly, or failed before a usable envelope was available.
	if apiErr.Message != "" || len(apiErr.Messages) > 0 || apiErr.Code != "" {
		return false
	}
	return true
}

func resolveCreatedDocument(spec createSpec, before map[string]struct{}, after []entity.Document) (*entity.CreatedDocument, error) {
	created := make([]entity.Document, 0, len(after))
	for _, row := range after {
		if _, existed := before[row.Ettn]; !existed {
			created = append(created, row)
		}
	}
	if len(created) == 0 {
		return nil, &AmbiguousResultError{
			Command: spec.cmd.Name,
			Message: "the document may have been created, but the ETTN could not be uniquely identified: " +
				"no new record was found in the list (the portal may be updating the list with a delay). " +
				"The operation was stopped so as not to return a wrong ETTN; do not create it again, check with ListDrafts.",
			Candidates: append([]entity.Document(nil), after...),
		}
	}

	// Always verify the new rows against the document we sent. Even a single
	// new row may belong to another process that created a document between
	// our two snapshots; returning its ETTN would silently attribute the wrong
	// draft to the caller.
	narrowed := make([]entity.Document, 0, len(created))
	for _, row := range created {
		if row.BuyerTaxOrIdentityNumber == spec.hint.BuyerTaxOrIdentityNumber &&
			row.Date == spec.hint.Date &&
			(row.BuyerName == "" || spec.hint.BuyerName == "" || row.BuyerName == spec.hint.BuyerName) {
			narrowed = append(narrowed, row)
		}
	}
	if len(narrowed) == 1 {
		return createdDocumentFromRow(narrowed[0], spec.dateText), nil
	}
	message := fmt.Sprintf(
		"the document may have been created, but the ETTN could not be uniquely identified: %d new records were found. "+
			"The operation was stopped so as not to return a wrong ETTN; do not create it again, inspect the candidates.",
		len(created),
	)
	if len(created) == 1 {
		message = "the document may have been created, but the ETTN could not be uniquely identified: " +
			"the only new record does not match the buyer and date of the document that was sent. " +
			"The operation was stopped so as not to return a wrong ETTN; do not create it again, inspect the candidates."
	}
	return nil, &AmbiguousResultError{
		Command:    spec.cmd.Name,
		Message:    message,
		Candidates: created,
	}
}

func createdDocumentFromRow(row entity.Document, fallbackDate string) *entity.CreatedDocument {
	date := row.Date
	if date == "" {
		date = fallbackDate
	}
	return &entity.CreatedDocument{
		Ettn:           row.Ettn,
		DocumentNumber: row.DocumentNumber,
		Date:           date,
		ApprovalStatus: row.ApprovalStatus,
	}
}

// DeleteDrafts deletes the draft documents obtained from the list in the
// portal. For deletion the portal expects not just the ETTN but the complete
// document objects from the ListDrafts response; therefore pass the documents
// from the list directly to this method.
//
// Signed documents cannot be deleted; only drafts with Onaylanmadı (not
// approved) status can be deleted.
func (c *Client) DeleteDrafts(ctx context.Context, docs []entity.Document, explanation string) error {
	if len(docs) == 0 {
		return errors.New("fatura: at least one document is required")
	}
	for _, doc := range docs {
		if doc.ApprovalStatus != ApprovalNotApproved {
			return fmt.Errorf("fatura: document %s is signed or not a draft (onayDurumu=%q); signed documents cannot be deleted", doc.Ettn, doc.ApprovalStatus)
		}
	}
	rawDocs, err := rawDocuments(docs)
	if err != nil {
		return err
	}
	payload := struct {
		Silinecekler []json.RawMessage `json:"silinecekler"`
		Aciklama     string            `json:"aciklama"`
	}{
		Silinecekler: rawDocs,
		Aciklama:     explanation,
	}
	data, err := c.runCommand(ctx, cmdInvoiceDelete, payload)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(dataText(data))
	match := deleteCountPattern.FindStringSubmatch(text)
	count := 0
	if len(match) == 2 {
		count, _ = strconv.Atoi(match[1])
	}
	if count < len(docs) {
		if text == "" {
			text = "portal did not confirm deletion"
		}
		return &APIError{
			Op:       "DeleteDrafts",
			Command:  cmdInvoiceDelete.Name,
			PageName: cmdInvoiceDelete.Page,
			Message:  "deletion failed: " + text,
			Body:     truncateText(string(data), 2048),
		}
	}
	return nil
}

var deleteCountPattern = regexp.MustCompile(`(?i)(\d+)\s+(?:adet\s+)?(?:fatura|belge)`)

// CancelDraft finds the ETTN in the draft list for the given date and deletes
// the draft with Onaylanmadı (not approved) status. It searches the Buyuk
// list, which includes invoices and both receipt types. If no date is given,
// today is searched; for a draft from yesterday or earlier, pass the relevant
// day. Because the portal expects the full list row for deletion, this
// convenience method fetches the list itself.
func (c *Client) CancelDraft(ctx context.Context, ettn, reason string, date ...time.Time) error {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return errors.New("fatura: ettn is required")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Yanlış İşlem"
	}
	day := time.Now()
	if len(date) > 0 && !date[0].IsZero() {
		day = date[0]
	}
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	docs, err := c.ListDrafts(ctx, day, day, WithHangiTip(HangiTipBuyuk))
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if strings.EqualFold(strings.TrimSpace(doc.Ettn), ettn) {
			return c.DeleteDrafts(ctx, []entity.Document{doc}, reason)
		}
	}
	return &entity.ValidationError{
		Message: "draft to delete was not found for the given date: " + ettn,
		Issues: []entity.ValidationIssue{{
			Path:    "ettn",
			Message: "ETTN not found: " + ettn + " (date: " + day.Format("02/01/2006") + ")",
		}},
	}
}

// GetSMSPhone returns the SMS approval phone number registered in the portal.
func (c *Client) GetSMSPhone(ctx context.Context) (string, error) {
	data, err := c.runCommand(ctx, cmdSMSPhoneQuery, struct{}{})
	if err != nil {
		return "", err
	}
	if phone := extractDataString(data, "telefon"); phone != "" {
		return phone, nil
	}
	return "", &APIError{
		Op:       "GetSMSPhone",
		Command:  cmdSMSPhoneQuery.Name,
		PageName: cmdSMSPhoneQuery.Page,
		Message:  "portal response did not contain a phone number",
		Body:     truncateText(string(data), 1024),
	}
}

// SendSMSCode sends an SMS signature verification code to the given phone
// number and returns the OID value to be used in the next step.
func (c *Client) SendSMSCode(ctx context.Context, phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return "", errors.New("fatura: phone is required")
	}
	payload := struct {
		Ceptel  string `json:"CEPTEL"`
		Kceptel bool   `json:"KCEPTEL"`
		Tip     string `json:"TIP"`
	}{
		Ceptel:  phone,
		Kceptel: false,
		Tip:     "",
	}
	data, err := c.runCommand(ctx, cmdSMSSend, payload)
	if err != nil {
		return "", err
	}
	if oid := extractDataString(data, "oid"); oid != "" {
		return oid, nil
	}
	return "", &APIError{
		Op:       "SendSMSCode",
		Command:  cmdSMSSend.Name,
		PageName: cmdSMSSend.Page,
		Message:  "portal response did not contain an oid",
		Body:     truncateText(string(data), 1024),
	}
}

// SignDrafts signs draft documents using the verification code sent via SMS.
// oid is the value returned by SendSMSCode. The portal reports success with
// data.sonuc == "1"; any other value is treated as an error.
//
// This call is never retried automatically; signing turns the document into a
// financial record, and retrying risks signing it twice.
func (c *Client) SignDrafts(ctx context.Context, oid, code string, docs []entity.Document) error {
	if strings.TrimSpace(oid) == "" {
		return errors.New("fatura: oid is required")
	}
	if strings.TrimSpace(code) == "" {
		return errors.New("fatura: SMS code is required")
	}
	if len(docs) == 0 {
		return errors.New("fatura: at least one document is required")
	}
	signingDocs := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		documentType := strings.TrimSpace(doc.DocumentType)
		if documentType == "" {
			documentType = document.Invoice.String()
		}
		signingDocs = append(signingDocs, map[string]any{
			"belgeNumarasi":     doc.DocumentNumber,
			"aliciVknTckn":      doc.BuyerTaxOrIdentityNumber,
			"aliciUnvanAdSoyad": doc.BuyerName,
			"belgeTarihi":       doc.Date,
			"belgeTuru":         documentType,
			"ettn":              doc.Ettn,
			"onayDurumu":        doc.ApprovalStatus,
		})
	}
	payload := struct {
		Sifre string           `json:"SIFRE"`
		Oid   string           `json:"OID"`
		Opr   int              `json:"OPR"`
		Data  []map[string]any `json:"DATA"`
	}{
		Sifre: code,
		Oid:   oid,
		Opr:   1,
		Data:  signingDocs,
	}
	data, err := c.runCommand(ctx, cmdSMSVerifySign, payload)
	if err != nil {
		return err
	}
	raw, err := decodeJSONMap(data)
	if err != nil {
		return &APIError{
			Op:       "SignDrafts",
			Command:  cmdSMSVerifySign.Name,
			PageName: cmdSMSVerifySign.Page,
			Message:  "SMS verification code was rejected or the invoices could not be signed.",
			Body:     truncateText(string(data), 2048),
			Err:      err,
		}
	}
	if resultValue(raw["sonuc"]) != "1" {
		return &APIError{
			Op:       "SignDrafts",
			Command:  cmdSMSVerifySign.Name,
			PageName: cmdSMSVerifySign.Page,
			Message:  "SMS verification code was rejected or the invoices could not be signed.",
			Body:     truncateText(string(data), 2048),
		}
	}
	return nil
}

// SignDraftsWithHSM signs draft documents with the portal's HSM signing
// command. The portal returns an error for accounts without a connected HSM
// device.
func (c *Client) SignDraftsWithHSM(ctx context.Context, docs []entity.Document) error {
	if len(docs) == 0 {
		return errors.New("fatura: at least one document is required")
	}
	rawDocs, err := rawDocuments(docs)
	if err != nil {
		return err
	}
	payload := struct {
		Imzalanacaklar []json.RawMessage `json:"imzalanacaklar"`
	}{Imzalanacaklar: rawDocs}
	_, err = c.runCommand(ctx, cmdInvoiceSignHSM, payload)
	return err
}

func rawDocuments(docs []entity.Document) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(docs))
	for i, doc := range docs {
		if raw := doc.RawJSON(); len(raw) > 0 {
			out = append(out, raw)
			continue
		}
		b, err := json.Marshal(doc)
		if err != nil {
			return nil, &APIError{
				Op:      "document payload",
				Message: fmt.Sprintf("encode document %d: %v", i, err),
				Err:     err,
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func decodeJSONMap(data json.RawMessage) (map[string]any, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("response is not a JSON object")
	}
	var raw map[string]any
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func resultValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	case int:
		return strconv.Itoa(v)
	case bool:
		if v {
			return "1"
		}
		return "0"
	default:
		return ""
	}
}

func dataText(data json.RawMessage) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var s string
	if json.Unmarshal(trimmed, &s) == nil {
		return s
	}
	return string(trimmed)
}

// extractDataString returns the first non-empty value for the given keys when
// the data field is plain text or an object.
func extractDataString(data json.RawMessage, keys ...string) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			return s
		}
		return ""
	}
	if trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if json.Unmarshal(trimmed, &obj) != nil {
			return ""
		}
		for _, key := range keys {
			if raw, ok := obj[key]; ok {
				var s string
				if json.Unmarshal(raw, &s) == nil && s != "" {
					return s
				}
			}
		}
	}
	return ""
}
