package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

var portalDefectPattern = regexp.MustCompile(`(?i)String index out of range`)

// GetDocument, portalda kayıtlı bir belgenin ayrıntılarını ham JSON olarak
// döner. Belge türü verilmezse fatura (document.Invoice) kullanılır.
func (c *Client) GetDocument(ctx context.Context, ettn string, docType ...document.Type) (json.RawMessage, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return nil, errors.New("fatura: ettn is required")
	}
	kind := document.Invoice
	if len(docType) > 0 {
		kind = docType[0]
	}
	cmd, err := getDocumentCommand(kind)
	if err != nil {
		return nil, err
	}
	return c.runCommand(ctx, cmd, struct {
		Ettn string `json:"ettn"`
	}{Ettn: ettn})
}

func getDocumentCommand(kind document.Type) (gibCommand, error) {
	switch kind {
	case document.Invoice:
		return cmdDraftGet, nil
	case document.ProducerReceipt:
		return cmdProducerReceiptGet, nil
	case document.SelfEmployedReceipt:
		return cmdSelfEmployedGet, nil
	default:
		return gibCommand{}, fmt.Errorf("fatura: unsupported document type %d", int(kind))
	}
}

// GetInvoice, faturanın detayını eşlenmiş InvoiceDetail olarak döner.
// Kalem tutarları oranlardan yeniden hesaplanır; belge toplamları öncelikle
// portalın kendi yanıtından okunur.
func (c *Client) GetInvoice(ctx context.Context, ettn string) (entity.InvoiceDetail, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return entity.InvoiceDetail{}, errors.New("fatura: ettn is required")
	}
	data, err := c.runCommand(ctx, cmdDraftGet, struct {
		Ettn string `json:"ettn"`
	}{Ettn: ettn})
	if err != nil {
		return entity.InvoiceDetail{}, err
	}
	detail, err := entity.DecodeInvoiceDetail(data, ettn)
	if err != nil {
		return entity.InvoiceDetail{}, &APIError{
			Op:       "GetInvoice",
			Command:  cmdDraftGet.Name,
			PageName: cmdDraftGet.Page,
			Body:     truncateText(string(data), 2048),
			Err:      fmt.Errorf("decode invoice detail: %w", err),
		}
	}
	return detail, nil
}

// GetProducerReceipt, müstahsil makbuzunun detayını döner. Tutarlar portalın
// kaydından okunur, yeniden hesaplanmaz.
func (c *Client) GetProducerReceipt(ctx context.Context, ettn string) (entity.ProducerReceiptDetail, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return entity.ProducerReceiptDetail{}, errors.New("fatura: ettn is required")
	}
	data, err := c.runCommand(ctx, cmdProducerReceiptGet, struct {
		Ettn string `json:"ettn"`
	}{Ettn: ettn})
	if err != nil {
		return entity.ProducerReceiptDetail{}, err
	}
	detail, err := entity.DecodeProducerReceiptDetail(data, ettn)
	if err != nil {
		return entity.ProducerReceiptDetail{}, &APIError{
			Op:       "GetProducerReceipt",
			Command:  cmdProducerReceiptGet.Name,
			PageName: cmdProducerReceiptGet.Page,
			Body:     truncateText(string(data), 2048),
			Err:      fmt.Errorf("decode producer receipt detail: %w", err),
		}
	}
	return detail, nil
}

// GetSelfEmployedReceipt, serbest meslek makbuzunun detayını döner. Kalem
// tutarları oranlardan yeniden hesaplanır; belge toplamları portalın
// kaydından okunur.
func (c *Client) GetSelfEmployedReceipt(ctx context.Context, ettn string) (entity.SelfEmployedReceiptDetail, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return entity.SelfEmployedReceiptDetail{}, errors.New("fatura: ettn is required")
	}
	data, err := c.runCommand(ctx, cmdSelfEmployedGet, struct {
		Ettn string `json:"ettn"`
	}{Ettn: ettn})
	if err != nil {
		return entity.SelfEmployedReceiptDetail{}, err
	}
	detail, err := entity.DecodeSelfEmployedReceiptDetail(data, ettn)
	if err != nil {
		return entity.SelfEmployedReceiptDetail{}, &APIError{
			Op:       "GetSelfEmployedReceipt",
			Command:  cmdSelfEmployedGet.Name,
			PageName: cmdSelfEmployedGet.Page,
			Body:     truncateText(string(data), 2048),
			Err:      fmt.Errorf("decode self-employed receipt detail: %w", err),
		}
	}
	return detail, nil
}

