package biolabrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is this SDK's version, sent in the User-Agent header.
const Version = "0.1.0"

const (
	// DefaultBaseURL is the live API.
	DefaultBaseURL = "https://api.biolab.run/v1"
	// TestBaseURL is the test API, selected by WithTest.
	TestBaseURL = "https://test.biolab.run/api/public/v1"
	// DefaultTimeout bounds each HTTP attempt.
	DefaultTimeout = 60 * time.Second
	// DefaultMaxRetries is how many times a retryable answer is retried.
	DefaultMaxRetries = 3

	userAgent  = "biolab-sdk-go/" + Version
	maxBackoff = 8 * time.Second
)

// Client calls the BioLab.run public API. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
	timeout    time.Duration
}

type config struct {
	apiKey     string
	test       bool
	baseURL    string
	httpClient *http.Client
	maxRetries int
	timeout    time.Duration
}

// Option configures a Client made by NewClient.
type Option func(*config)

// WithAPIKey sets the API key (blr_…). Without it the client reads
// BIOLAB_API_KEY, or BIOLAB_TEST_API_KEY when WithTest is given.
func WithAPIKey(key string) Option { return func(c *config) { c.apiKey = key } }

// WithTest selects the test API and its key variable, BIOLAB_TEST_API_KEY.
func WithTest() Option { return func(c *config) { c.test = true } }

// WithBaseURL overrides the API address, live or test.
func WithBaseURL(u string) Option { return func(c *config) { c.baseURL = u } }

// WithHTTPClient sets the HTTP client used for every request.
func WithHTTPClient(h *http.Client) Option { return func(c *config) { c.httpClient = h } }

// WithMaxRetries sets how many times 429 and 5xx answers are retried; 0 turns
// retries off.
func WithMaxRetries(n int) Option {
	return func(c *config) {
		if n < 0 {
			n = 0
		}
		c.maxRetries = n
	}
}

// WithTimeout bounds each HTTP attempt. Zero or less keeps the default.
func WithTimeout(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// ErrNoAPIKey is returned by NewClient when no key was given or found in the
// environment.
var ErrNoAPIKey = errors.New("biolabrun: no API key; pass WithAPIKey or set BIOLAB_API_KEY (BIOLAB_TEST_API_KEY with WithTest)")

// NewClient makes a client. It fails at once, rather than at the first call,
// when no API key can be found.
func NewClient(opts ...Option) (*Client, error) {
	cfg := config{maxRetries: DefaultMaxRetries, timeout: DefaultTimeout}
	for _, o := range opts {
		o(&cfg)
	}
	key := cfg.apiKey
	if key == "" {
		if cfg.test {
			key = os.Getenv("BIOLAB_TEST_API_KEY")
		} else {
			key = os.Getenv("BIOLAB_API_KEY")
		}
	}
	if key == "" {
		return nil, ErrNoAPIKey
	}
	base := DefaultBaseURL
	if cfg.test {
		base = TestBaseURL
	}
	if cfg.baseURL != "" {
		base = cfg.baseURL
	}
	hc := cfg.httpClient
	if hc == nil {
		hc = &http.Client{}
	}
	return &Client{
		apiKey:     key,
		baseURL:    strings.TrimRight(base, "/"),
		httpClient: hc,
		maxRetries: cfg.maxRetries,
		timeout:    cfg.timeout,
	}, nil
}

type idempotencyKeyCtx struct{}

// WithIdempotencyKey returns a context that sends the key as the
// Idempotency-Key header. A POST or PATCH carrying one is retried like a GET,
// since the API then treats a repeat as the same request.
func WithIdempotencyKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, idempotencyKeyCtx{}, key)
}

func idempotencyKey(ctx context.Context) string {
	k, _ := ctx.Value(idempotencyKeyCtx{}).(string)
	return k
}

// request describes one API call.
type request struct {
	method string
	path   string
	query  url.Values
	body   any
	header http.Header
	// safeToRepeat marks POST operations the API documents as safe to repeat.
	safeToRepeat bool
	// accept overrides the Accept header, for the binary download.
	accept string
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *Client) retryable(ctx context.Context, r *request) bool {
	switch r.method {
	case http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodHead:
		return true
	}
	return r.safeToRepeat || idempotencyKey(ctx) != ""
}

func retryableStatus(s int) bool {
	switch s {
	case 429, 500, 502, 503, 504:
		return true
	}
	return false
}

// do sends a request, retrying where the contract allows, and returns the
// answer of a 2xx or an *APIError.
func (c *Client) do(ctx context.Context, r *request) (*response, error) {
	var payload []byte
	if r.body != nil {
		var err error
		if payload, err = json.Marshal(r.body); err != nil {
			return nil, err
		}
	}
	u := c.baseURL + r.path
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	tries := 1
	if c.retryable(ctx, r) {
		tries += c.maxRetries
	}
	for attempt := 0; ; attempt++ {
		resp, err := c.once(ctx, r, u, payload)
		if err != nil {
			return nil, err
		}
		if resp.status >= 200 && resp.status < 300 {
			return resp, nil
		}
		if !retryableStatus(resp.status) || attempt+1 >= tries {
			return nil, newAPIError(resp)
		}
		if err := sleep(ctx, retryDelay(resp.header, attempt)); err != nil {
			return nil, err
		}
	}
}

func (c *Client) once(ctx context.Context, r *request, u string, payload []byte) (*response, error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(actx, r.method, u, body)
	if err != nil {
		return nil, err
	}
	for k, v := range r.header {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	accept := r.accept
	if accept == "" {
		accept = "application/json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if k := idempotencyKey(ctx); k != "" {
		req.Header.Set("Idempotency-Key", k)
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, c.transportError(ctx, actx, r.method, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, c.transportError(ctx, actx, r.method, err)
	}
	return &response{status: res.StatusCode, header: res.Header, body: data}, nil
}

func (c *Client) transportError(ctx, actx context.Context, method string, err error) error {
	// The caller's own cancellation is theirs to recognise, so hand it back as is.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	timeout := errors.Is(actx.Err(), context.DeadlineExceeded)
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		timeout = true
	}
	return &ConnectionError{Method: method, Timeout: timeout, Err: err}
}

func retryDelay(h http.Header, attempt int) time.Duration {
	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		if s, err := strconv.ParseFloat(ra, 64); err == nil && s >= 0 {
			return time.Duration(s * float64(time.Second))
		}
		if t, err := http.ParseTime(ra); err == nil {
			if d := time.Until(t); d > 0 {
				return d
			}
			return 0
		}
	}
	d := time.Duration(float64(500*time.Millisecond) * float64(int64(1)<<min(attempt, 10)))
	// Full jitter spreads retries from many clients hitting the same limit.
	d = time.Duration(rand.Int64N(int64(d)) + 1)
	return min(d, maxBackoff)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// call sends a request and decodes a JSON answer into out (when out is not nil
// and the answer has a body).
func (c *Client) call(ctx context.Context, r *request, out any) error {
	resp, err := c.do(ctx, r)
	if err != nil {
		return err
	}
	if out == nil || len(bytes.TrimSpace(resp.body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(resp.body, out); err != nil {
		return &DecodeError{Status: resp.status, RequestID: resp.header.Get("X-Request-Id"), Err: err}
	}
	return nil
}

func seg(s string) string { return url.PathEscape(s) }

func listQuery(limit int, after string) url.Values {
	q := url.Values{}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if after != "" {
		q.Set("after", after)
	}
	return q
}
