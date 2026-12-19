package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Login logs in to the portal with a username and password and stores the
// session token in the client. In the test environment assoscmd=login is used;
// in production assoscmd=anologin is used.
func (c *Client) Login(ctx context.Context, username, password string) error {
	if strings.TrimSpace(username) == "" || password == "" {
		return errors.New("fatura: username and password are required")
	}
	// A failed login attempt must not leave the previous session stale.
	c.clearToken()

	form := url.Values{}
	if c.env == Test {
		form.Set("assoscmd", authLogin)
	} else {
		form.Set("assoscmd", "anologin")
	}
	form.Set("rtype", "json")
	form.Set("userid", username)
	form.Set("sifre", password)
	form.Set("sifre2", password)
	form.Set("parola", "1") // the portal expects the fixed value "1" in the parola field

	body, err := c.postForm(ctx, pathAssosLogin, "/intragiris.html", "login", form, true)
	if err != nil {
		return err
	}
	env, err := decodeEnvelope("login", "", "", body)
	if err != nil {
		return err
	}
	if env.errorCode() != "" {
		return envErrorPlain("login", env, body)
	}
	if env.Token == "" {
		return &APIError{
			Op:      "login",
			Message: "login response did not contain a token",
			Body:    truncateText(string(body), 1024),
		}
	}
	c.setToken(env.Token)
	return nil
}

// LoginWithTestUser allocates a test portal user via kullaniciOner and logs in
// with it. It is available only in the test environment; production returns an
// error without making a network request. The returned credentials are the
// allocated username and the test portal's conventional password "1".
func (c *Client) LoginWithTestUser(ctx context.Context) (username, password string, err error) {
	username, password, err = c.GetTestCredentials(ctx)
	if err != nil {
		return "", "", err
	}
	if err := c.Login(ctx, username, password); err != nil {
		return username, password, err
	}
	return username, password, nil
}

// Logout terminates the session in the portal and clears the local token.
func (c *Client) Logout(ctx context.Context) error {
	token := c.Token()
	if token == "" {
		return ErrNotLoggedIn
	}
	// Even if remote logout fails, the local token is cleared.
	defer c.clearToken()
	form := url.Values{}
	form.Set("assoscmd", authLogout)
	form.Set("rtype", "json")
	form.Set("token", token)

	body, err := c.postForm(ctx, pathAssosLogin, "/intragiris.html", "logout", form, false)
	if err != nil {
		return err
	}
	env, err := decodeEnvelope("logout", "", "", body)
	if err != nil {
		return err
	}
	if env.errorCode() != "" {
		return envErrorPlain("logout", env, body)
	}
	return nil
}

// GetTestCredentials returns the test user suggested by the test portal.
// It is only available in the test environment; the password is "1" per portal convention.
func (c *Client) GetTestCredentials(ctx context.Context) (username, password string, err error) {
	if c.env != Test {
		return "", "", errors.New("fatura: test credentials are only available in the test environment")
	}
	form := url.Values{}
	form.Set("assoscmd", "kullaniciOner")
	form.Set("rtype", "json")

	body, err := c.postForm(ctx, pathEsign, "", "get test credentials", form, true)
	if err != nil {
		return "", "", err
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed != "" && trimmed[0] == '{' {
		var payload struct {
			UserID   string          `json:"userid"`
			Error    json.RawMessage `json:"error"`
			Messages json.RawMessage `json:"messages"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return "", "", &APIError{Op: "get test credentials", Err: fmt.Errorf("decode response: %w", err), Body: truncateText(trimmed, 1024)}
		}
		env := &apiEnvelope{Error: payload.Error, Messages: payload.Messages}
		if env.errorCode() != "" {
			return "", "", envErrorPlain("get test credentials", env, body)
		}
		if payload.UserID != "" {
			return payload.UserID, "1", nil
		}
	}

	// Some portal versions may return the response as a form body.
	if values, parseErr := url.ParseQuery(trimmed); parseErr == nil {
		if user := values.Get("userid"); user != "" {
			return user, "1", nil
		}
	}

	return "", "", &APIError{
		Op:      "get test credentials",
		Message: "test credentials response did not contain userid",
		Body:    truncateText(trimmed, 1024),
	}
}

func envErrorPlain(op string, env *apiEnvelope, body []byte) *APIError {
	messages := env.messages()
	text := messagesText(messages)
	if text == "" {
		text = "portal returned an error"
	}
	return applyPortalErrorClass(&APIError{
		Op:       op,
		Attempts: 1,
		Code:     firstNonEmpty(parsePortalErrorCode(text), env.errorCode()),
		Message:  text,
		Messages: messages,
		Body:     truncateText(string(body), 4096),
	})
}