// GetDocumentHTML, portalın ürettiği HTML görünümünü döner. Fatura ve
// müstahsil makbuzunda çalışır; Serbest Meslek Makbuzunda portal bir Java
// istisnası sızdırır ve bu hata ErrPortalDefect taşıyan *APIError'a çevrilir.
// onayDurumu ApprovalApproved veya ApprovalNotApproved olmalıdır.
func (c *Client) GetDocumentHTML(ctx context.Context, ettn, onayDurumu string) (string, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return "", errors.New("fatura: ettn is required")
	}
	if err := validateApprovalStatus(onayDurumu); err != nil {
		return "", err
	}
	data, err := c.runCommand(ctx, cmdInvoiceHTML, struct {
		Ettn       string `json:"ettn"`
		OnayDurumu string `json:"onayDurumu"`
	}{Ettn: ettn, OnayDurumu: onayDurumu})
	if err != nil {
		if apiErr, ok := err.(*APIError); ok && portalDefectPattern.MatchString(apiErr.Message) {
			return "", newPortalDefectError(ettn, apiErr)
		}
		return "", err
	}
	var html string
	if err := json.Unmarshal(data, &html); err != nil {
		return "", &APIError{
			Op:       "GetDocumentHTML",
			Command:  cmdInvoiceHTML.Name,
			PageName: cmdInvoiceHTML.Page,
			Message:  "portal did not return an HTML string",
			Body:     truncateText(string(data), 2048),
			Err:      err,
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(html), "<") && portalDefectPattern.MatchString(html) {
		return "", newPortalDefectError(ettn, &APIError{
			Op:       "GetDocumentHTML",
			Command:  cmdInvoiceHTML.Name,
			PageName: cmdInvoiceHTML.Page,
			Message:  html,
		})
	}
	return html, nil
}

func newPortalDefectError(ettn string, cause *APIError) *APIError {
	message := fmt.Sprintf(
		"Portal, %s belgesinin HTML gösteriminde bir iç hata (Java istisnası) döndürdü: %q. "+
			"Portal bu metni iki farklı durumda üretir ve hangisi olduğunu söylemez: "+
			"(1) ETTN portalda bulunamadı ya da biçimi hatalı; (2) ETTN bir Serbest Meslek Makbuzuna ait — "+
			"portalın SMM HTML gösterimi bozuktur, fatura ve müstahsil makbuzunda aynı komut çalışır. "+
			"Önce ETTN'i doğrulayın; doğruysa belge SMM olabilir: veriler için GetSelfEmployedReceipt(ettn), "+
			"basılabilir resmi PDF için DownloadDocument(ettn, onayDurumu, document.SelfEmployedReceipt) kullanın.",
		ettn, cause.Message,
	)
	return &APIError{
		Op:            "GetDocumentHTML",
		Command:       cmdInvoiceHTML.Name,
		PageName:      cmdInvoiceHTML.Page,
		Code:          cause.Code,
		Message:       message,
		Kind:          "portal-defect",
		PortalMessage: cause.Message,
		Body:          cause.Body,
		Err:           ErrPortalDefect,
	}
}

