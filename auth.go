package fatura

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Login, kullanıcı adı ve şifre ile portala giriş yapar ve oturum token'ını
// istemcide saklar. Test ortamında assoscmd=login, canlı ortamda
// assoscmd=anologin kullanılır.
func (c *Client) Login(ctx context.Context, username, password string) error {
	if strings.TrimSpace(username) == "" || password == "" {
		return errors.New("fatura: username and password are required")
	}
	// Başarısız giriş denemesi önceki oturumu bayat bırakmamalıdır.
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
	form.Set("parola", "1") // portal parola alanında sabit "1" bekler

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

// Logout, portaldaki oturumu sonlandırır ve yerel token'ı temizler.
func (c *Client) Logout(ctx context.Context) error {
	token := c.Token()
	if token == "" {
		return ErrNotLoggedIn
	}
	// Uzak çıkış başarısız olsa bile yerel token temizlenir.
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

// GetTestCredentials, test portalının önerdiği test kullanıcısını döner.
// Yalnızca test ortamında kullanılabilir; şifre portal geleneğine göre "1"dir.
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

	// Bazı portal sürümleri yanıtı form gövdesi olarak döndürebilir.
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
	return &APIError{
		Op:       op,
		Code:     firstNonEmpty(parsePortalErrorCode(text), env.errorCode()),
		Message:  text,
		Messages: messages,
		Body:     truncateText(string(body), 4096),
	}
}
