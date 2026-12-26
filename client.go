package fatura

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// ProductionBaseURL is the live e-Arşiv Portal address.
	ProductionBaseURL = "https://earsivportal.efatura.gov.tr"
	// TestBaseURL is the test e-Arşiv Portal address.
	TestBaseURL = "https://earsivportaltest.efatura.gov.tr"

	// DefaultUserAgent is the browser-like default value used so the portal
	// does not reject empty User-Agent requests that look automated.
	// It can be changed with WithUserAgent.
	DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	defaultTimeout      = 30 * time.Second
	defaultRetryCount   = 3
	defaultRetryBackoff = 500 * time.Millisecond
	maxRetryAfterDelay  = 5 * time.Minute
	maxResponseSize     = 64 << 20 // 64 MiB
)

// Environment determines which portal environment the client connects to.
type Environment int

const (
	// Production is the live portal.
	Production Environment = iota
	// Test is the test portal.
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

// Option is one of the settings applied while creating a Client.
type Option func(*Client)

// WithHTTPClient changes the HTTP client used for requests.
// The timeout on the Client is still applied to every request.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithTimeout sets the default timeout for each request.
// Non-positive values are ignored.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if timeout > 0 {
			c.timeout = timeout
		}
	}
}

// WithRetry sets the retry policy for read-only (idempotent) requests only.
// attempts is the total number of attempts including the first one; backoff is
// the base delay and doubles on each attempt, with equal jitter applied so
// concurrent clients do not retry in lockstep. A Retry-After response header
// on HTTP 429/5xx responses takes precedence over the computed backoff.
// Read-only requests are retried on network errors and HTTP 429/5xx
// responses. Mutation commands such as create, delete, and sign are always
// sent at most once, regardless of this setting.
func WithRetry(attempts int, backoff time.Duration) Option {
	return func(c *Client) {
		if attempts > 0 {
			c.retryAttempts = attempts
		}
		if backoff >= 0 {
			c.retryBackoff = backoff
		}
	}
}

// WithLogger sets an optional logger for HTTP and retry events. Log entries
// contain safe metadata and redacted errors only; credentials, tokens,
// request bodies, and payloads are never logged.
func WithLogger(logger Logger) Option {
	return func(c *Client) {
		c.logger = logger
	}
}

// WithBusyRetry sets the retry policy for read-only commands when the portal
// returns its business-level density/rate-limit error (ErrPortalBusy).
// attempts includes the first request; backoff is the base wait and doubles
// on each attempt, with equal jitter applied. Mutations are never retried.
func WithBusyRetry(attempts int, backoff time.Duration) Option {
	return func(c *Client) {
		if attempts > 0 {
			c.busyRetryAttempts = attempts
		}
		if backoff >= 0 {
			c.busyRetryBackoff = backoff
		}
	}
}

// WithEnvironment selects the portal environment.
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

// WithBaseURL completely replaces the portal address (e.g. a test server).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
			c.customBaseURL = trimmed
		}
	}
}

// WithUserAgent sets the User-Agent value sent with requests.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) {
		c.userAgent = strings.TrimSpace(userAgent)
	}
}

// WithToken sets an existing portal session token on the new client so it can
// continue a session without calling Login again (for example when another
// process or worker manages authentication). Leading and trailing whitespace
// is trimmed; an empty value leaves the client logged out.
func WithToken(token string) Option {
	return func(c *Client) {
		c.setToken(strings.TrimSpace(token))
	}
}

// TokenRefresher obtains a fresh portal session token after the portal has
// confirmed that the current session expired. Returning an error (or an empty
// token) leaves the client logged out and surfaces the failure together with
// ErrSessionExpired. Implementations must be safe for concurrent use.
type TokenRefresher func(ctx context.Context) (string, error)

// WithTokenRefresher configures automatic token recovery. When the portal
// confirms that the session expired, the client calls refresher once with a
// timeout-bounded context and stores the returned token. Read-only commands
// are then retried once with the new token; mutation commands are never
// retried automatically, but the new token is stored for the caller's next
// explicit attempt.
func WithTokenRefresher(refresher TokenRefresher) Option {
	return func(c *Client) {
		if refresher != nil {
			c.tokenRefresher = refresher
		}
	}
}

// Client is a GİB e-Arşiv Portal client. All its public methods take a
// context.Context and are safe for concurrent use.
type Client struct {
	env            Environment
	baseURL        string
	customBaseURL  string
	httpClient     *http.Client
	timeout        time.Duration
	retryAttempts  int
	retryBackoff   time.Duration
	userAgent      string
	logger         Logger
	tokenRefresher TokenRefresher

	busyRetryAttempts int
	busyRetryBackoff  time.Duration

	mu    sync.RWMutex
	token string

	createOnce sync.Once
	createSem  chan struct{}
}

