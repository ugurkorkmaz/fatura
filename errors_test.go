package fatura

import (
	"encoding/json"
	"testing"
)

func TestEnvelopeMessagesShapes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []Message
	}{
		{name: "absent", raw: "", want: nil},
		{name: "null", raw: "null", want: nil},
		{name: "single object", raw: `{"type":"7","text":"tek"}`, want: []Message{{Type: "7", Text: "tek"}}},
		{name: "array skips empty entries and keeps plain text", raw: `[{"text":""},{"type":"","text":"ok"},"plain"]`,
			want: []Message{{Text: "ok"}, {Text: "plain"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := &apiEnvelope{Messages: json.RawMessage(tc.raw)}
			assertEqual(t, "messages", env.messages(), tc.want)
		})
	}
}
