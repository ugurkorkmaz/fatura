package fatura

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzMarshalJP(f *testing.F) {
	for _, seed := range []string{"", "{}", `{"a":1}`, "[]", `"x"`, "not-json", "null"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		out, err := marshalJP(input)
		if err != nil {
			return
		}
		if strings.TrimSpace(input) != "" && strings.TrimSpace(out) != "" && !json.Valid([]byte(out)) {
			t.Fatalf("marshalJP(%q) returned invalid JSON %q", input, out)
		}
	})
}

func FuzzDecodeEnvelope(f *testing.F) {
	f.Add([]byte(`{"data":{"ok":true},"metadata":{}}`))
	f.Add([]byte(`{"error":"1","messages":[{"type":"7","text":"x"}]}`))
	f.Add([]byte(`{"data":"plain"}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`not-json`))
	f.Fuzz(func(t *testing.T, input []byte) {
		_, _ = decodeEnvelope("op", "cmd", "page", input)
		_ = dataErrorText(json.RawMessage(input))
		_ = rowErrorText(input)
	})
}

func FuzzValidateStringResponse(f *testing.F) {
	f.Add("Faturanız başarıyla oluşturulmuştur")
	f.Add("İşleminiz başarıyla tamamlanamamıştır.")
	f.Add("Bu işlem için yetkiniz yok")
	f.Add("<html>hata</html>")
	f.Add("")
	f.Fuzz(func(t *testing.T, text string) {
		_ = validateStringResponse(cmdInvoiceCreate, json.RawMessage(`"x"`), text)
		_ = containsPermissionDenied(text)
		_ = looksLikeDocumentPayload(text)
		_ = matchesFailureMarker(text)
	})
}