// DownloadDocument, belgeyi portalın indirme uç noktasından ham bayt olarak
// indirir. Belge türü verilmezse FATURA kabul edilir. Fatura ve müstahsil
// makbuzu ZIP (PK), serbest meslek makbuzu doğrudan PDF (%PDF) döner.
// Portalın content-type başlığı yanıltıcıdır ve kullanılmaz; format sihirli
// baytlardan anlaşılır. onayDurumu ApprovalApproved veya
// ApprovalNotApproved olmalıdır.
func (c *Client) DownloadDocument(ctx context.Context, ettn, onayDurumu string, docType ...document.Type) ([]byte, error) {
	ettn = strings.TrimSpace(ettn)
	if ettn == "" {
		return nil, errors.New("fatura: ettn is required")
	}
	if err := validateApprovalStatus(onayDurumu); err != nil {
		return nil, err
	}
	kind := document.Invoice
	if len(docType) > 0 {
		kind = docType[0]
	}
	switch kind {
	case document.Invoice, document.ProducerReceipt, document.SelfEmployedReceipt:
	default:
		return nil, fmt.Errorf("fatura: unsupported document type %d", int(kind))
	}
	belgeTip := kind.String()

	raw, err := c.downloadRaw(ctx, ettn, belgeTip, onayDurumu)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, emptyDocumentError(ettn, belgeTip, onayDurumu, nil)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, emptyDocumentError(ettn, belgeTip, onayDurumu, nil)
	}
	if trimmed[0] == '{' {
		if apiErr := documentJSONError(raw); apiErr != nil {
			if isSessionErrorText(apiErr.Message) {
				apiErr.Err = ErrSessionExpired
				c.clearToken()
			}
			return nil, apiErr
		}
		return nil, &APIError{
			Op:      "DownloadDocument",
			Command: downloadCommand,
			Message: "portal returned JSON instead of a document body",
			Body:    truncateText(string(raw), 1024),
		}
	}
	if bytes.HasPrefix(trimmed, []byte("PK")) || bytes.HasPrefix(trimmed, []byte("%PDF")) {
		return raw, nil
	}
	return nil, &APIError{
		Op:      "DownloadDocument",
		Command: downloadCommand,
		Message: fmt.Sprintf("portal returned an unexpected document body for belgeTip=%q (expected ZIP/PK or PDF/%%PDF); ETTN veya onay durumu hatalı olabilir", belgeTip),
		Body:    truncateText(string(raw), 256),
	}
}

func emptyDocumentError(ettn, belgeTip, onayDurumu string, cause error) *APIError {
	return &APIError{
		Op:      "DownloadDocument",
		Command: downloadCommand,
		Message: fmt.Sprintf(
			"portal boş bir belge yanıtı döndürdü (HTTP 200, 0 bayt): belge türü (belgeTip=%q) belgenin gerçek türüyle uyuşmuyor, ETTN (%s) hatalı veya onay durumu (%q) yanlış olabilir; makbuzlar için doğru document.Type değerini kullanın",
			belgeTip, ettn, onayDurumu,
		),
		Err: cause,
	}
}

func documentJSONError(raw []byte) *APIError {
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil
	}
	text := ""
	code := env.errorCode()
	if messages := env.messages(); len(messages) > 0 {
		text = messagesText(messages)
	}
	if msg := dataErrorText(env.Data); text == "" && msg != "" {
		text = msg
	}
	if code == "" && text == "" {
		if msg := dataErrorText(raw); msg != "" {
			text = msg
		}
	}
	if code == "" && text == "" {
		return nil
	}
	if text == "" {
		text = "portal returned an error"
	}
	return &APIError{
		Op:       "DownloadDocument",
		Command:  downloadCommand,
		Code:     firstNonEmpty(parsePortalErrorCode(text), code),
		Message:  text,
		Messages: env.messages(),
		Body:     truncateText(string(raw), 4096),
	}
}

func (c *Client) downloadRaw(ctx context.Context, ettn, belgeTip, onayDurumu string) ([]byte, error) {
	token := c.Token()
	if token == "" {
		return nil, ErrNotLoggedIn
	}
	query := url.Values{}
	query.Set("token", token)
	query.Set("ettn", ettn)
	query.Set("belgeTip", belgeTip)
	query.Set("onayDurumu", onayDurumu)
	query.Set("cmd", downloadCommand)
	return c.request(ctx, http.MethodGet, pathDownload, query, nil, "", "*/*", "DownloadDocument", downloadCommand, "", true)
}

func validateApprovalStatus(status string) error {
	switch status {
	case ApprovalApproved, ApprovalNotApproved:
		return nil
	default:
		return fmt.Errorf("fatura: onayDurumu must be %q or %q, got %q", ApprovalApproved, ApprovalNotApproved, status)
	}
}
