package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// jpRaw is JSON text to be sent verbatim as the jp field to dispatch.
type jpRaw string

// Dispatch runs any portal command directly. It is an escape hatch for
// commands that do not have a dedicated library method.
//
// If payload is nil, an empty string or JSON null, "{}" is used; if it is
// json.RawMessage or valid JSON text, it is sent as-is; for all other Go
// values, the result of json.Marshal is written to the jp field.
func (c *Client) Dispatch(ctx context.Context, cmd, pageName string, payload any) (json.RawMessage, error) {
	if strings.TrimSpace(cmd) == "" {
		return nil, errors.New("fatura: command name is required")
	}
	if strings.TrimSpace(pageName) == "" {
		return nil, errors.New("fatura: page name is required")
	}
	return c.runCommand(ctx, gibCommand{Name: cmd, Page: pageName}, payload)
}

func (c *Client) runCommand(ctx context.Context, cmd gibCommand, payload any) (json.RawMessage, error) {
	maxAttempts := 1
	if retryableCommands[cmd.Name] && c.busyRetryAttempts > 1 {
		maxAttempts = c.busyRetryAttempts
	}
	busyAttempt := 1
	refreshed := false
	for {
		data, err := c.executeCommand(ctx, cmd, payload)
		if err == nil {
			return data, nil
		}
		if errors.Is(err, ErrSessionExpired) && c.tokenRefresher != nil && !refreshed {
			refreshed = true
			refreshErr := c.refreshToken(ctx)
			if refreshErr == nil {
				if retryableCommands[cmd.Name] {
					continue
				}
				// Mutations are never retried automatically; the refreshed
				// token is stored for the caller's next explicit attempt.
				return nil, err
			}
			return nil, fmt.Errorf("%w; token refresh failed: %w", err, refreshErr)
		}
		var busyErr *APIError
		if errors.Is(err, ErrPortalBusy) && errors.As(err, &busyErr) {
			if busyErr.Attempts < busyAttempt {
				busyErr.Attempts = busyAttempt
			}
			if busyAttempt < maxAttempts {
				delay := c.busyBackoffFor(busyAttempt)
				if sleepErr := sleepWithContext(ctx, delay); sleepErr == nil {
					c.log(LogEntry{
						Level:    "warn",
						Event:    "busy_retry",
						Op:       cmd.Name,
						Command:  cmd.Name,
						PageName: cmd.Page,
						CallID:   busyErr.CallID,
						Attempt:  busyAttempt + 1,
						Duration: delay,
						Error:    busyErr.Error(),
					})
					busyAttempt++
					continue
				}
			}
		}
		return nil, err
	}
}

// executeCommand runs one command attempt and resolves the portal's ambiguous
// permission-denied response into ErrSessionExpired when the token probe
// confirms expiry.
func (c *Client) executeCommand(ctx context.Context, cmd gibCommand, payload any) (json.RawMessage, error) {
	data, err := c.runCommandOnce(ctx, cmd, payload)
	if err == nil || cmd.Name == cmdGetUserMenu.Name {
		return data, err
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && containsPermissionDenied(apiErr.Message) {
		if c.probeTokenIsExpired(ctx) {
			c.clearToken()
			sessionErr := *apiErr
			sessionErr.Err = ErrSessionExpired
			return nil, &sessionErr
		}
	}
	return nil, err
}

// containsPermissionDenied reports whether the portal returned its ambiguous
// permission message. The same message is used both for a genuinely forbidden
// command and for an expired server-side token, so it cannot be classified
// without probing the token.
func containsPermissionDenied(text string) bool {
	normalized := strings.ToLower(strings.NewReplacer("İ", "i", "I", "i").Replace(text))
	return strings.Contains(normalized, "yetkiniz yok")
}

// probeTokenIsExpired performs the harmless getUserMenu probe to distinguish a
// permanent permission denial from an expired token. It intentionally calls
// runCommandOnce (not runCommand) so a failed probe cannot trigger another
// probe recursively. Only a permission-shaped probe failure confirms expiry;
// network/other failures leave the live token untouched.
func (c *Client) probeTokenIsExpired(ctx context.Context) bool {
	payload := struct {
		AnonymousLogin string `json:"ANONIM_LOGIN"`
	}{AnonymousLogin: "1"}
	_, err := c.runCommandOnce(ctx, cmdGetUserMenu, payload)
	if err == nil {
		return false
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && containsPermissionDenied(apiErr.Message)
}

func (c *Client) runCommandOnce(ctx context.Context, cmd gibCommand, payload any) (json.RawMessage, error) {
	token := c.Token()
	if token == "" {
		return nil, ErrNotLoggedIn
	}
	jp, err := marshalJP(payload)
	if err != nil {
		return nil, &APIError{
			Op:       cmd.Name,
			Command:  cmd.Name,
			PageName: cmd.Page,
			Err:      fmt.Errorf("encode jp: %w", err),
		}
	}

	callID := newCallID()
	form := url.Values{}
	form.Set("callid", callID)
	form.Set("token", token)
	form.Set("cmd", cmd.Name)
	form.Set("pageName", cmd.Page)
	form.Set("jp", jp)

	body, err := c.request(ctx, "POST", pathDispatch, nil, form, "", "application/json", cmd.Name, cmd.Name, cmd.Page, callID, retryableCommands[cmd.Name])
	if err != nil {
		return nil, withCallID(err, callID)
	}
	env, err := decodeEnvelope(cmd.Name, cmd.Name, cmd.Page, body)
	if err != nil {
		return nil, withCallID(err, callID)
	}
	if env.errorCode() != "" {
		return nil, withCallID(c.envelopeError(cmd, env, body), callID)
	}
	if msg := dataErrorText(env.Data); msg != "" {
		if isSessionErrorText(msg) {
			c.clearToken()
		}
		return nil, withCallID(commandMessageError(cmd, env.Data, msg), callID)
	}
	if text, ok := rawJSONString(env.Data); ok {
		if err := validateStringResponse(cmd, env.Data, text); err != nil {
			if isSessionErrorText(text) {
				c.clearToken()
			}
			return nil, withCallID(err, callID)
		}
	}
	return env.Data, nil
}

func withCallID(err error, callID string) error {
	if err == nil || callID == "" {
		return err
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		if apiErr.CallID == "" {
			apiErr.CallID = callID
		}
		if apiErr.Attempts == 0 {
			apiErr.Attempts = 1
		}
	}
	return err
}

func rawJSONString(data json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", false
	}
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return "", false
	}
	return text, true
}

