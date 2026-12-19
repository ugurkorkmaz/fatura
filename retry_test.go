package fatura

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseRetryAfterForms(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(3 * time.Second).Format(http.TimeFormat)
	past := now.Add(-5 * time.Second).Format(http.TimeFormat)
	tooFar := now.Add(maxRetryAfterDelay + time.Minute).Format(http.TimeFormat)
	cases := []struct {
		name string
		raw  string
		want time.Duration
		ok   bool
	}{
		{"empty", "", 0, false},
		{"seconds", "2", 2 * time.Second, true},
		{"trimmed zero", "  0 ", 0, true},
		{"negative", "-1", 0, false},
		{"garbage", "later", 0, false},
		{"http date future", future, 3 * time.Second, true},
		{"http date past", past, 0, true},
		{"seconds capped", "999999999", maxRetryAfterDelay, true},
		{"date capped", tooFar, maxRetryAfterDelay, true},
	}
	for _, tc := range cases {
		got, ok := parseRetryAfter(tc.raw, now)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseRetryAfter(%q) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestRetryDelayJitterBoundsAndHeaderPriority(t *testing.T) {
	client := NewClient(WithRetry(5, 100*time.Millisecond))
	now := time.Unix(0, 0)
	if got := client.retryDelayFor(1, "2", now); got != 2*time.Second {
		t.Fatalf("Retry-After delay = %v, want 2s", got)
	}
	for i := 0; i < 200; i++ {
		got := client.retryDelayFor(1, "", now)
		if got < 50*time.Millisecond || got > 100*time.Millisecond {
			t.Fatalf("attempt 1 jitter = %v, want within [50ms, 100ms]", got)
		}
		got = client.retryDelayFor(2, "", now)
		if got < 100*time.Millisecond || got > 200*time.Millisecond {
			t.Fatalf("attempt 2 jitter = %v, want within [100ms, 200ms]", got)
		}
	}
	if got := client.retryDelayFor(1, "bad", now); got < 50*time.Millisecond || got > 100*time.Millisecond {
		t.Fatalf("invalid Retry-After should fall back to jitter, got %v", got)
	}
	zero := NewClient(WithRetry(3, 0))
	if got := zero.retryDelayFor(1, "", now); got != 0 {
		t.Fatalf("zero backoff delay = %v", got)
	}
}

func TestRetryAfterHeaderOverridesBackoffAndDeadlineSkipsWait(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				if calls == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":"1","messages":[{"text":"try later"}]}`))
					return
				}
				_, _ = w.Write([]byte(`{"data":{"vknTckn":"1111111111"},"metadata":{}}`))
			}))
			defer server.Close()
			client := NewClient(
				WithBaseURL(server.URL),
				WithRetry(2, time.Hour), // without Retry-After: 0 this would not retry within the timeout
				WithTimeout(2*time.Second),
			)
			client.setToken("tok")
			started := time.Now()
			user, err := client.GetUser(context.Background())
			if err != nil || user.VknTckn != "1111111111" {
				t.Fatalf("GetUser = %#v, %v", user, err)
			}
			if calls != 2 {
				t.Fatalf("calls = %d, want 2", calls)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("Retry-After: 0 waited too long: %v", elapsed)
			}
		})
	}

	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"1","messages":[{"text":"slow down"}]}`))
	}))
	defer server.Close()
	client := NewClient(WithBaseURL(server.URL), WithRetry(3, 0), WithTimeout(150*time.Millisecond))
	client.setToken("tok")
	started := time.Now()
	_, err := client.GetUser(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != http.StatusTooManyRequests || apiErr.Attempts != 1 {
		t.Fatalf("APIError = %#v, want 429 with 1 attempt", apiErr)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (wait longer than deadline must skip retry)", calls)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("client slept despite Retry-After exceeding deadline: %v", elapsed)
	}
}

func TestTimeoutAndCanceledErrorClassification(t *testing.T) {
	_, slowPortal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		time.Sleep(120 * time.Millisecond)
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(slowPortal.URL), WithTimeout(20*time.Millisecond), WithRetry(1, 0))
	client.setToken("tok")
	_, err := client.Dispatch(context.Background(), "SLOW", "PAGE", nil)
	if !errors.Is(err, ErrTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout error should match ErrTimeout and context.DeadlineExceeded: %v", err)
	}
	if !strings.Contains(err.Error(), "request timed out") {
		t.Fatalf("timeout error text = %q", err.Error())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client2 := NewClient(WithBaseURL(slowPortal.URL))
	client2.setToken("tok")
	_, err = client2.Dispatch(ctx, "CANCELED", "PAGE", nil)
	if !errors.Is(err, ErrCanceled) || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled error should match ErrCanceled and context.Canceled: %v", err)
	}
	if !strings.Contains(err.Error(), "request canceled") {
		t.Fatalf("canceled error text = %q", err.Error())
	}

	// A timeout from a custom http.Client (not the context deadline) is also
	// classified as ErrTimeout.
	httpClient := &http.Client{Timeout: 10 * time.Millisecond}
	client3 := NewClient(WithHTTPClient(httpClient), WithBaseURL(slowPortal.URL), WithTimeout(time.Second), WithRetry(1, 0))
	client3.setToken("tok")
	_, err = client3.Dispatch(context.Background(), "CLIENT_TIMEOUT", "PAGE", nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("custom client timeout should match ErrTimeout: %v", err)
	}
}
