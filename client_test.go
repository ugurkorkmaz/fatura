package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func TestWaitBeforeRetryGate(t *testing.T) {
	client := NewClient(WithRetry(3, 0))
	if client.waitBeforeRetry(context.Background(), 3, 3, "") {
		t.Error("exhausted attempts must not retry")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if client.waitBeforeRetry(canceled, 1, 3, "") {
		t.Error("canceled context must not retry")
	}
	if !client.waitBeforeRetry(context.Background(), 1, 3, "") {
		t.Error("attempt 1 of 3 with zero backoff must retry")
	}
}

func TestLoginTestAndProductionForms(t *testing.T) {
	for _, tc := range []struct {
		name    string
		env     Environment
		wantCmd string
	}{
		{name: "test", env: Test, wantCmd: "login"},
		{name: "production", env: Production, wantCmd: "anologin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return http.StatusOK, "application/json", []byte(`{"token":"tok-123","chgpwd":"true"}`)
			})
			client := NewClient(WithEnvironment(tc.env), WithBaseURL(portal.URL))
			if err := client.Login(context.Background(), "user", "pass"); err != nil {
				t.Fatalf("Login: %v", err)
			}
			if client.Token() != "tok-123" {
				t.Errorf("token = %q", client.Token())
			}
			rec := portal.last()
			if rec.Path != pathAssosLogin || rec.Method != http.MethodPost {
				t.Errorf("request = %s %s", rec.Method, rec.Path)
			}
			assertEqual(t, "assoscmd", rec.Form.Get("assoscmd"), tc.wantCmd)
			assertEqual(t, "rtype", rec.Form.Get("rtype"), "json")
			assertEqual(t, "userid", rec.Form.Get("userid"), "user")
			assertEqual(t, "sifre", rec.Form.Get("sifre"), "pass")
			assertEqual(t, "sifre2", rec.Form.Get("sifre2"), "pass")
			assertEqual(t, "parola", rec.Form.Get("parola"), "1")
			if referer := rec.Header.Get("Referer"); !strings.HasSuffix(referer, "/intragiris.html") {
				t.Errorf("referer = %q", referer)
			}
		})
	}
}

func TestLoginFailureClearsPreviousToken(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "Kullanıcı bulunamadı"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("old-token")
	err := client.Login(context.Background(), "u", "bad")
	if err == nil {
		t.Fatal("expected login error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.Message != "Kullanıcı bulunamadı" || apiErr.Code != "1" {
		t.Errorf("api error = %#v", apiErr)
	}
	if client.Token() != "" {
		t.Errorf("token should be cleared on failed login, got %q", client.Token())
	}

	_, noTokenPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return http.StatusOK, "application/json", []byte(`{"chgpwd":"true"}`)
	})
	noToken := NewClient(WithBaseURL(noTokenPortal.URL))
	noToken.setToken("old")
	if err := noToken.Login(context.Background(), "u", "p"); err == nil {
		t.Fatal("expected missing token error")
	}
	if noToken.Token() != "" {
		t.Errorf("token should be cleared when response lacks token")
	}
	if err := noToken.Login(context.Background(), " ", "p"); err == nil {
		t.Fatal("expected validation error for blank username")
	}
}

func TestLogoutClearsTokenEvenOnRemoteError(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("çıkış yapıldı")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	if err := client.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	rec := portal.last()
	if rec.Path != pathAssosLogin || rec.Form.Get("assoscmd") != "logout" || rec.Form.Get("token") != "tok" {
		t.Errorf("logout request = %s %v", rec.Path, rec.Form)
	}
	if client.Token() != "" {
		t.Errorf("token not cleared")
	}

	_, errorPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError("portal error")
	})
	errClient := NewClient(WithBaseURL(errorPortal.URL))
	errClient.setToken("tok2")
	if err := errClient.Logout(context.Background()); err == nil {
		t.Fatal("expected logout error")
	}
	if errClient.Token() != "" {
		t.Errorf("local token must be cleared even when remote logout fails")
	}
	if err := errClient.Logout(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("expected ErrNotLoggedIn, got %v", err)
	}
}