// validateStringResponse decides success or failure with command-specific
// rules for commands that return a plain string data field.
func validateStringResponse(cmd gibCommand, data json.RawMessage, text string) error {
	// HTML views are returned verbatim and may legitimately contain words
	// such as "hata" or "başarısız" in user content. Plain (non-HTML) strings
	// from the same command are error/status text and go through the regular
	// checks below.
	if documentCommands[cmd.Name] && strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "<") {
		return nil
	}
	if isSessionErrorText(text) {
		err := commandMessageError(cmd, data, text)
		err.Err = ErrSessionExpired
		return err
	}
	if patterns, ok := commandSuccessPatterns[cmd.Name]; ok {
		normalizedText := foldTurkishCase(text)
		for _, pattern := range patterns {
			if strings.Contains(normalizedText, foldTurkishCase(pattern)) {
				return nil
			}
		}
		err := commandMessageError(cmd, data, text)
		if err.Message == "" {
			err.Message = "portal did not confirm success"
		}
		return err
	}
	if looksLikeDocumentPayload(text) {
		return nil
	}
	if matchesFailureMarker(text) {
		err := commandMessageError(cmd, data, text)
		if isSessionErrorText(text) {
			err.Err = ErrSessionExpired
		}
		return err
	}
	return nil
}

var dotlessIReplacer = strings.NewReplacer("ı", "i")

// foldTurkishCase lowercases text and folds the Turkish dotless i to i so
// ASCII and Turkish casing variants of portal messages compare equally.
func foldTurkishCase(text string) string {
	return dotlessIReplacer.Replace(strings.ToLower(text))
}

func looksLikeDocumentPayload(text string) bool {
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	return strings.HasPrefix(trimmed, "<") || utf8.RuneCountInString(text) > 500
}

func matchesFailureMarker(text string) bool {
	for _, pattern := range failureMarkerPatterns {
		if pattern.MatchString(text) {
			return true
		}
	}
	return false
}

func marshalJP(payload any) (string, error) {
	switch p := payload.(type) {
	case nil:
		return "{}", nil
	case jpRaw:
		return string(p), nil
	case json.RawMessage:
		trimmed := strings.TrimSpace(string(p))
		if trimmed == "" || trimmed == "null" {
			return "{}", nil
		}
		if !json.Valid(p) {
			return "", errors.New("payload is not valid JSON")
		}
		return trimmed, nil
	case string:
		trimmed := strings.TrimSpace(p)
		if trimmed == "" || trimmed == "null" {
			return "{}", nil
		}
		if !json.Valid([]byte(trimmed)) {
			return "", errors.New("string payload must be valid JSON; use a struct or json.RawMessage")
		}
		return trimmed, nil
	case []byte:
		trimmed := strings.TrimSpace(string(p))
		if trimmed == "" || trimmed == "null" {
			return "{}", nil
		}
		if !json.Valid(p) {
			return "", errors.New("payload is not valid JSON")
		}
		return trimmed, nil
	default:
		b, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}
