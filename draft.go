package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity"
)

// CreateDraft, portalda yeni bir taslak belge oluşturur. model şu tiplerden
// biri olmalıdır:
//
//   - *entity.Invoice (veya entity.Invoice)
//   - *entity.ProducerReceipt (veya entity.ProducerReceipt)
//   - *entity.SelfEmployedReceipt (veya entity.SelfEmployedReceipt)
//
// Girdi portala gönderilmeden önce doğrulanır ve tutarlar kuruş
// hassasiyetinde hesaplanır. Portal ETTN'yi kendisi üretir; payload'da
// ETTN/UUID gönderilmez. Oluşan taslağın ETTN'sini bulmak için ListDrafts
// kullanın.
//
// Bu çağrı asla otomatik tekrar denenmez; ağ hatasında taslak oluşmuş
// olabilir. Tekrar göndermeden önce portalı kontrol edin.
func (c *Client) CreateDraft(ctx context.Context, model any) error {
	var (
		cmd     gibCommand
		payload map[string]any
		err     error
	)
	switch v := model.(type) {
	case *entity.Invoice:
		if v == nil {
			return errors.New("fatura: invoice is required")
		}
		cmd = cmdInvoiceCreate
		payload, err = v.PortalPayload()
	case entity.Invoice:
		cmd = cmdInvoiceCreate
		payload, err = v.PortalPayload()
	case *entity.ProducerReceipt:
		if v == nil {
			return errors.New("fatura: producer receipt is required")
		}
		cmd = cmdProducerReceiptCreate
		payload, err = v.PortalPayload()
	case entity.ProducerReceipt:
		cmd = cmdProducerReceiptCreate
		payload, err = v.PortalPayload()
	case *entity.SelfEmployedReceipt:
		if v == nil {
			return errors.New("fatura: self-employed receipt is required")
		}
		cmd = cmdSelfEmployedCreate
		payload, err = v.PortalPayload()
	case entity.SelfEmployedReceipt:
		cmd = cmdSelfEmployedCreate
		payload, err = v.PortalPayload()
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedModel, model)
	}
	if err != nil {
		return err
	}
	_, err = c.runCommand(ctx, cmd, payload)
	return err
}

// CreateInvoice, CreateDraft'ın faturalar için tip güvenli kısayoludur.
func (c *Client) CreateInvoice(ctx context.Context, invoice *entity.Invoice) error {
	return c.CreateDraft(ctx, invoice)
}

// CreateProducerReceipt, CreateDraft'ın müstahsil makbuzları için tip
// güvenli kısayoludur.
func (c *Client) CreateProducerReceipt(ctx context.Context, receipt *entity.ProducerReceipt) error {
	return c.CreateDraft(ctx, receipt)
}

// CreateSelfEmployedReceipt, CreateDraft'ın serbest meslek makbuzları için
// tip güvenli kısayoludur.
func (c *Client) CreateSelfEmployedReceipt(ctx context.Context, receipt *entity.SelfEmployedReceipt) error {
	return c.CreateDraft(ctx, receipt)
}

// DeleteDrafts, listeden alınan taslak belgeleri portalda siler. Portal silme
// için yalnızca ETTN değil, ListDrafts yanıtındaki tam belge nesnelerini
// bekler; bu yüzden belgeleri listeden alıp doğrudan bu metoda verin.
//
// İmzalanmış belgeler silinemez; yalnızca Onaylanmadı durumundaki taslaklar
// silinebilir.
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

var deleteCountPattern = regexp.MustCompile(`^\s*(\d+)\s+fatura`)

// GetSMSPhone, portalda kayıtlı SMS onay telefon numarasını döner.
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

// SendSMSCode, belirtilen telefon numarasına imza doğrulama SMS'i gönderir ve
// sonraki adımda kullanılacak OID değerini döner.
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

// SignDrafts, SMS ile gönderilen doğrulama kodunu kullanarak taslak
// belgeleri imzalar. oid, SendSMSCode tarafından dönen değerdir. Portal
// başarıyı data.sonuc == "1" ile bildirir; başka her değer hata sayılır.
//
// Bu çağrı asla otomatik tekrar denenmez; imzalama belgeyi finansal kayda
// dönüştürür ve tekrar denemek ikinci bir imzalama riski taşır.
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
		signingDocs = append(signingDocs, map[string]any{
			"belgeNumarasi":     doc.DocumentNumber,
			"aliciVknTckn":      doc.BuyerTaxOrIdentityNumber,
			"aliciUnvanAdSoyad": doc.BuyerName,
			"belgeTarihi":       doc.Date,
			"belgeTuru":         "FATURA",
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
			Message:  "SMS doğrulama kodu reddedildi veya faturalar imzalanamadı.",
			Body:     truncateText(string(data), 2048),
			Err:      err,
		}
	}
	if resultValue(raw["sonuc"]) != "1" {
		return &APIError{
			Op:       "SignDrafts",
			Command:  cmdSMSVerifySign.Name,
			PageName: cmdSMSVerifySign.Page,
			Message:  "SMS doğrulama kodu reddedildi veya faturalar imzalanamadı.",
			Body:     truncateText(string(data), 2048),
		}
	}
	return nil
}

// SignDraftsWithHSM, taslak belgeleri portalın HSM imza komutuyla imzalar.
// HSM cihazı bağlı olmayan hesaplarda portal hata döndürür.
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

// extractDataString, data alanı düz metin ya da nesne ise verilen anahtarların
// ilk dolu değerini döner.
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
