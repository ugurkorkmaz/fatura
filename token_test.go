package fatura

import (
	"context"
	"encoding/json"
	"testing"
)

func TestWithTokenResumesSession(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") != "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR" {
			return dispatchError("unexpected cmd")
		}
		if rec.Form.Get("token") != "resumed-token" {
			return dispatchError("unexpected token")
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})

	client := NewTestClient(WithBaseURL(portal.URL), WithToken("  resumed-token  "))
	if got := client.Token(); got != "resumed-token" {
		t.Fatalf("Token() = %q, want trimmed token", got)
	}
	user, err := client.GetUser(context.Background())
	if err != nil {
		t.Fatalf("GetUser with resumed token: %v", err)
	}
	if user.VknTckn != "1111111111" {
		t.Errorf("user = %#v", user)
	}
}

func TestWithTokenEmptyLeavesClientLoggedOut(t *testing.T) {
	client := NewClient(WithToken("   "))
	if got := client.Token(); got != "" {
		t.Fatalf("Token() = %q, want empty", got)
	}
	if _, err := client.GetUser(context.Background()); err == nil {
		t.Fatal("empty token client must be logged out")
	}
}

func TestSetTokenReplacesAndRejectsEmpty(t *testing.T) {
	client := NewClient()
	if err := client.SetToken("  first-token "); err != nil {
		t.Fatalf("SetToken first: %v", err)
	}
	if got := client.Token(); got != "first-token" {
		t.Fatalf("Token() = %q", got)
	}
	if err := client.SetToken("second-token"); err != nil {
		t.Fatalf("SetToken second: %v", err)
	}
	if got := client.Token(); got != "second-token" {
		t.Fatalf("Token() = %q", got)
	}
	if err := client.SetToken(" \t\n "); err == nil {
		t.Fatal("SetToken empty should fail")
	}
	if got := client.Token(); got != "second-token" {
		t.Fatalf("failed SetToken changed token to %q", got)
	}
}

func TestSetTokenIsUsedByDispatch(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("token") != "dispatch-token" {
			return dispatchError("unexpected token")
		}
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(portal.URL))
	if err := client.SetToken("dispatch-token"); err != nil {
		t.Fatalf("SetToken: %v", err)
	}
	data, err := client.Dispatch(context.Background(), "SOME_COMMAND", "RG_SOMETHING", map[string]string{"x": "y"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil || payload["ok"] != true {
		t.Fatalf("dispatch data = %s, %v", data, err)
	}
}
