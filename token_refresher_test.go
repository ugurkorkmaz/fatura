package fatura

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTokenRefresherRecoversReadOnlySessionTimeout(t *testing.T) {
	var tokens []string
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		token := rec.Form.Get("token")
		tokens = append(tokens, token)
		if token == "old-token" {
			return dispatchOK("Oturum süreniz dolmuştur")
		}
		return dispatchOK(map[string]any{"vknTckn": "1111111111"})
	})
	refresherCalls := 0
	client := NewClient(
		WithBaseURL(portal.URL),
		WithToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refresherCalls++
			if ctx == nil {
				t.Error("refresher context is nil")
			} else if _, ok := ctx.Deadline(); !ok {
				t.Error("refresher context should have a deadline")
			}
			return "  new-token  ", nil
		}),
	)
	user, err := client.GetUser(context.Background())
	if err != nil || user.VknTckn != "1111111111" {
		t.Fatalf("GetUser = %#v, %v", user, err)
	}
	if refresherCalls != 1 {
		t.Fatalf("refresherCalls = %d, want 1", refresherCalls)
	}
	if len(tokens) != 2 || tokens[0] != "old-token" || tokens[1] != "new-token" {
		t.Fatalf("request tokens = %v, want [old-token new-token]", tokens)
	}
	if client.Token() != "new-token" {
		t.Fatalf("client token = %q, want new-token", client.Token())
	}
}

func TestTokenRefresherRecoversPermissionProbeExpiry(t *testing.T) {
	var calls []string
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		cmd := rec.Form.Get("cmd")
		token := rec.Form.Get("token")
		calls = append(calls, cmd+":"+token)
		if token == "old-token" {
			return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
		}
		switch cmd {
		case CommandSMSPhoneQuery:
			return dispatchOK(map[string]any{"telefon": "5551112233"})
		case CommandGetUserMenu:
			return dispatchOK("menu-ok")
		default:
			return dispatchError("unexpected")
		}
	})
	refresherCalls := 0
	client := NewClient(
		WithBaseURL(portal.URL),
		WithToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refresherCalls++
			return "new-token", nil
		}),
	)
	phone, err := client.GetSMSPhone(context.Background())
	if err != nil || phone != "5551112233" {
		t.Fatalf("GetSMSPhone = %q, %v", phone, err)
	}
	if refresherCalls != 1 {
		t.Fatalf("refresherCalls = %d, want 1", refresherCalls)
	}
	wantCalls := []string{
		CommandSMSPhoneQuery + ":old-token",
		CommandGetUserMenu + ":old-token",
		CommandSMSPhoneQuery + ":new-token",
	}
	if strings.Join(calls, "|") != strings.Join(wantCalls, "|") {
		t.Fatalf("calls = %v, want %v", calls, wantCalls)
	}
	if client.Token() != "new-token" {
		t.Fatalf("client token = %q", client.Token())
	}
}

func TestTokenRefresherDoesNotRetryMutations(t *testing.T) {
	var tokens []string
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") != CommandInvoiceCreate {
			return dispatchError("unexpected")
		}
		token := rec.Form.Get("token")
		tokens = append(tokens, token)
		if token == "old-token" {
			return dispatchOK("Oturum süreniz dolmuştur")
		}
		return dispatchOK("Faturanız başarıyla oluşturulmuştur")
	})
	refresherCalls := 0
	client := NewClient(
		WithBaseURL(portal.URL),
		WithToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refresherCalls++
			return "new-token", nil
		}),
	)
	inv := minimalInvoice()
	inv.Ettn = "b1537ec7-020d-47e2-9bb7-8e2b72c441ad"
	inv.DocumentNumber = "GIB1"
	err := client.UpdateInvoice(context.Background(), inv)
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("first update error = %v, want ErrSessionExpired", err)
	}
	if refresherCalls != 1 || len(tokens) != 1 || tokens[0] != "old-token" {
		t.Fatalf("mutation must not retry; refresherCalls=%d tokens=%v", refresherCalls, tokens)
	}
	if client.Token() != "new-token" {
		t.Fatalf("refreshed token was not stored: %q", client.Token())
	}
	if err := client.UpdateInvoice(context.Background(), inv); err != nil {
		t.Fatalf("second explicit update should succeed: %v", err)
	}
	if len(tokens) != 2 || tokens[1] != "new-token" {
		t.Fatalf("second update tokens = %v", tokens)
	}
}

func TestTokenRefresherFailureAndEmptyToken(t *testing.T) {
	for _, tc := range []struct {
		name      string
		refresher TokenRefresher
		wantText  string
	}{
		{
			name: "error",
			refresher: func(ctx context.Context) (string, error) {
				return "", errors.New("auth service down")
			},
			wantText: "token refresh failed: auth service down",
		},
		{
			name: "empty token",
			refresher: func(ctx context.Context) (string, error) {
				return "   ", nil
			},
			wantText: "token refresh failed: fatura: token refresher returned an empty token",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
				calls++
				return dispatchOK("Oturum süreniz dolmuştur")
			})
			client := NewClient(
				WithBaseURL(portal.URL),
				WithToken("old-token"),
				WithTokenRefresher(tc.refresher),
			)
			_, err := client.GetUser(context.Background())
			if !errors.Is(err, ErrSessionExpired) {
				t.Fatalf("expected ErrSessionExpired, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("error text = %q, want substring %q", err.Error(), tc.wantText)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("wrapped error should still contain APIError: %v", err)
			}
			if calls != 1 {
				t.Fatalf("calls = %d, want 1", calls)
			}
			if client.Token() != "" {
				t.Fatalf("failed refresh must leave token empty, got %q", client.Token())
			}
		})
	}
}

func TestTokenRefresherNotCalledForGenuinePermissionDenial(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		if rec.Form.Get("cmd") == CommandGetUserMenu {
			return dispatchOK("menu-ok")
		}
		return dispatchError(map[string]any{"type": "7", "text": "Bu işlem için yetkiniz yok"})
	})
	refresherCalls := 0
	client := NewClient(
		WithBaseURL(portal.URL),
		WithToken("healthy-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refresherCalls++
			return "should-not-be-used", nil
		}),
	)
	_, err := client.GetSMSPhone(context.Background())
	if err == nil {
		t.Fatal("expected permission error")
	}
	if errors.Is(err, ErrSessionExpired) {
		t.Fatalf("healthy token must not be treated as expired: %v", err)
	}
	if refresherCalls != 0 {
		t.Fatalf("refresherCalls = %d, want 0", refresherCalls)
	}
	if client.Token() != "healthy-token" {
		t.Fatalf("healthy token changed to %q", client.Token())
	}
}

func TestTokenRefresherRetryStopsAfterSecondExpiry(t *testing.T) {
	calls := 0
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		calls++
		return dispatchOK("Oturum süreniz dolmuştur")
	})
	refresherCalls := 0
	client := NewClient(
		WithBaseURL(portal.URL),
		WithToken("old-token"),
		WithTokenRefresher(func(ctx context.Context) (string, error) {
			refresherCalls++
			return "still-bad", nil
		}),
	)
	_, err := client.GetUser(context.Background())
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
	if refresherCalls != 1 || calls != 2 {
		t.Fatalf("refresherCalls=%d calls=%d, want 1 and 2", refresherCalls, calls)
	}
	if client.Token() != "" {
		t.Fatalf("token should be cleared after second expiry, got %q", client.Token())
	}
}
