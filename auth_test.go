package fatura

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestGetTestCredentialsResponseShapes(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantUser string
		wantErr  string
	}{
		{name: "form body fallback", body: "userid=33333312&sonuc=1", wantUser: "33333312"},
		{name: "portal error envelope", body: `{"error":"1","messages":[{"text":"Kullanıcı önerilemedi"}]}`, wantErr: "Kullanıcı önerilemedi"},
		{name: "malformed JSON object", body: `{"userid":`, wantErr: "decode response"},
		{name: "missing userid", body: `{"other":1}`, wantErr: "did not contain userid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(recordedRequest) (int, string, []byte) {
				return http.StatusOK, "application/json", []byte(tc.body)
			})
			client := NewTestClient(WithBaseURL(portal.URL))
			user, pass, err := client.GetTestCredentials(context.Background())
			if tc.wantErr == "" {
				if err != nil || user != tc.wantUser || pass != "1" {
					t.Fatalf("GetTestCredentials = %q %q %v", user, pass, err)
				}
				return
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) || !strings.Contains(apiErr.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want APIError containing %q", err, tc.wantErr)
			}
		})
	}
}
