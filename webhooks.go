package biolabrun

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookTolerance is how far a webhook's timestamp may be from now.
const DefaultWebhookTolerance = 300 * time.Second

type verifyConfig struct {
	tolerance time.Duration
	now       func() time.Time
}

// VerifyOption adjusts VerifyWebhook.
type VerifyOption func(*verifyConfig)

// WithTolerance sets how far the webhook-timestamp may be from now, either
// way. The default is five minutes.
func WithTolerance(d time.Duration) VerifyOption {
	return func(c *verifyConfig) { c.tolerance = d }
}

// WithNow sets the time to check the timestamp against, for tests.
func WithNow(t time.Time) VerifyOption {
	return func(c *verifyConfig) { c.now = func() time.Time { return t } }
}

// VerifyWebhook checks a webhook request's Standard Webhooks signature and
// returns the event it carries. Pass the endpoint's whsec_ secret, the
// request's headers and its raw body, exactly as received: re-encoded JSON
// will not match. Any failure is a *WebhookError. Use the event's ID
// (webhook-id) to ignore repeats.
func VerifyWebhook(secret string, header http.Header, body []byte, opts ...VerifyOption) (*WebhookEvent, error) {
	cfg := verifyConfig{tolerance: DefaultWebhookTolerance, now: time.Now}
	for _, o := range opts {
		o(&cfg)
	}
	id := header.Get("webhook-id")
	ts := header.Get("webhook-timestamp")
	sigs := header.Get("webhook-signature")
	if id == "" || ts == "" || sigs == "" {
		return nil, &WebhookError{Reason: "missing webhook-id, webhook-timestamp or webhook-signature header"}
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(ts), 10, 64)
	if err != nil {
		return nil, &WebhookError{Reason: "webhook-timestamp is not a number"}
	}
	// Bounding the age stops an old, captured request being replayed.
	if d := cfg.now().Sub(time.Unix(sec, 0)); d > cfg.tolerance || -d > cfg.tolerance {
		return nil, &WebhookError{Reason: "webhook-timestamp is outside the tolerance"}
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil || len(key) == 0 {
		return nil, &WebhookError{Reason: "secret is not a whsec_ base64 key"}
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + strings.TrimSpace(ts) + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	ok := false
	// During a rotation the header carries one signature per live secret.
	for _, s := range strings.Fields(sigs) {
		version, b64, found := strings.Cut(s, ",")
		if !found || version != "v1" {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			continue
		}
		if hmac.Equal(got, want) {
			ok = true
		}
	}
	if !ok {
		return nil, &WebhookError{Reason: "no valid v1 signature"}
	}
	var ev WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, &WebhookError{Reason: "body is not a JSON event"}
	}
	return &ev, nil
}
