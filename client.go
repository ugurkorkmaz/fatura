package fatura

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// ProductionBaseURL, canlı e-Arşiv Portal adresidir.
	ProductionBaseURL = "https://earsivportal.efatura.gov.tr"
	// TestBaseURL, test e-Arşiv Portal adresidir.
	TestBaseURL = "https://earsivportaltest.efatura.gov.tr"

	defaultTimeout  = 30 * time.Second
	maxResponseSize = 64 << 20 // 64 MiB
)

// Environment, istemcinin hangi portal ortamına bağlanacağını belirler.
type Environment int

const (
	// Production, canlı portaldır.
	Production Environment = iota
	// Test, test portalıdır.
	Test
)

func (e Environment) String() string {
	if e == Test {
		return "test"
	}
	return "production"
}

func (e Environment) baseURL() string {
	if e == Test {
		return TestBaseURL
	}
	return ProductionBaseURL
}

// Option, Client oluştururken uygulanan ayarlardan biridir.
type Option func(*Client)

// WithHTTPClient, isteklerde kullanılacak HTTP istemcisini değiştirir.
// Zaman aşımı yine Client üzerindeki ayarla her isteğe uygulanır.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithTimeout, her istek için varsayılan zaman aşımını belirler.
// Pozitif olmayan değerler yok sayılır.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if timeout > 0 {
			c.timeout = timeout
		}
	}
}

// WithEnvironment, portal ortamını seçer.
func WithEnvironment(env Environment) Option {
	return func(c *Client) {
		if c.customBaseURL == "" {
			c.env = env
			c.baseURL = env.baseURL()
			return
		}
		c.env = env
	}
}

// WithBaseURL, portal adresini tamamen değiştirir (ör. test sunucusu).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
			c.customBaseURL = trimmed
		}
	}
}

// WithUserAgent, isteklerde gönderilecek User-Agent değerini ayarlar.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) {
		c.userAgent = strings.TrimSpace(userAgent)
	}
}

// Client, GİB e-Arşiv Portal istemcisidir. Tüm genel metotları
// context.Context alır ve eşzamanlı kullanıma uygundur.
type Client struct {
	env           Environment
	baseURL       string
	customBaseURL string
	httpClient    *http.Client
	timeout       time.Duration
	userAgent     string

	mu    sync.RWMutex
	token string
}

// NewClient, canlı portal için yeni bir istemci döner.
func NewClient(opts ...Option) *Client {
	c := &Client{
		env:        Production,
		baseURL:    ProductionBaseURL,
		httpClient: &http.Client{},
		timeout:    defaultTimeout,
		userAgent:  "fatura-go/0.1.0",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if c.httpClient == nil {
		c.httpClient = &http.Client{}
	}
	if c.timeout <= 0 {
		c.timeout = defaultTimeout
	}
	return c
}

// NewTestClient, test portalı için yeni bir istemci döner.
func NewTestClient(opts ...Option) *Client {
	all := make([]Option, 0, len(opts)+1)
	all = append(all, WithEnvironment(Test))
	all = append(all, opts...)
	return NewClient(all...)
}

// Token, istemcinin etkin oturum token'ını döner.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

func (c *Client) setToken(token string) {
	c.mu.Lock()
	c.token = token
	c.mu.Unlock()
}

func (c *Client) clearToken() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

func (c *Client) endpoint(path string) string {
	return c.baseURL + path
}

// request, portalın herhangi bir HTTP uç noktasına istek atar.
func (c *Client) request(ctx context.Context, method, path string, query, form url.Values, referer, accept, op, command, page string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	endpoint := c.endpoint(path)
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, &APIError{Op: op, Command: command, PageName: page, Err: err}
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if referer != "" {
		req.Header.Set("Referer", c.endpoint(referer))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &APIError{Op: op, Command: command, PageName: page, Err: err}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, &APIError{
			Op:         op,
			Command:    command,
			PageName:   page,
			StatusCode: resp.StatusCode,
			Err:        fmt.Errorf("read response: %w", err),
		}
	}
	if len(data) > maxResponseSize {
		return nil, &APIError{
			Op:         op,
			Command:    command,
			PageName:   page,
			StatusCode: resp.StatusCode,
			Err:        errors.New("response exceeds size limit"),
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, httpStatusError(op, command, page, resp.StatusCode, data)
	}
	return data, nil
}

func (c *Client) postForm(ctx context.Context, path string, referer, op string, form url.Values) ([]byte, error) {
	return c.request(ctx, http.MethodPost, path, nil, form, referer, "application/json", op, "", "")
}

var callIDFallback atomic.Uint64

func newCallID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		n := uint64(time.Now().UnixNano()) ^ callIDFallback.Add(0x9e3779b97f4a7c15)
		binary.BigEndian.PutUint64(b[:8], n)
		binary.BigEndian.PutUint64(b[8:], n^0xa0761d6478bd642f)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
