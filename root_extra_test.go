package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestOptionsAndEnvironmentStrings(t *testing.T) {
	if Production.String() != "production" || Test.String() != "test" {
		t.Errorf("environment strings = %q %q", Production.String(), Test.String())
	}
	customHTTP := &http.Client{}
	c := NewClient(WithHTTPClient(customHTTP), WithUserAgent("my-agent"))
	if c.httpClient != customHTTP || c.userAgent != "my-agent" {
		t.Errorf("options not applied: %#v", c)
	}
	// Nil logger func and nil client logger are safe no-ops.
	var fn LoggerFunc
	fn.Log(LogEntry{})
	var nilLogger LoggerFunc
	c = NewClient(WithLogger(nilLogger))
	c.log(LogEntry{Event: "noop"})
}

func TestRootHelperEdgeCases(t *testing.T) {
	values := map[string]any{
		"string": "x",
		"number": float64(2),
		"bool":   true,
		"nil":    nil,
	}
	for field, value := range values {
		got := resultValue(value)
		switch field {
		case "string":
			if got != "x" {
				t.Errorf("resultValue(string) = %q", got)
			}
		case "number":
			if got != "2" {
				t.Errorf("resultValue(number) = %q", got)
			}
		case "bool":
			if got != "1" {
				t.Errorf("resultValue(bool true) = %q", got)
			}
		case "nil":
			if got != "" {
				t.Errorf("resultValue(nil) = %q", got)
			}
		}
	}
	if got := resultValue(json.Number("3")); got != "3" {
		t.Errorf("resultValue(json.Number) = %q", got)
	}
	if got := resultValue(float64(1.5)); got != "1.5" {
		t.Errorf("resultValue(1.5) = %q", got)
	}
	if got := resultValue(false); got != "0" {
		t.Errorf("resultValue(false) = %q", got)
	}

	if got := extractDataString(json.RawMessage(`"plain"`), "x"); got != "plain" {
		t.Errorf("extractDataString string = %q", got)
	}
	if got := extractDataString(json.RawMessage(`{"x":"v"}`), "x"); got != "v" {
		t.Errorf("extractDataString object = %q", got)
	}
	if got := extractDataString(json.RawMessage(`not-json`), "x"); got != "" {
		t.Errorf("extractDataString invalid = %q", got)
	}
	if got := extractDataString(json.RawMessage(`null`), "x"); got != "" {
		t.Errorf("extractDataString null = %q", got)
	}
	if got := dataText(json.RawMessage(`"s"`)); got != "s" {
		t.Errorf("dataText string = %q", got)
	}
	if got := dataText(json.RawMessage(`null`)); got != "" {
		t.Errorf("dataText null = %q", got)
	}
	if got := dataText(json.RawMessage(`{"a":1}`)); got != `{"a":1}` {
		t.Errorf("dataText object = %q", got)
	}
	if _, err := decodeJSONMap(json.RawMessage(`not-json`)); err == nil {
		t.Fatal("expected decodeJSONMap error")
	}
	if _, err := decodeJSONMap(json.RawMessage(`[]`)); err == nil {
		t.Fatal("expected decodeJSONMap non-object error")
	}
	if got := payloadString(map[string]any{"k": 1}, "k"); got != "" {
		t.Errorf("payloadString non-string = %q", got)
	}
	if got := buyerNameHint("", " Ali ", " Yılmaz "); got != "Ali Yılmaz" {
		t.Errorf("buyerNameHint = %q", got)
	}
	if got := buyerNameHint("  Firma A.Ş. ", "Ali", "Veli"); got != "Firma A.Ş." {
		t.Errorf("buyerNameHint with title = %q", got)
	}
	if got := joinName("", ""); got != "" {
		t.Errorf("joinName empty = %q", got)
	}

	docs, err := rawDocuments([]entity.Document{{Ettn: "e1"}})
	if err != nil || len(docs) != 1 || !strings.Contains(string(docs[0]), `"ettn":"e1"`) {
		t.Errorf("rawDocuments = %s, %v", docs, err)
	}

	for _, tc := range []struct {
		name    string
		payload any
		want    string
	}{
		{"bytes", []byte(`{"b":2}`), `{"b":2}`},
		{"empty bytes", []byte(""), "{}"},
		{"null bytes", []byte("null"), "{}"},
		{"json string", `{"s":1}`, `{"s":1}`},
		{"empty string", "", "{}"},
		{"blank string", "   ", "{}"},
		{"null string", "null", "{}"},
		{"null raw", json.RawMessage("null"), "{}"},
		{"nil", nil, "{}"},
		{"struct", struct {
			A int `json:"a"`
		}{A: 3}, `{"a":3}`},
	} {
		got, err := marshalJP(tc.payload)
		if err != nil || got != tc.want {
			t.Errorf("marshalJP(%s) = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := marshalJP([]byte("bad")); err == nil {
		t.Error("expected invalid bytes JSON error")
	}
	if _, err := marshalJP("bad-json"); err == nil {
		t.Error("expected invalid string JSON error")
	}
	if _, err := marshalJP(make(chan int)); err == nil {
		t.Error("expected marshal error for channel")
	}

	if got := dataErrorText(json.RawMessage(`{"hata":123}`)); got != "" {
		t.Errorf("dataErrorText non-string = %q", got)
	}
	if got := dataErrorText(json.RawMessage(`{"hata":"x"}`)); got != "x" {
		t.Errorf("dataErrorText = %q", got)
	}
	if got := dataErrorText(json.RawMessage(`invalid`)); got != "" {
		t.Errorf("dataErrorText invalid = %q", got)
	}
	if got := rowErrorText([]byte(`{"error":"e"}`)); got != "e" {
		t.Errorf("rowErrorText error = %q", got)
	}
	if got := rowErrorText([]byte(`{"hata":0}`)); got != "" {
		t.Errorf("rowErrorText zero = %q", got)
	}
	if got := rowErrorText([]byte(`invalid`)); got != "" {
		t.Errorf("rowErrorText invalid = %q", got)
	}
	if got := rowErrorText([]byte(`"x"`)); got != "" {
		t.Errorf("rowErrorText string = %q", got)
	}

	var parsed apiMessage
	for _, input := range []string{`null`, `"text"`, `{"type":"7","text":"t"}`, `123`} {
		if err := parsed.UnmarshalJSON([]byte(input)); err != nil {
			t.Errorf("apiMessage.UnmarshalJSON(%s): %v", input, err)
		}
	}
	if got := messagesText([]Message{{Type: "7", Text: " a "}, {Text: ""}}); got != "a" {
		t.Errorf("messagesText = %q", got)
	}

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{`""`, ""}, {`null`, ""}, {`false`, ""}, {`0`, ""}, {`"0"`, ""}, {`"false"`, ""},
		{`"1"`, "1"}, {`1`, "1"}, {`true`, "1"}, {`"x"`, "x"},
	} {
		env := &apiEnvelope{Error: json.RawMessage(tc.raw)}
		if got := env.errorCode(); got != tc.want {
			t.Errorf("errorCode(%s) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	if got := rawMessageText(json.RawMessage(`null`)); got != "" {
		t.Errorf("rawMessageText null = %q", got)
	}
	if got := rawMessageText(json.RawMessage(`" text "`)); got != "text" {
		t.Errorf("rawMessageText string = %q", got)
	}
	if got := rawMessageText(json.RawMessage(`42`)); got != "42" {
		t.Errorf("rawMessageText number = %q", got)
	}
	if got := rawMessageText(json.RawMessage(`{}`)); got != "" {
		t.Errorf("rawMessageText object = %q", got)
	}
	if got := parsePortalErrorCode("failed. Hata kodu: 2-1173"); got != "2-1173" {
		t.Errorf("parsePortalErrorCode = %q", got)
	}
	if got := parsePortalErrorCode("no code"); got != "" {
		t.Errorf("parsePortalErrorCode no code = %q", got)
	}
	if got := firstNonEmpty("", " ", "x", "y"); got != "x" {
		t.Errorf("firstNonEmpty = %q", got)
	}
	if got := truncateText("abcdef", 3); got != "abc..." {
		t.Errorf("truncateText = %q", got)
	}
	if got := truncateText("abc", 10); got != "abc" {
		t.Errorf("truncateText short = %q", got)
	}

	if got := redactRequestError(nil); got != nil {
		t.Errorf("redactRequestError(nil) = %v", got)
	}
	plain := redactRequestError(errors.New("failed token=abc&x=1"))
	if plain == nil || strings.Contains(plain.Error(), "abc") || !strings.Contains(plain.Error(), "token=***") {
		t.Errorf("redactRequestError plain = %v", plain)
	}
	if got := redactRequestError(errors.New("no secret")); got == nil || got.Error() != "no secret" {
		t.Errorf("redactRequestError normal = %v", got)
	}
	urlErr := redactRequestError(&url.Error{Op: "Get", URL: "https://example.test/download?token=secret&x=1", Err: errors.New("boom")})
	if strings.Contains(urlErr.Error(), "secret") {
		t.Errorf("redactRequestError url leaked secret: %v", urlErr)
	}

	var nilAmb *AmbiguousResultError
	if nilAmb.Error() != "<nil>" || nilAmb.Unwrap() != nil {
		t.Error("nil AmbiguousResultError methods unexpected")
	}
	if (&AmbiguousResultError{}).Error() == "" || (&AmbiguousResultError{Cause: errors.New("x")}).Unwrap() == nil {
		t.Error("AmbiguousResultError defaults unexpected")
	}
	var nilAPI *APIError
	if nilAPI.Error() != "<nil>" || nilAPI.Unwrap() != nil {
		t.Error("nil APIError methods unexpected")
	}
	apiErr := &APIError{Op: "op", Command: "cmd", PageName: "page", CallID: "id", Attempts: 2, StatusCode: 500, Code: "c", Message: "m", Err: ErrSessionExpired}
	if s := apiErr.Error(); !strings.Contains(s, "HTTP 500") || !strings.Contains(s, "code c") || !strings.Contains(s, "session expired") {
		t.Errorf("APIError.Error() = %q", s)
	}
	if s := (&APIError{Command: "cmd", Message: "m", Err: ErrPortalBusy}).Error(); !strings.Contains(s, "portal busy") {
		t.Errorf("busy APIError.Error() = %q", s)
	}
	if s := (&APIError{Command: "cmd", Message: "m", Err: ErrPortalDefect}).Error(); !strings.Contains(s, "portal defect") {
		t.Errorf("defect APIError.Error() = %q", s)
	}
	if s := (&APIError{Command: "cmd", Err: errors.New("cause")}).Error(); !strings.Contains(s, "cause") {
		t.Errorf("cause APIError.Error() = %q", s)
	}
	if s := (&APIError{Kind: "portal-defect", Message: "defect"}).Error(); s != "fatura: defect" {
		t.Errorf("portal-defect APIError.Error() = %q", s)
	}
	if withCallID(nil, "id") != nil || withCallID(errors.New("x"), "id").Error() != "x" {
		t.Error("withCallID edge cases failed")
	}
	apiWith := &APIError{Message: "m", Attempts: 0}
	withCallID(apiWith, "cid")
	if apiWith.CallID != "cid" || apiWith.Attempts != 1 {
		t.Errorf("withCallID did not fill fields: %#v", apiWith)
	}
}

func TestDecodeDocumentListBranches(t *testing.T) {
	cmd := cmdDraftList
	doc := `{"ettn":"e1","belgeNumarasi":"N1","belgeTarihi":"03-09-2026","belgeTuru":"FATURA","onayDurumu":"Onaylanmadı"}`
	for _, body := range []string{
		`[` + doc + `]`,
		`"` + strings.ReplaceAll(`[`+doc+`]`, `"`, `\"`) + `"`,
		`{"content":[` + doc + `]}`,
		`{"list":[` + doc + `]}`,
		`{"items":[` + doc + `]}`,
	} {
		docs, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(body))
		if err != nil || len(docs) != 1 || docs[0].Ettn != "e1" {
			t.Errorf("decodeDocumentList(%s) = %#v, %v", body, docs, err)
		}
	}
	if docs, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`null`)); err != nil || len(docs) != 0 {
		t.Errorf("decodeDocumentList(null) = %#v, %v", docs, err)
	}
	if docs, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`""`)); err != nil || len(docs) != 0 {
		t.Errorf("decodeDocumentList(empty string) = %#v, %v", docs, err)
	}
	if _, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`[invalid`)); err == nil {
		t.Error("expected malformed array error")
	}
	if _, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`["not-an-object"]`)); err == nil {
		t.Error("expected invalid document row error")
	}
	if _, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`[{"hata":"row error"}]`)); err == nil {
		t.Error("expected row error")
	}
	if _, err := (&Client{}).decodeDocumentList(cmd, json.RawMessage(`"not-json"`)); err == nil {
		t.Error("expected unexpected list response error")
	}
}

func TestGetDocumentInvalidPayloadErrors(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case cmdDraftGet.Name, cmdProducerReceiptGet.Name, cmdSelfEmployedGet.Name:
			return dispatchOK("not-an-object")
		case cmdInvoiceHTML.Name:
			return dispatchOK(123)
		default:
			return dispatchError("unexpected")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	if _, err := client.GetInvoice(context.Background(), "e"); err == nil {
		t.Error("expected GetInvoice decode error")
	}
	if _, err := client.GetProducerReceipt(context.Background(), "e"); err == nil {
		t.Error("expected GetProducerReceipt decode error")
	}
	if _, err := client.GetSelfEmployedReceipt(context.Background(), "e"); err == nil {
		t.Error("expected GetSelfEmployedReceipt decode error")
	}
	if _, err := client.GetDocumentHTML(context.Background(), "e", ApprovalApproved); err == nil {
		t.Error("expected HTML non-string error")
	}
}
