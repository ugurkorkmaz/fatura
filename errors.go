package fatura

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity"
)

var (
	// ErrNotLoggedIn, istemcinin geçerli bir oturum token'ı olmadığında döner.
	ErrNotLoggedIn = errors.New("fatura: not logged in")

	// ErrSessionExpired, portal oturumun sona erdiğini bildirdiğinde döner.
	// errors.Is(err, ErrSessionExpired) ile kontrol edilebilir.
	ErrSessionExpired = errors.New("fatura: session expired")

	// ErrUnsupportedModel, CreateDraft'a portalın desteklemediği bir belge
	// modeli verildiğinde döner.
	ErrUnsupportedModel = errors.New("fatura: unsupported draft model")

	// ErrPortalDefect, portalın kendi iç hatasını (ör. HTML gösterimindeki
	// Java istisnası) bildirdiğinde APIError ile birlikte döner.
	ErrPortalDefect = errors.New("fatura: portal defect")

	// ErrAmbiguousResult, oluşturma isteği başarılı görünmesine rağmen yeni
	// belgenin ETTN'si liste farkından tekil olarak belirlenemediğinde döner.
	// Belge portalda büyük olasılıkla oluşmuştur; isteği tekrar göndermeyin.
	ErrAmbiguousResult = errors.New("fatura: ambiguous result")
)

// AmbiguousResultError, belge oluşturulduktan sonra ETTN'nin anlık görüntü
// farkından tekil olarak çözülemediği durumu taşır. Belge portalda büyük
// olasılıkla oluşmuştur; tekrar Create çağırmak mükerrer belge üretebilir.
// Candidates, portal listesinden gelen aday satırlardır.
type AmbiguousResultError struct {
	Command    string
	Message    string
	Candidates []entity.Document
	Cause      error
}

func (e *AmbiguousResultError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message != "" {
		return e.Message
	}
	return "fatura: belge oluşturuldu ancak ETTN tekil olarak belirlenemedi"
}

func (e *AmbiguousResultError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.Cause != nil {
		return errors.Join(ErrAmbiguousResult, e.Cause)
	}
	return ErrAmbiguousResult
}

// Message, portalın hata yanıtındaki mesaj satırıdır.
type Message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// APIError, portalın veya HTTP katmanının döndürdüğü hataları taşır.
// Ağ hataları ve yanıt çözümleme hataları da bu tipte sarmalanır.
type APIError struct {
	Op            string
	Command       string
	PageName      string
	StatusCode    int
	Code          string
	Message       string
	Messages      []Message
	Body          string
	Kind          string
	PortalMessage string
	Err           error
}

func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Kind == "portal-defect" {
		return "fatura: " + e.Message
	}
	var b strings.Builder
	b.WriteString("fatura: ")
	if e.Op != "" {
		b.WriteString(e.Op)
	} else if e.Command != "" {
		b.WriteString(e.Command)
	} else {
		b.WriteString("request")
	}
	if e.StatusCode != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.StatusCode)
	}
	if e.Code != "" {
		fmt.Fprintf(&b, " [code %s]", e.Code)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Err != nil {
		if errors.Is(e.Err, ErrSessionExpired) {
			b.WriteString(": session expired")
		} else if errors.Is(e.Err, ErrPortalDefect) {
			b.WriteString(": portal defect")
		} else if e.Message == "" {
			b.WriteString(": ")
			b.WriteString(e.Err.Error())
		} else {
			b.WriteString(": ")
			b.WriteString(e.Err.Error())
		}
	}
	return b.String()
}

func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// apiMessage, portalın messages dizisindeki öğeleri hem düz metin hem de
// {"type":"...","text":"..."} nesnesi olarak okuyabilir.
type apiMessage struct {
	Type string
	Text string
}

func (m *apiMessage) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*m = apiMessage{}
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*m = apiMessage{Text: s}
		return nil
	}
	var raw struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		*m = apiMessage{Text: string(data)}
		return nil
	}
	*m = apiMessage{Type: raw.Type, Text: raw.Text}
	if m.Text == "" {
		var s string
		if json.Unmarshal(data, &s) == nil {
			m.Text = s
		}
	}
	return nil
}

type apiEnvelope struct {
	Token       string          `json:"token"`
	Data        json.RawMessage `json:"data"`
	Error       json.RawMessage `json:"error"`
	Messages    json.RawMessage `json:"messages"`
	RedirectURL string          `json:"redirectUrl"`
}

func decodeEnvelope(op, command, page string, body []byte) (*apiEnvelope, error) {
	var env apiEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, &APIError{
			Op:       op,
			Command:  command,
			PageName: page,
			Body:     truncateText(string(body), 4096),
			Err:      fmt.Errorf("decode response: %w", err),
		}
	}
	return &env, nil
}

