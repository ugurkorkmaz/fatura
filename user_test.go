package fatura

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestGetUserRejectsMissingOrMistypedData(t *testing.T) {
	cases := []struct {
		name    string
		data    any
		wantErr string
	}{
		{name: "null data", data: nil, wantErr: "did not contain data"},
		{name: "mistyped data", data: "oops", wantErr: "cannot unmarshal"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(recordedRequest) (int, string, []byte) {
				return dispatchOK(tc.data)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			_, err := client.GetUser(context.Background())
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.Op != "GetUser" || !strings.Contains(apiErr.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want GetUser APIError containing %q", err, tc.wantErr)
			}
		})
	}
}
