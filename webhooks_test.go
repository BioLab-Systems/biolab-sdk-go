package biolabrun

import (
	"encoding/json"
	"errors"
	"hash/crc32"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func crc32Of(b []byte) uint32 { return crc32.Checksum(b, castagnoli) }

func TestWebhookCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(sharedRoot(), "testdata", "webhooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		ToleranceSeconds int `json:"toleranceSeconds"`
		Cases            []struct {
			Name      string `json:"name"`
			Secret    string `json:"secret"`
			ID        string `json:"id"`
			Timestamp int64  `json:"timestamp"`
			Now       int64  `json:"now"`
			Body      string `json:"body"`
			Signature string `json:"signature"`
			Valid     bool   `json:"valid"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) == 0 {
		t.Fatal("no webhook cases")
	}
	for _, tc := range data.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			h := http.Header{}
			h.Set("webhook-id", tc.ID)
			h.Set("webhook-timestamp", strconv.FormatInt(tc.Timestamp, 10))
			h.Set("webhook-signature", tc.Signature)
			ev, err := VerifyWebhook(tc.Secret, h, []byte(tc.Body),
				WithNow(time.Unix(tc.Now, 0)), WithTolerance(time.Duration(data.ToleranceSeconds)*time.Second))
			if tc.Valid {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				if ev.ID != tc.ID || ev.Type == "" {
					t.Fatalf("unexpected event %+v", ev)
				}
				return
			}
			var we *WebhookError
			if !errors.As(err, &we) {
				t.Fatalf("want *WebhookError, got %T %v", err, err)
			}
		})
	}
}

func TestWebhookMissingHeaders(t *testing.T) {
	_, err := VerifyWebhook("whsec_AAECAwQFBgcICQoLDA0ODxAREhMUFRYX", http.Header{}, []byte("{}"))
	var we *WebhookError
	if !errors.As(err, &we) {
		t.Fatalf("want *WebhookError, got %v", err)
	}
}