func TestGetTestCredentials(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Path != pathEsign || rec.Form.Get("assoscmd") != "kullaniciOner" || rec.Form.Get("rtype") != "json" {
			t.Errorf("unexpected request: %s %v", rec.Path, rec.Form)
		}
		return http.StatusOK, "application/json", []byte(`{"userid":"33333312"}`)
	})
	testClient := NewTestClient(WithBaseURL(portal.URL))
	user, pass, err := testClient.GetTestCredentials(context.Background())
	if err != nil || user != "33333312" || pass != "1" {
		t.Fatalf("GetTestCredentials = %q %q %v", user, pass, err)
	}

	prodClient := NewClient(WithBaseURL(portal.URL))
	if _, _, err := prodClient.GetTestCredentials(context.Background()); err == nil {
		t.Fatal("test credentials must be rejected in production")
	}
	if portal.count() != 1 {
		t.Errorf("production call must not hit network, requests=%d", portal.count())
	}
}

func TestNewClientSkipsNilOptions(t *testing.T) {
	c := NewClient(nil, WithUserAgent("ua"), nil)
	if c.userAgent != "ua" || c.baseURL != ProductionBaseURL || c.env != Production {
		t.Fatalf("client = %#v", c)
	}
}

func TestStripTokenFromReferer(t *testing.T) {
	cases := []struct {
		name    string
		referer string
		want    string // "" means the Referer header must be absent
	}{
		{name: "no referer", referer: "", want: ""},
		{name: "token removed, other params kept", referer: "https://h/a?token=abc&x=1", want: "https://h/a?x=1"},
		{name: "token-only query dropped", referer: "https://h/a?token=abc", want: "https://h/a"},
		{name: "no token untouched", referer: "https://h/a?x=1", want: "https://h/a?x=1"},
		{name: "unparseable with token dropped", referer: "http://h/%zz?token=abc", want: ""},
		{name: "unparseable without token kept", referer: "http://h/%zz?x=1", want: "http://h/%zz?x=1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &http.Request{Header: http.Header{}}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			stripTokenFromReferer(req)
			if got := req.Header.Get("Referer"); got != tc.want {
				t.Fatalf("Referer = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDispatchRequestShapeAndJPEncoding(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	data, err := client.Dispatch(context.Background(), "CUSTOM_CMD", "RG_CUSTOM", map[string]any{"a": 1})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Errorf("data = %s", data)
	}
	rec := portal.last()
	cmd, page, jp := dispatchForm(t, rec)
	assertEqual(t, "cmd", cmd, "CUSTOM_CMD")
	assertEqual(t, "page", page, "RG_CUSTOM")
	assertEqual(t, "jp", jp, `{"a":1}`)
	assertEqual(t, "token", rec.Form.Get("token"), "tok")
	if len(rec.Form.Get("callid")) != 36 {
		t.Errorf("callid should be UUID-shaped, got %q", rec.Form.Get("callid"))
	}

	// Different payload types
	for _, tc := range []struct {
		payload any
		want    string
	}{
		{nil, "{}"},
		{json.RawMessage(`{"x":2}`), `{"x":2}`},
		{struct {
			A int `json:"a"`
		}{A: 3}, `{"a":3}`},
	} {
		if _, err := client.Dispatch(context.Background(), "CUSTOM_CMD", "RG_CUSTOM", tc.payload); err != nil {
			t.Fatalf("Dispatch(%#v): %v", tc.payload, err)
		}
		if got := portal.last().Form.Get("jp"); got != tc.want {
			t.Errorf("jp(%#v) = %q, want %q", tc.payload, got, tc.want)
		}
	}
	if _, err := client.Dispatch(context.Background(), "CUSTOM_CMD", "RG_CUSTOM", "not-json"); err == nil {
		t.Fatal("expected invalid string JSON error")
	}
	if _, err := client.Dispatch(context.Background(), "", "RG_CUSTOM", nil); err == nil {
		t.Fatal("expected empty cmd error")
	}
	if _, err := client.Dispatch(context.Background(), "CUSTOM_CMD", "", nil); err == nil {
		t.Fatal("expected empty page error")
	}
	noToken := NewClient(WithBaseURL(portal.URL))
	if _, err := noToken.Dispatch(context.Background(), "CUSTOM_CMD", "RG_CUSTOM", nil); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("expected ErrNotLoggedIn, got %v", err)
	}
}

func TestFormRequestsDeclareUTF8Charset(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	note := "Türkçe: ğüşıöçĞÜŞİÖÇ"
	if _, err := client.Dispatch(context.Background(), "CUSTOM_CMD", "RG_CUSTOM", map[string]any{"not": note}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	rec := portal.last()
	if got := rec.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded; charset=UTF-8" {
		t.Errorf("Content-Type = %q, want form encoding with UTF-8 charset", got)
	}
	if jp := rec.Form.Get("jp"); !strings.Contains(jp, note) {
		t.Errorf("jp = %q, want it to contain %q", jp, note)
	}
}

func TestDispatchHTTPErrorAndSessionHandling(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"sunucu"}]}`)
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.Dispatch(context.Background(), "CUSTOM", "PAGE", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.StatusCode != 500 || apiErr.Messages[0].Text != "sunucu" {
		t.Errorf("apiErr = %#v", apiErr)
	}

	_, sessionPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "Oturum hatası, hatalı token"})
	})
	sessionClient := NewClient(WithBaseURL(sessionPortal.URL))
	sessionClient.setToken("tok")
	_, err = sessionClient.Dispatch(context.Background(), "CUSTOM", "PAGE", nil)
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	if sessionClient.Token() != "" {
		t.Error("session error must clear token")
	}

	_, plainSessionPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Oturum süreniz dolmuştur")
	})
	plainSession := NewClient(WithBaseURL(plainSessionPortal.URL))
	plainSession.setToken("tok")
	_, err = plainSession.Dispatch(context.Background(), "CUSTOM", "PAGE", nil)
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected session error from string data, got %v", err)
	}
	if plainSession.Token() != "" {
		t.Error("string session error must clear token")
	}
}

func TestPortalEnvelopeParsing(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
		code    string
		msg     string
	}{
		{
			name: "error flag zero string is success",
			body: `{"error":"0","data":{"hata":"","x":1}}`,
		},
		{
			name: "error flag numeric zero is success",
			body: `{"error":0,"data":{"x":1}}`,
		},
		{
			name: "error flag false is success",
			body: `{"error":false,"data":{"x":1}}`,
		},
		{
			name:    "error flag true is failure",
			body:    `{"error":"1","messages":[{"type":"7","text":"Bu işlem için yetkiniz yok"}]}`,
			wantErr: true,
			code:    "1",
			msg:     "Bu işlem için yetkiniz yok",
		},
		{
			name:    "data hata string is failure with code",
			body:    `{"data":{"hata":"Düzenlenemek üzere fatura getirilemedi. Hata kodu: 2-1173"}}`,
			wantErr: true,
			code:    "2-1173",
			msg:     "Düzenlenemek üzere fatura getirilemedi. Hata kodu: 2-1173",
		},
		{
			name: "data hata non-string ignored",
			body: `{"data":{"hata":123,"x":1}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return http.StatusOK, "application/json", []byte(tc.body)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			_, err := client.Dispatch(context.Background(), "CUSTOM", "PAGE", nil)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("expected *APIError, got %T", err)
				}
				if tc.code != "" && apiErr.Code != tc.code {
					t.Errorf("code = %q, want %q", apiErr.Code, tc.code)
				}
				if tc.msg != "" && apiErr.Message != tc.msg {
					t.Errorf("message = %q, want %q", apiErr.Message, tc.msg)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestCommandSpecificSuccessAndFailureMarkers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"invoice success", "Faturanız başarıyla oluşturulmuştur. Düzenlenen Belgeler menüsünden faturanıza ulaşabilirsiniz.", false},
		{"invoice wrong positive word", "İşleminiz başarıyla tamamlanamamıştır.", true},
		{"invoice producer success rejected", "Müstahsil Makbuzunuz başarıyla oluşturulmuştur", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _, _ := newCreateTestPortal(t, func(cmd string) (int, string, []byte) {
				return dispatchOK(tc.data)
			}, 0)
			_, err := client.CreateInvoice(context.Background(), minimalInvoice())
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	// Producer and SMM require their own success messages.
	for _, tc := range []struct {
		name string
		run  func(c *Client) error
		data string
	}{
		{"producer success", func(c *Client) error {
			_, err := c.CreateProducerReceipt(context.Background(), minimalProducer())
			return err
		}, "Müstahsil Makbuzunuz başarıyla oluşturulmuştur"},
		{"producer wrong type", func(c *Client) error {
			_, err := c.CreateProducerReceipt(context.Background(), minimalProducer())
			return err
		}, "Faturanız başarıyla oluşturulmuştur"},
		{"smm success", func(c *Client) error {
			_, err := c.CreateSelfEmployedReceipt(context.Background(), minimalSMM())
			return err
		}, "Serbest Meslek Makbuzunuz başarıyla oluşturulmuştur"},
		{"smm wrong type", func(c *Client) error {
			_, err := c.CreateSelfEmployedReceipt(context.Background(), minimalSMM())
			return err
		}, "Faturanız başarıyla oluşturulmuştur"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _, _ := newCreateTestPortal(t, func(cmd string) (int, string, []byte) {
				return dispatchOK(tc.data)
			}, 0)
			err := tc.run(client)
			wantErr := strings.HasPrefix(tc.name, "producer wrong") || strings.HasPrefix(tc.name, "smm wrong")
			if wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	// Unknown commands: negative markers are errors; the document body is not scanned.
	unknownCases := []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"negative word", "İşleminiz başarıyla tamamlanamamıştır.", true},
		{"permission", "Bu işlem için yetkiniz yok.", true},
		{"failure word", "İşlem başarısız oldu.", true},
		{"unrelated success", "Kayıt alındı.", false},
		{"ramazan false positive", "Ramazan ayı kaydı tamamlandı.", false},
		{"short html with hata", "<html>hata yok</html>", false},
		{"long status with hata", strings.Repeat("a", 501) + "hata", false},
	}
	for _, tc := range unknownCases {
		t.Run("unknown "+tc.name, func(t *testing.T) {
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				return dispatchOK(tc.data)
			})
			client := NewClient(WithBaseURL(portal.URL))
			client.setToken("tok")
			_, err := client.Dispatch(context.Background(), "CUSTOM_UNKNOWN", "RG_CUSTOM", nil)
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGetDocumentCommandsPagesAndReadback(t *testing.T) {
	invoiceFixture, err := os.ReadFile("testdata/invoice_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	producerFixture, err := os.ReadFile("testdata/producer_receipt_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	smmFixture, err := os.ReadFile("testdata/self_employed_receipt_detail.json")
	if err != nil {
		t.Fatal(err)
	}
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd, _, _ := dispatchForm(t, rec)
		switch cmd {
		case "EARSIV_PORTAL_FATURA_GETIR":
			return dispatchOK(json.RawMessage(invoiceFixture))
		case "EARSIV_PORTAL_MUSTAHSIL_GETIR":
			return dispatchOK(json.RawMessage(producerFixture))
		case "EARSIV_PORTAL_SERBEST_MESLEK_GETIR":
			return dispatchOK(json.RawMessage(smmFixture))
		default:
			t.Fatalf("unexpected cmd %q", cmd)
			return 0, "", nil
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	raw, err := client.GetDocument(context.Background(), "ettn-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "EAR2026000000123") {
		t.Errorf("raw = %s", raw)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_FATURA_GETIR")
	assertEqual(t, "page", page, "RG_BASITFATURA")
	assertEqual(t, "jp", jp, `{"ettn":"ettn-1"}`)

	invoice, err := client.GetInvoice(context.Background(), "ettn-1")
	if err != nil || invoice.DocumentNumber != "EAR2026000000123" || invoice.Totals.PayableAmount != 2300 {
		t.Fatalf("GetInvoice = %#v, %v", invoice, err)
	}

	producerRaw, err := client.GetDocument(context.Background(), "ettn-2", document.ProducerReceipt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(producerRaw), "MM202600000001") {
		t.Errorf("producer raw = %s", producerRaw)
	}
	cmd, page, _ = dispatchForm(t, portal.last())
	assertEqual(t, "producer cmd", cmd, "EARSIV_PORTAL_MUSTAHSIL_GETIR")
	assertEqual(t, "producer page", page, "RG_MUSTAHSIL")

	producer, err := client.GetProducerReceipt(context.Background(), "ettn-2")
	if err != nil || producer.DocumentNumber != "MM202600000001" || producer.Totals.PayableAmount != 1146 {
		t.Fatalf("GetProducerReceipt = %#v, %v", producer, err)
	}
	cmd, page, _ = dispatchForm(t, portal.last())
	assertEqual(t, "producer get cmd", cmd, "EARSIV_PORTAL_MUSTAHSIL_GETIR")
	assertEqual(t, "producer get page", page, "RG_MUSTAHSIL")

	_, err = client.GetDocument(context.Background(), "ettn-3", document.SelfEmployedReceipt)
	if err != nil {
		t.Fatal(err)
	}
	cmd, page, _ = dispatchForm(t, portal.last())
	assertEqual(t, "smm cmd", cmd, "EARSIV_PORTAL_SERBEST_MESLEK_GETIR")
	assertEqual(t, "smm page", page, "RG_SERBEST")

	smm, err := client.GetSelfEmployedReceipt(context.Background(), "ettn-3")
	if err != nil || smm.DocumentNumber != "SMM202600000001" || smm.Totals.NetReceived != 9000 {
		t.Fatalf("GetSelfEmployedReceipt = %#v, %v", smm, err)
	}
	cmd, page, _ = dispatchForm(t, portal.last())
	assertEqual(t, "smm get cmd", cmd, "EARSIV_PORTAL_SERBEST_MESLEK_GETIR")
	assertEqual(t, "smm get page", page, "RG_SERBEST")

	if _, err := client.GetDocument(context.Background(), " ", document.Invoice); err == nil {
		t.Fatal("expected blank ettn error")
	}
	if _, err := client.GetDocument(context.Background(), "x", document.Type(999999)); err == nil {
		t.Fatal("expected unsupported document type error")
	}
}

func TestGetUserAndLookupRecipient(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd, _, _ := dispatchForm(t, rec)
		switch cmd {
		case "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR":
			return dispatchOK(map[string]any{"vknTckn": "1111111111", "unvan": "ÖRNEK"})
		case "EARSIV_PORTAL_KULLANICI_BILGILERI_KAYDET":
			return dispatchOK("Kaydedildi")
		case "SICIL_VEYA_MERNISTEN_BILGILERI_GETIR":
			return dispatchOK(map[string]any{"unvan": "ALICI", "ad": "Ali", "soyad": "Veli", "vergiDairesi": "Kadıköy"})
		default:
			t.Fatalf("unexpected cmd %q", cmd)
			return 0, "", nil
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	user, err := client.GetUser(context.Background())
	if err != nil || user.VknTckn != "1111111111" || user.Unvan != "ÖRNEK" {
		t.Fatalf("GetUser = %#v, %v", user, err)
	}
	cmd, page, _ := dispatchForm(t, portal.last())
	assertEqual(t, "user get cmd", cmd, "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR")
	assertEqual(t, "user get page", page, "RG_KULLANICI")

	recipient, err := client.LookupRecipient(context.Background(), "1111111111")
	if err != nil {
		t.Fatal(err)
	}
	if recipient.Unvan != "ALICI" || recipient.Adi != "Ali" || recipient.Soyadi != "Veli" {
		t.Errorf("recipient = %#v", recipient)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "lookup cmd", cmd, "SICIL_VEYA_MERNISTEN_BILGILERI_GETIR")
	assertEqual(t, "lookup page", page, "RG_BASITFATURA")
	assertEqual(t, "lookup jp", jp, `{"vknTcknn":"1111111111"}`)
	if _, err := client.LookupRecipient(context.Background(), " "); err == nil {
		t.Fatal("expected blank vkn error")
	}
}

func TestGetDocumentHTMLPageAndPortalDefect(t *testing.T) {
	htmlBody := "<html><body>Fatura notu: hata başarısız reddedildi</body></html>"
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd, _, _ := dispatchForm(t, rec)
		assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_FATURA_GOSTER")
		return dispatchOK(htmlBody)
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	html, err := client.GetDocumentHTML(context.Background(), "ettn-1", ApprovalApproved)
	if err != nil || html != htmlBody {
		t.Fatalf("GetDocumentHTML = %q, %v", html, err)
	}
	cmd, page, jp := dispatchForm(t, portal.last())
	assertEqual(t, "cmd", cmd, "EARSIV_PORTAL_FATURA_GOSTER")
	assertEqual(t, "page", page, "RG_TASLAKLAR")
	assertEqual(t, "jp", jp, `{"ettn":"ettn-1","onayDurumu":"Onaylandı"}`)
	if _, err := client.GetDocumentHTML(context.Background(), "ettn-1", "Bilinmeyen"); err == nil {
		t.Fatal("expected invalid approval status error")
	}

	_, defectPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "String index out of range: 4"})
	})
	defectClient := NewClient(WithBaseURL(defectPortal.URL))
	defectClient.setToken("tok")
	_, err = defectClient.GetDocumentHTML(context.Background(), "smm-ettn", ApprovalNotApproved)
	if err == nil {
		t.Fatal("expected portal defect error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != "portal-defect" || apiErr.PortalMessage != "String index out of range: 4" {
		t.Errorf("defect error = %#v", apiErr)
	}
	if !errors.Is(err, ErrPortalDefect) {
		t.Error("defect error must match ErrPortalDefect")
	}
	for _, substring := range []string{
		"ETTN", "self-employed receipt", "GetSelfEmployedReceipt",
		"DownloadDocument", "document.SelfEmployedReceipt",
	} {
		if !strings.Contains(apiErr.Message, substring) {
			t.Errorf("defect message missing %q: %s", substring, apiErr.Message)
		}
	}
}

func TestDownloadDocumentTypesAndMagicBytes(t *testing.T) {
	zipBytes := []byte("PK\x03\x04fake-zip-body")
	pdfBytes := []byte("%PDF-1.5\nfake-pdf-body")
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		belgeTip := rec.Query.Get("belgeTip")
		// The portal misleadingly returns application/json for every document type.
		switch belgeTip {
		case "FATURA", "MÜSTAHSİL MAKBUZU":
			return http.StatusOK, "application/json", zipBytes
		case "SERBEST MESLEK MAKBUZU":
			return http.StatusOK, "application/json", pdfBytes
		default:
			return http.StatusOK, "application/json", nil
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	got, err := client.DownloadDocument(context.Background(), "ettn-invoice", ApprovalApproved)
	if err != nil || !reflect.DeepEqual(got, zipBytes) {
		t.Fatalf("default download = %q, %v", got, err)
	}
	rec := portal.last()
	if rec.Method != http.MethodGet || rec.Path != pathDownload {
		t.Errorf("download request = %s %s", rec.Method, rec.Path)
	}
	assertEqual(t, "token", rec.Query.Get("token"), "tok")
	assertEqual(t, "ettn", rec.Query.Get("ettn"), "ettn-invoice")
	assertEqual(t, "belgeTip", rec.Query.Get("belgeTip"), "FATURA")
	assertEqual(t, "onayDurumu", rec.Query.Get("onayDurumu"), "Onaylandı")
	assertEqual(t, "cmd", rec.Query.Get("cmd"), downloadCommand)

	got, err = client.DownloadDocument(context.Background(), "ettn-producer", ApprovalNotApproved, document.ProducerReceipt)
	if err != nil || !reflect.DeepEqual(got, zipBytes) {
		t.Fatalf("producer download = %q, %v", got, err)
	}
	assertEqual(t, "producer belgeTip", portal.last().Query.Get("belgeTip"), "MÜSTAHSİL MAKBUZU")
	assertEqual(t, "producer onayDurumu", portal.last().Query.Get("onayDurumu"), "Onaylanmadı")

	got, err = client.DownloadDocument(context.Background(), "ettn-smm", ApprovalApproved, document.SelfEmployedReceipt)
	if err != nil || !reflect.DeepEqual(got, pdfBytes) {
		t.Fatalf("smm download = %q, %v", got, err)
	}
	assertEqual(t, "smm belgeTip", portal.last().Query.Get("belgeTip"), "SERBEST MESLEK MAKBUZU")
}

func TestDownloadDocumentErrors(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Query.Get("ettn") {
		case "empty":
			return http.StatusOK, "application/json", nil
		case "json-error":
			return http.StatusOK, "application/json", mustJSON(map[string]any{
				"error": "1",
				"messages": []any{
					map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"},
				},
			})
		case "data-hata":
			return http.StatusOK, "application/json", []byte(`{"data":{"hata":"İndirilemedi. Hata kodu: 2-999"}}`)
		case "bad-magic":
			return http.StatusOK, "application/json", []byte("<html>hata sayfası</html>")
		default:
			return http.StatusOK, "application/json", nil
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	_, err := client.DownloadDocument(context.Background(), "empty", ApprovalApproved, document.SelfEmployedReceipt)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	for _, substring := range []string{"belgeTip=\"SERBEST MESLEK MAKBUZU\"", "empty", "Onaylandı", "ETTN"} {
		if !strings.Contains(apiErr.Message, substring) {
			t.Errorf("empty error missing %q: %s", substring, apiErr.Message)
		}
	}

	_, err = client.DownloadDocument(context.Background(), "json-error", ApprovalApproved)
	if !errors.As(err, &apiErr) || apiErr.Message != "Bu işlem için yetkiniz yok" || !strings.Contains(strings.Join(messagesTexts(apiErr.Messages), "|"), "yetkiniz yok") {
		t.Fatalf("json error = %#v", err)
	}

	_, err = client.DownloadDocument(context.Background(), "data-hata", ApprovalApproved)
	if !errors.As(err, &apiErr) || apiErr.Code != "2-999" || !strings.Contains(apiErr.Message, "İndirilemedi") {
		t.Fatalf("data hata error = %#v", apiErr)
	}

	if _, err := client.DownloadDocument(context.Background(), "bad-magic", ApprovalApproved); err == nil {
		t.Fatal("expected unexpected body error")
	}
	if _, err := client.DownloadDocument(context.Background(), " ", ApprovalApproved); err == nil {
		t.Fatal("expected blank ettn error")
	}
	if _, err := client.DownloadDocument(context.Background(), "x", "bad"); err == nil {
		t.Fatal("expected approval status error")
	}
	if _, err := client.DownloadDocument(context.Background(), "x", ApprovalApproved, document.Type(999999)); err == nil {
		t.Fatal("expected unsupported type error")
	}
	noToken := NewClient(WithBaseURL(portal.URL))
	if _, err := noToken.DownloadDocument(context.Background(), "x", ApprovalApproved); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("expected ErrNotLoggedIn, got %v", err)
	}
}

func messagesTexts(messages []Message) []string {
	out := make([]string, 0, len(messages))
	for _, message := range messages {
		out = append(out, message.Text)
	}
	return out
}

func TestRequestTimeoutAndContextCancellation(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		time.Sleep(150 * time.Millisecond)
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(portal.URL), WithTimeout(20*time.Millisecond))
	client.setToken("tok")
	_, err := client.Dispatch(context.Background(), "SLOW", "PAGE", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected timeout *APIError, got %T: %v", err, err)
	}
	if apiErr.Err == nil {
		t.Error("timeout APIError should wrap underlying error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client2 := NewClient(WithBaseURL(portal.URL), WithTimeout(time.Second))
	client2.setToken("tok")
	if _, err := client2.Dispatch(ctx, "CANCELLED", "PAGE", nil); err == nil {
		t.Fatal("expected cancelled context error")
	}
}