func (e *apiEnvelope) messages() []Message {
	raw := bytes.TrimSpace(e.Messages)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	var parsed []apiMessage
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil
		}
	} else {
		var one apiMessage
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil
		}
		parsed = []apiMessage{one}
	}
	out := make([]Message, 0, len(parsed))
	for _, m := range parsed {
		if m.Text == "" && m.Type == "" {
			continue
		}
		out = append(out, Message{Type: m.Type, Text: m.Text})
	}
	return out
}

// errorCode, portal yanıtındaki error alanı gerçek bir hata belirtiyorsa
// kodunu döndürür; başarılı yanıtlarda boş döner.
func (e *apiEnvelope) errorCode() string {
	raw := strings.TrimSpace(string(e.Error))
	if raw == "" || raw == "null" || raw == "false" || raw == "0" {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" || trimmed == "0" || strings.EqualFold(trimmed, "false") {
				return ""
			}
			return trimmed
		}
		return raw
	}
	if raw == "true" {
		return "1"
	}
	if number, err := strconv.ParseFloat(raw, 64); err == nil && number == 0 {
		return ""
	}
	return raw
}

func messagesText(messages []Message) string {
	parts := make([]string, 0, len(messages))
	for _, m := range messages {
		if text := strings.TrimSpace(m.Text); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) envelopeError(cmd gibCommand, env *apiEnvelope, body []byte) *APIError {
	messages := env.messages()
	text := messagesText(messages)
	if text == "" {
		text = "portal returned an error"
	}
	apiErr := &APIError{
		Op:       cmd.Name,
		Command:  cmd.Name,
		PageName: cmd.Page,
		Code:     firstNonEmpty(parsePortalErrorCode(text), env.errorCode()),
		Message:  text,
		Messages: messages,
		Body:     truncateText(string(body), 4096),
	}
	if isSessionErrorText(text) {
		apiErr.Err = ErrSessionExpired
		c.clearToken()
	}
	return apiErr
}

func isSessionErrorText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "oturum") ||
		strings.Contains(lower, "session") ||
		strings.Contains(lower, "zaman aşımına uğradı")
}

// rawMessageText, bir JSON alanının anlamlı metin değerini döner. null,
// boş metin, false, 0 ve boş nesne/dizi "hata yok" sayılır.
func rawMessageText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var s string
	if json.Unmarshal(trimmed, &s) == nil {
		return strings.TrimSpace(s)
	}
	text := strings.TrimSpace(string(trimmed))
	switch text {
	case "", "false", "0", "{}", "[]":
		return ""
	}
	return text
}

// dataErrorText, başarılı görünen bir dispatch zarfının data alanında
// taşınan iş kuralı hatasını ({"hata":"..."}) bulur. Portal bazı iş
// hatalarını HTTP 200 ve error alanı olmadan bu biçimde döndürür.
func dataErrorText(data json.RawMessage) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(trimmed, &obj) != nil {
		return ""
	}
	raw, ok := obj["hata"]
	if !ok {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

// rowErrorText, liste yanıtındaki tek bir satırın hata nesnesi olup
// olmadığını kontrol eder. Bazı komutlar hata satırını doğrudan dizi
// içinde {"error":"..."} veya {"hata":"..."} olarak döndürür.
func rowErrorText(data []byte) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(trimmed, &obj) != nil {
		return ""
	}
	for _, key := range []string{"hata", "error"} {
		if raw, ok := obj[key]; ok {
			if text := rawMessageText(raw); text != "" {
				return text
			}
		}
	}
	return ""
}

var portalErrorCodePattern = regexp.MustCompile(`Hata kodu:\s*([\w-]+)`)

func parsePortalErrorCode(text string) string {
	match := portalErrorCodePattern.FindStringSubmatch(text)
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func commandMessageError(cmd gibCommand, body json.RawMessage, text string) *APIError {
	apiErr := &APIError{
		Op:       cmd.Name,
		Command:  cmd.Name,
		PageName: cmd.Page,
		Code:     parsePortalErrorCode(text),
		Message:  text,
		Body:     truncateText(string(body), 4096),
	}
	if isSessionErrorText(text) {
		apiErr.Err = ErrSessionExpired
	}
	return apiErr
}

func httpStatusError(op, command, page string, status int, body []byte) *APIError {
	apiErr := &APIError{
		Op:         op,
		Command:    command,
		PageName:   page,
		StatusCode: status,
		Body:       truncateText(string(body), 4096),
	}
	var env apiEnvelope
	if json.Unmarshal(body, &env) == nil {
		if code := env.errorCode(); code != "" {
			apiErr.Code = code
		}
		if msgs := env.messages(); len(msgs) > 0 {
			apiErr.Messages = msgs
			apiErr.Message = messagesText(msgs)
		}
	}
	if apiErr.Message != "" {
		if code := parsePortalErrorCode(apiErr.Message); code != "" {
			apiErr.Code = code
		}
	}
	if apiErr.Message == "" {
		snippet := strings.TrimSpace(string(body))
		if snippet != "" {
			apiErr.Message = "unexpected HTTP status; response: " + truncateText(snippet, 256)
		} else {
			apiErr.Message = "unexpected HTTP status"
		}
	}
	return apiErr
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
