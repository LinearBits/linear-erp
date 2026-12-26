package webpush

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// ErrSubscriptionGone signals that the push service returned 404 or 410 and
// the subscription should be revoked.
var ErrSubscriptionGone = errors.New("webpush: subscription is no longer active")

// Subscription is one browser's Web Push endpoint and encryption keys.
type Subscription struct {
	Endpoint string
	P256DH   string
	Auth     string
}

// Message is the notification payload displayed by the service worker.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

// ValidateEndpoint checks that endpoint is a valid HTTPS URL (no embedded
// credentials, no empty host). Network-level private-IP blocking is enforced
// by safehttp during Send.
func ValidateEndpoint(endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" || len(endpoint) > 2048 {
		return errors.New("webpush: endpoint must be between 1 and 2048 characters")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("webpush: endpoint is not a valid URL")
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return errors.New("webpush: endpoint must be an https URL without credentials")
	}
	return nil
}

// Send encrypts and delivers msg to sub via VAPID-authenticated HTTPS POST
// using an SSRF-hardened HTTP client.
func Send(ctx context.Context, client *http.Client, keys *VAPIDKeys, subject string, sub Subscription, msg Message) error {
	if keys == nil {
		return errors.New("webpush: vapid keys are not configured")
	}
	if err := ValidateEndpoint(sub.Endpoint); err != nil {
		return err
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("webpush: encode message: %w", err)
	}
	body, err := Encrypt(raw, sub.P256DH, sub.Auth)
	if err != nil {
		return err
	}
	authHeader, err := keys.SignAuthorization(sub.Endpoint, subject, time.Now().UTC())
	if err != nil {
		return err
	}
	if client == nil {
		client = safehttp.NewClient(5 * time.Second)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webpush: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "300")
	req.Header.Set("Urgency", "high")
	req.Header.Set("Authorization", authHeader)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webpush: send request: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return ErrSubscriptionGone
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webpush: push service returned HTTP %d", resp.StatusCode)
	}
	return nil
}
