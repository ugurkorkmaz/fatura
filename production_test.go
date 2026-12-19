package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/ugurkorkmaz/fatura/entity"
)

func TestPermissionDeniedProbePreservesHealthyToken(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd := rec.Form.Get("cmd")
		if cmd == "getUserMenu" {
			return dispatchOK("menu-ok")
		}
		return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("healthy-token")

	_, err := client.GetSMSPhone(context.Background())
	if err == nil {
		t.Fatal("expected permission error")
	}
	if errors.Is(err, ErrSessionExpired) {
		t.Fatalf("healthy token must not be reported as expired: %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Command != cmdSMSPhoneQuery.Name {
		t.Fatalf("expected original APIError, got %#v", err)
	}
	if client.Token() != "healthy-token" {
		t.Fatalf("token was cleared; want healthy-token, got %q", client.Token())
	}
	if portal.count() != 2 {
		t.Fatalf("expected original + one probe request, got %d", portal.count())
	}
	probe := portal.request(1)
	if probe.Form.Get("cmd") != "getUserMenu" ||
		probe.Form.Get("pageName") != "MAINTREEMENU" ||
		probe.Form.Get("jp") != `{"ANONIM_LOGIN":"1"}` {
		t.Fatalf("unexpected probe request: cmd=%q page=%q jp=%q",
			probe.Form.Get("cmd"), probe.Form.Get("pageName"), probe.Form.Get("jp"))
	}
}

func TestPermissionDeniedProbeDetectsExpiredToken(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("expired-token")
	_, err := client.GetSMSPhone(context.Background())
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "Bu işlem için yetkiniz yok" {
		t.Fatalf("expected original portal message on APIError, got %#v", err)
	}
	if client.Token() != "" {
		t.Fatal("token should be cleared when probe confirms expiry")
	}
	if portal.count() != 2 {
		t.Fatalf("expected exactly 2 requests (original + one probe), got %d", portal.count())
	}
}

func TestPermissionDeniedProbeFailureForOtherReasonPreservesToken(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") == "getUserMenu" {
			return http.StatusInternalServerError, "application/json", []byte(`{"error":"1","messages":[{"text":"temporary outage"}]}`)
		}
		return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
	})
	client := NewClient(WithBaseURL(portal.URL), WithRetry(1, 0))
	client.setToken("live-token")
	_, err := client.GetSMSPhone(context.Background())
	if errors.Is(err, ErrSessionExpired) {
		t.Fatalf("probe failure for another reason must not mark session expired: %v", err)
	}
	if client.Token() != "live-token" {
		t.Fatal("live token must be preserved when probe fails for another reason")
	}
	if portal.count() != 2 {
		t.Fatalf("requests = %d, want 2", portal.count())
	}
}

func TestExplicitSessionTimeoutDoesNotProbe(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "e-Arşiv oturumu zaman aşımına uğradı."})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.GetSMSPhone(context.Background())
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	if client.Token() != "" {
		t.Fatal("token should be cleared")
	}
	if portal.count() != 1 {
		t.Fatalf("explicit timeout must not probe, requests=%d", portal.count())
	}
}

func TestAPIErrorCarriesCallID(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.GetUser(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if len(apiErr.CallID) != 36 {
		t.Fatalf("CallID = %q, want 36-char UUID", apiErr.CallID)
	}
	if got := portal.request(0).Form.Get("callid"); apiErr.CallID != got {
		t.Errorf("APIError.CallID = %q, request callid = %q", apiErr.CallID, got)
	}
}

func TestUpdateUserReadsMergesAndPreservesVknTckn(t *testing.T) {
	var saved map[string]any
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		switch rec.Form.Get("cmd") {
		case cmdUserGet.Name:
			return dispatchOK(map[string]any{
				"vknTckn": "1111111111", "unvan": "EXAMPLE INC.", "ad": "Ali", "soyad": "Yılmaz",
				"cadde": "Bağdat Cd.", "il": "İstanbul", "telNo": "02160000000", "faksNo": "02160000001",
				"ePostaAdresi": "old@example.test", "webSitesiAdresi": "https://old.example.test",
			})
		case cmdUserSave.Name:
			if err := json.Unmarshal([]byte(rec.Form.Get("jp")), &saved); err != nil {
				t.Errorf("decode save jp: %v", err)
			}
			return dispatchOK("Kaydedildi")
		default:
			return dispatchError("unexpected cmd")
		}
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")

	updated, err := client.UpdateUser(context.Background(), func(user *entity.User) {
		user.TelNo = "02169999999"
		user.EPostaAdresi = "new@example.test"
		// Must be ignored because VknTckn is read-only.
		user.VknTckn = "9999999999"
	})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.VknTckn != "1111111111" || updated.TelNo != "02169999999" {
		t.Fatalf("updated = %#v", updated)
	}
	if saved["vknTckn"] != "1111111111" || saved["telNo"] != "02169999999" ||
		saved["ePostaAdresi"] != "new@example.test" || saved["unvan"] != "EXAMPLE INC." ||
		saved["faksNo"] != "02160000001" || saved["il"] != "İstanbul" {
		t.Fatalf("saved payload did not preserve merged fields: %#v", saved)
	}
	if portal.count() != 2 {
		t.Fatalf("expected read + save = 2 requests, got %d", portal.count())
	}
}

func TestPortalBusyErrorIsClassified(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK("Teknik bir hata oluştu.<br><br>Yoğunluk sebebiyle işlem tamamlanamadı. Daha sonra tekrar deneyiniz.<br><br>Hata kodu: 4")
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	_, err := client.GetUser(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, ErrPortalBusy) {
		t.Fatalf("expected ErrPortalBusy, got %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "4" || apiErr.Kind != "portal-busy" {
		t.Fatalf("unexpected APIError: %#v", apiErr)
	}
	if portal.count() != 1 {
		t.Fatalf("business error must not be retried, requests=%d", portal.count())
	}
}