// NewClient returns a new client for the live portal.
func NewClient(opts ...Option) *Client {
	c := &Client{
		env:               Production,
		baseURL:           ProductionBaseURL,
		httpClient:        &http.Client{},
		timeout:           defaultTimeout,
		retryAttempts:     defaultRetryCount,
		retryBackoff:      defaultRetryBackoff,
		userAgent:         DefaultUserAgent,
		busyRetryAttempts: 1,
		busyRetryBackoff:  defaultRetryBackoff,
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
	if c.retryAttempts < 1 {
		c.retryAttempts = 1
	}
	if c.retryBackoff < 0 {
		c.retryBackoff = 0
	}
	if c.busyRetryAttempts < 1 {
		c.busyRetryAttempts = 1
	}
	if c.busyRetryBackoff < 0 {
		c.busyRetryBackoff = 0
	}
	return c
}

// NewTestClient returns a new client for the test portal.
func NewTestClient(opts ...Option) *Client {
	all := make([]Option, 0, len(opts)+1)
	all = append(all, WithEnvironment(Test))
	all = append(all, opts...)
	return NewClient(all...)
}

// Token returns the client's active session token. Treat the returned value
// as a secret: it grants access to the portal account until it expires or is
// logged out. The token is never logged by the library.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// SetToken replaces the active session token. It is useful when another
// process or worker owns authentication and hands over a valid portal token.
// Leading and trailing whitespace is trimmed; an empty token is rejected and
// leaves the current session unchanged.
func (c *Client) SetToken(token string) error {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return errors.New("fatura: token is required")
	}
	c.setToken(trimmed)
	return nil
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

func (c *Client) refreshToken(ctx context.Context) error {
	if c.tokenRefresher == nil {
		return errors.New("fatura: token refresher is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	refreshCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	token, err := c.tokenRefresher(refreshCtx)
	if err != nil {
		return classifyRequestError(refreshCtx, err)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("fatura: token refresher returned an empty token")
	}
	c.setToken(token)
	return nil
}

func (c *Client) endpoint(path string) string {
	return c.baseURL + path
}

// acquireDocumentLock serializes document mutations that can change the draft
// list (creation's snapshot diff and in-place updates) on the same client.
// This way snapshot differences from concurrent creates or date-changing
// updates on the same client do not get mixed up. Concurrency across different
// clients/processes can still result in ambiguity errors.
func (c *Client) acquireDocumentLock(ctx context.Context, op string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	c.createOnce.Do(func() {
		c.createSem = make(chan struct{}, 1)
	})
	if err := ctx.Err(); err != nil {
		return nil, &APIError{
			Op:      op,
			Message: "context canceled before entering document mutation queue",
			Err:     err,
		}
	}
	select {
	case c.createSem <- struct{}{}:
		return func() { <-c.createSem }, nil
	case <-ctx.Done():
		return nil, &APIError{
			Op:      op,
			Message: "context canceled while waiting in document mutation queue",
			Err:     ctx.Err(),
		}
	}
}

// acquireCreateLock serializes the document creation + ETTN resolution
// sequence on the same client.
func (c *Client) acquireCreateLock(ctx context.Context) (func(), error) {
	return c.acquireDocumentLock(ctx, "create")
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// request sends a request to any HTTP endpoint of the portal. If retryable is
// true and only a network error, HTTP 429, or HTTP 5xx occurs, it tries up to
// the configured number of attempts with jittered exponential backoff (or the
// server's Retry-After delay when provided); business-rule errors returned by
// the portal with HTTP 200 are not retried.
func (c *Client) request(ctx context.Context, method, path string, query, form url.Values, referer, accept, op, command, page, callID string, retryable bool) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	endpoint := c.endpoint(path)
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	encodedForm := ""
	if form != nil {
		encodedForm = form.Encode()
	}

	attempts := 1
	if retryable {
		attempts = c.retryAttempts
		if attempts < 1 {
			attempts = 1
		}
	}
	logEvent := func(level, event string, attempt, status int, started time.Time, err error) {
		entry := LogEntry{
			Level:      level,
			Event:      event,
			Op:         op,
			Command:    command,
			PageName:   page,
			CallID:     callID,
			Method:     method,
			Path:       path,
			Attempt:    attempt,
			StatusCode: status,
			Duration:   time.Since(started),
		}
		if err != nil {
			entry.Error = err.Error()
		}
		c.log(entry)
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		started := time.Now()
		if err := ctx.Err(); err != nil {
			if lastErr != nil {
				if apiErr, ok := lastErr.(*APIError); ok && apiErr.Attempts == 0 {
					apiErr.Attempts = attempt
				}
				return nil, lastErr
			}
			apiErr := &APIError{Op: op, Command: command, PageName: page, CallID: callID, Attempts: attempt, Err: classifyRequestError(ctx, err)}
			logEvent("error", "request", attempt, 0, started, apiErr)
			return nil, apiErr
		}

		var body io.Reader
		if form != nil {
			body = strings.NewReader(encodedForm)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
		if err != nil {
			apiErr := &APIError{Op: op, Command: command, PageName: page, CallID: callID, Attempts: 1, Err: redactRequestError(err)}
			logEvent("error", "request", attempt, 0, started, apiErr)
			return nil, apiErr
		}
		if form != nil {
			// The portal form parser defaults to ISO-8859-1 when no charset is
			// declared and would corrupt Turkish characters in payloads.
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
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

		resp, err := c.doHTTP(req)
		if err != nil {
			lastErr = &APIError{
				Op: op, Command: command, PageName: page, CallID: callID, Attempts: attempt,
				Err: classifyRequestError(ctx, redactRequestError(err)),
			}
			if c.waitBeforeRetry(ctx, attempt, attempts, "") {
				logEvent("warn", "request_retry", attempt, 0, started, lastErr)
				continue
			}
			logEvent("error", "request", attempt, 0, started, lastErr)
			return nil, lastErr
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = &APIError{
				Op:         op,
				Command:    command,
				PageName:   page,
				CallID:     callID,
				Attempts:   attempt,
				StatusCode: resp.StatusCode,
				Err:        classifyRequestError(ctx, fmt.Errorf("read response: %w", readErr)),
			}
			if c.waitBeforeRetry(ctx, attempt, attempts, "") {
				logEvent("warn", "request_retry", attempt, resp.StatusCode, started, lastErr)
				continue
			}
			logEvent("error", "request", attempt, resp.StatusCode, started, lastErr)
			return nil, lastErr
		}
		if len(data) > maxResponseSize {
			apiErr := &APIError{
				Op:         op,
				Command:    command,
				PageName:   page,
				CallID:     callID,
				Attempts:   attempt,
				StatusCode: resp.StatusCode,
				Err:        errors.New("response exceeds size limit"),
			}
			logEvent("error", "request", attempt, resp.StatusCode, started, apiErr)
			return nil, apiErr
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			lastErr = httpStatusError(op, command, page, resp.StatusCode, data)
			if apiErr, ok := lastErr.(*APIError); ok {
				apiErr.CallID = callID
				apiErr.Attempts = attempt
			}
			if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError) &&
				c.waitBeforeRetry(ctx, attempt, attempts, resp.Header.Get("Retry-After")) {
				logEvent("warn", "request_retry", attempt, resp.StatusCode, started, lastErr)
				continue
			}
			logEvent("error", "request", attempt, resp.StatusCode, started, lastErr)
			return nil, lastErr
		}
		logEvent("debug", "request", attempt, resp.StatusCode, started, nil)
		return data, nil
	}
	return nil, lastErr
}

// waitBeforeRetry sleeps before attempt+1 and reports whether another attempt
// should be made. It returns false when attempts are exhausted, the context is
// done, or the delay would outlast the deadline; the caller then returns its
// current error.
func (c *Client) waitBeforeRetry(ctx context.Context, attempt, attempts int, retryAfter string) bool {
	if attempt >= attempts || ctx.Err() != nil {
		return false
	}
	delay := c.retryDelayFor(attempt, retryAfter, time.Now())
	if retryDelayExceedsDeadline(ctx, delay) {
		return false
	}
	return sleepWithContext(ctx, delay) == nil
}

// doHTTP executes one HTTP request with a redirect policy that never
// forwards credentials or token-bearing URLs to a different host:
// cross-host redirects are refused, and the token query parameter is removed
// from same-host Referer headers. This matters because the download endpoint
// carries the session token in its query string. Caller-provided
// CheckRedirect hooks are preserved and run after these safety checks.
func (c *Client) doHTTP(req *http.Request) (*http.Response, error) {
	base := c.httpClient
	if base == nil {
		base = http.DefaultClient
	}
	clone := *base
	userCheck := base.CheckRedirect
	clone.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 0 && next.URL != nil && via[0].URL != nil {
			origin := via[0].URL
			if !strings.EqualFold(origin.Host, next.URL.Host) {
				return fmt.Errorf("fatura: refused cross-host redirect from %s to %s", origin.Host, next.URL.Host)
			}
			stripTokenFromReferer(next)
		}
		if userCheck != nil {
			return userCheck(next, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return clone.Do(req)
}

func stripTokenFromReferer(req *http.Request) {
	ref := req.Header.Get("Referer")
	if ref == "" {
		return
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		if strings.Contains(ref, "token=") {
			req.Header.Del("Referer")
		}
		return
	}
	query := parsed.Query()
	if !query.Has("token") {
		return
	}
	query.Del("token")
	parsed.RawQuery = query.Encode()
	req.Header.Set("Referer", parsed.String())
}

// redactRequestError removes the session token that may appear in URLs in
// network errors from the error text. In particular, the download GET request
// carries the token in the query string; if this error is logged, the token
// could leak, so the token value in the URL is masked.
func redactRequestError(err error) error {
	if err == nil {
		return nil
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		redactedURL := urlErr.URL
		if parsed, parseErr := url.Parse(urlErr.URL); parseErr == nil {
			query := parsed.Query()
			if _, hasToken := query["token"]; hasToken {
				query.Set("token", "***")
				parsed.RawQuery = query.Encode()
				redactedURL = parsed.String()
			}
		} else {
			redactedURL = redactTokenText(redactedURL)
		}
		return &url.Error{Op: urlErr.Op, URL: redactedURL, Err: urlErr.Err}
	}
	if strings.Contains(err.Error(), "token=") {
		return errors.New(redactTokenText(err.Error()))
	}
	return err
}

// redactTokenText masks the values of token= parameters in free-form text.
func redactTokenText(text string) string {
	var b strings.Builder
	rest := text
	for {
		idx := strings.Index(rest, "token=")
		if idx < 0 {
			b.WriteString(rest)
			break
		}
		b.WriteString(rest[:idx+len("token=")])
		b.WriteString("***")
		rest = rest[idx+len("token="):]
		end := 0
		for end < len(rest) && rest[end] != '&' && rest[end] != ' ' && rest[end] != '"' && rest[end] != '\'' && rest[end] != ')' {
			end++
		}
		rest = rest[end:]
	}
	return b.String()
}

func exponentialBackoff(base time.Duration, attempt int) time.Duration {
	if base <= 0 || attempt <= 0 {
		return 0
	}
	delay := base
	for i := 1; i < attempt; i++ {
		if delay > (1<<62)/2 {
			break
		}
		delay *= 2
	}
	return delay
}

func (c *Client) backoffFor(attempt int) time.Duration {
	return exponentialBackoff(c.retryBackoff, attempt)
}

func (c *Client) busyBackoffFor(attempt int) time.Duration {
	return jitteredBackoff(exponentialBackoff(c.busyRetryBackoff, attempt))
}

// jitteredBackoff applies equal jitter: the result is in [base/2, base].
// Keeping a floor avoids immediate retry storms while randomizing the upper
// half prevents clients from retrying in lockstep.
func jitteredBackoff(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	half := base / 2
	if half <= 0 {
		return base
	}
	return half + time.Duration(mathrand.Int64N(int64(half)))
}

// retryDelayFor picks the wait before the next attempt. A valid Retry-After
// header wins over the exponential backoff; otherwise the jittered backoff is
// used.
func (c *Client) retryDelayFor(attempt int, retryAfter string, now time.Time) time.Duration {
	if delay, ok := parseRetryAfter(retryAfter, now); ok {
		return delay
	}
	return jitteredBackoff(c.backoffFor(attempt))
}

// parseRetryAfter understands both forms allowed by RFC 9110: delay-seconds
// and an HTTP-date. It returns ok=false when the header is blank or malformed.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds < 0 {
			return 0, false
		}
		maxSeconds := int64(maxRetryAfterDelay / time.Second)
		if seconds > maxSeconds {
			return maxRetryAfterDelay, true
		}
		return time.Duration(seconds) * time.Second, true
	}
	when, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	delay := when.Sub(now)
	if delay < 0 {
		return 0, true
	}
	if delay > maxRetryAfterDelay {
		return maxRetryAfterDelay, true
	}
	return delay, true
}

// retryDelayExceedsDeadline reports whether waiting delay would already be
// longer than the remaining context budget. In that case retrying is futile;
// the current error is returned without sleeping until the deadline.
func retryDelayExceedsDeadline(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 || ctx == nil {
		return false
	}
	deadline, ok := ctx.Deadline()
	return ok && time.Until(deadline) <= delay
}

// classifyRequestError attaches ErrCanceled or ErrTimeout to transport-layer
// failures while preserving the original cause for errors.Is/As checks.
func classifyRequestError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %w", ErrCanceled, err)
	}
	if ctx != nil && errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("%w: %w", ErrCanceled, ctx.Err())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	if ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrTimeout, ctx.Err())
	}
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	return err
}

func (c *Client) postForm(ctx context.Context, path, referer, op string, form url.Values, retryable bool) ([]byte, error) {
	return c.request(ctx, http.MethodPost, path, nil, form, referer, "application/json", op, "", "", "", retryable)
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
