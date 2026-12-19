package fatura

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ugurkorkmaz/fatura/entity"
)

var (
	// ErrNotLoggedIn is returned when the client does not have a valid session token.
	ErrNotLoggedIn = errors.New("fatura: not logged in")

	// ErrSessionExpired is returned when the portal reports that the session has ended.
	// It can be checked with errors.Is(err, ErrSessionExpired).
	ErrSessionExpired = errors.New("fatura: session expired")

	// ErrUnsupportedModel is returned when CreateDraft is given a document
	// model that the portal does not support.
	ErrUnsupportedModel = errors.New("fatura: unsupported draft model")

	// ErrPortalDefect is returned together with an APIError when the portal
	// reports its own internal error (e.g. a Java exception in the HTML view).
	ErrPortalDefect = errors.New("fatura: portal defect")

	// ErrAmbiguousResult is returned when the create request appears to have
	// succeeded, but the new document's ETTN could not be uniquely identified
	// from the list diff. The document was most likely created in the portal;
	// do not send the request again.
	ErrAmbiguousResult = errors.New("fatura: ambiguous result")

	// ErrPortalBusy is returned (wrapped in an APIError) when the portal reports
	// its density/rate-limit error ("Yoğunluk sebebiyle işlem tamamlanamadı",
	// error code 4). Business errors are not retried automatically.
	ErrPortalBusy = errors.New("fatura: portal busy")

	// ErrTimeout is returned (wrapped in an APIError) when a request attempt
	// exceeds the client timeout or the caller's context deadline. The
	// underlying cause still matches context.DeadlineExceeded.
	ErrTimeout = errors.New("fatura: request timed out")

	// ErrCanceled is returned (wrapped in an APIError) when the caller's
	// context is canceled before or during a request. The underlying cause
	// still matches context.Canceled.
	ErrCanceled = errors.New("fatura: request canceled")
)

// AmbiguousResultError carries the situation where the ETTN could not be
// uniquely resolved from the snapshot diff after the document was created. The
// document was most likely created in the portal; calling Create again may
// produce a duplicate document. Candidates are the candidate rows from the
// portal list.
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
	return "fatura: document was created but the ETTN could not be uniquely determined"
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

// Message is a message line from the portal's error response.
type Message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// APIError carries errors returned by the portal or the HTTP layer.
// Network errors and response decoding errors are also wrapped in this type.
type APIError struct {
	Op            string
	Command       string
	PageName      string
	CallID        string
	Attempts      int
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
		} else if errors.Is(e.Err, ErrPortalBusy) {
			b.WriteString(": portal busy")
		} else if errors.Is(e.Err, ErrTimeout) {
			b.WriteString(": request timed out")
		} else if errors.Is(e.Err, ErrCanceled) {
			b.WriteString(": request canceled")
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

// apiMessage can read items in the portal's messages array both as plain text
// and as {"type":"...","text":"..."} objects.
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
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, &APIError{
			Op:       op,
			Command:  command,
			PageName: page,
			Body:     truncateText(string(body), 4096),
			Err:      errors.New("decode response: expected a JSON object"),
		}
	}
	var env apiEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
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
		out = append(out, Message(m))
	}
	return out
}

// errorCode returns the code if the error field in the portal response indicates
// a real error; it returns an empty string for successful responses.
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
	return applyPortalErrorClass(apiErr)
}

func isSessionErrorText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "oturum") ||
		strings.Contains(lower, "session") ||
		strings.Contains(lower, "zaman aşımına uğradı")
}

// rawMessageText returns the meaningful text value of a JSON field. null, an
// empty string, false, 0, and an empty object/array are considered "no error".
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

// dataErrorText finds a business-rule error ({"hata":"..."}) carried in the
// data field of an otherwise successful-looking dispatch envelope. The portal
// returns some business errors this way with HTTP 200 and no error field.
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

// rowErrorText checks whether a single row in a list response is an error
// object. Some commands return the error row directly inside the array as
// {"error":"..."} or {"hata":"..."}.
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
	return applyPortalErrorClass(apiErr)
}

// applyPortalErrorClass classifies known portal business errors without
// overwriting an existing session/defect classification.
func applyPortalErrorClass(apiErr *APIError) *APIError {
	if apiErr == nil || apiErr.Kind != "" || apiErr.Err != nil {
		return apiErr
	}
	busy := apiErr.Code == "4" ||
		strings.Contains(apiErr.Message, "Yoğunluk sebebiyle işlem tamamlanamadı") ||
		strings.Contains(apiErr.Message, "Hata kodu: 4")
	if busy {
		apiErr.Kind = "portal-busy"
		apiErr.Err = ErrPortalBusy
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
	return applyPortalErrorClass(apiErr)
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 0 {
		return "..."
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}
