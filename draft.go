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
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

// CreateDraft, portalda yeni bir taslak belge oluşturur ve portalın atadığı
// ETTN'yi çözer. model şu tiplerden biri olmalıdır:
//
//   - *entity.Invoice (veya entity.Invoice)
//   - *entity.ProducerReceipt (veya entity.ProducerReceipt)
//   - *entity.SelfEmployedReceipt (veya entity.SelfEmployedReceipt)
//
// Girdi portala gönderilmeden önce doğrulanır ve tutarlar kuruş
// hassasiyetinde hesaplanır. Portal ETTN'yi kendisi üretir; payload'da
// ETTN/UUID gönderilmez. Bu yüzden oluşturma öncesi ve sonrası taslak listesi
// alınır ve yeni kayıt anlık görüntü farkıyla bulunur. Aynı istemci üzerinden
// gelen eşzamanlı oluşturmalar sıraya sokulur.
//
// Oluşturma komutu (mutasyon) ASLA otomatik tekrar denenmez; ağ hatasında
// taslak oluşmuş olabilir. Fark tek bir kayda inmezse belge büyük olasılıkla
// oluşmuştur ve *AmbiguousResultError (errors.Is(err, ErrAmbiguousResult))
// döner; tekrar denemek yerine Candidates/ListDrafts üzerinden kontrol edin.
func (c *Client) CreateDraft(ctx context.Context, model any) (*entity.CreatedDocument, error) {
	spec, err := buildCreateSpec(model)
	if err != nil {
		return nil, err
	}
	return c.createAndResolve(ctx, spec)
}

// CreateInvoice, CreateDraft'ın faturalar için tip güvenli kısayoludur.
func (c *Client) CreateInvoice(ctx context.Context, invoice *entity.Invoice) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, invoice)
}

// CreateProducerReceipt, CreateDraft'ın müstahsil makbuzları için tip
// güvenli kısayoludur.
func (c *Client) CreateProducerReceipt(ctx context.Context, receipt *entity.ProducerReceipt) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, receipt)
}

// CreateSelfEmployedReceipt, CreateDraft'ın serbest meslek makbuzları için
// tip güvenli kısayoludur.
func (c *Client) CreateSelfEmployedReceipt(ctx context.Context, receipt *entity.SelfEmployedReceipt) (*entity.CreatedDocument, error) {
	return c.CreateDraft(ctx, receipt)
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
				// Liste satırındaki ad alanı SMM'de ad + soyad birleşimidir;
				// ünvan değildir.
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
			Message:  "belge tarihi çözümlenemedi: " + spec.dateText,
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
		return nil, err
	}

	afterDocs, err := c.ListDrafts(ctx, day, day, spec.listOpts...)
	if err != nil {
		return nil, &AmbiguousResultError{
			Command: spec.cmd.Name,
			Message: "belge oluşturma isteği kabul edildi ancak ETTN'yi doğrulamak için liste alınamadı; " +
				"belge portalda oluşmuş olabilir. Tekrar oluşturmadan önce ListDrafts ile kontrol edin.",
			Cause: err,
		}
	}
	return resolveCreatedDocument(spec, before, afterDocs)
}

func resolveCreatedDocument(spec createSpec, before map[string]struct{}, after []entity.Document) (*entity.CreatedDocument, error) {
	created := make([]entity.Document, 0, len(after))
	for _, row := range after {
		if _, existed := before[row.Ettn]; !existed {
			created = append(created, row)
		}
	}
	if len(created) == 1 {
		return createdDocumentFromRow(created[0], spec.dateText), nil
	}
	if len(created) == 0 {
		return nil, &AmbiguousResultError{
			Command: spec.cmd.Name,
			Message: "Belge oluşturulmuş olabilir ancak ETTN tekil olarak belirlenemedi: " +
				"listede yeni kayıt bulunamadı (portal listeyi gecikmeli güncelliyor olabilir). " +
				"Yanlış ETTN dönmemek için işlem durduruldu; tekrar oluşturmayın, ListDrafts ile kontrol edin.",
			Candidates: append([]entity.Document(nil), after...),
		}
	}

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
	return nil, &AmbiguousResultError{
		Command: spec.cmd.Name,
		Message: fmt.Sprintf(
			"Belge oluşturulmuş olabilir ancak ETTN tekil olarak belirlenemedi: %d yeni kayıt bulundu. "+
				"Yanlış ETTN dönmemek için işlem durduruldu; tekrar oluşturmayın, adayları inceleyin.",
			len(created),
		),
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

// CancelDraft, belirtilen tarihteki taslak listesinden ETTN'yi bulup
// Onaylanmadı durumundaki taslağı siler. Tarih verilmezse bugün aranır;
// dünkü/eski bir taslak için ilgili günü geçin. Portal silme için liste
// satırının tamamını beklediği için bu kolaylık yöntemi listeyi kendisi çeker.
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
	docs, err := c.ListDrafts(ctx, day, day)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if doc.Ettn == ettn {
			return c.DeleteDrafts(ctx, []entity.Document{doc}, reason)
		}
	}
	return &entity.ValidationError{
		Message: "Silinecek taslak aranan tarihte bulunamadı: " + ettn,
		Issues: []entity.ValidationIssue{{
			Path:    "ettn",
			Message: "Bulunamayan ETTN: " + ettn + " (tarih: " + day.Format("02/01/2006") + ")",
		}},
	}
}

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
