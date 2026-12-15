package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// StripeAPIBase is Stripe's REST API root.
const StripeAPIBase = "https://api.stripe.com"

// stripeRequestTimeout bounds one Stripe API call.
const stripeRequestTimeout = 15 * time.Second

// StripeClient is the part of the Stripe API billing calls: customers,
// Checkout and the customer portal.
type StripeClient struct {
	egress    pluginkit.EgressPort
	secretKey string
	baseURL   string
}

// NewStripeClient returns a client, or nil when no secret key is configured.
func NewStripeClient(egress pluginkit.EgressPort, secretKey, baseURL string) *StripeClient {
	if strings.TrimSpace(secretKey) == "" {
		return nil
	}
	return &StripeClient{egress: egress, secretKey: secretKey, baseURL: strings.TrimRight(baseURL, "/")}
}

type checkoutParams struct {
	CustomerID string
	PriceID    string
	TenantID   string
	PlanCode   string
	SuccessURL string
	CancelURL  string
}

// CreateCustomer creates the tenant's Stripe customer. The idempotency key
// makes concurrent first checkouts share one customer.
func (c *StripeClient) CreateCustomer(ctx context.Context, tenantID, name string) (string, error) {
	form := url.Values{}
	form.Set("metadata[tenant_id]", tenantID)
	if name != "" {
		form.Set("name", name)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.post(ctx, "/v1/customers", "customer-"+tenantID, form, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// CreateCheckoutSession starts a subscription checkout and returns its URL.
// The subscription carries tenant_id and plan_code so its webhooks map back.
func (c *StripeClient) CreateCheckoutSession(ctx context.Context, p checkoutParams) (string, error) {
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("customer", p.CustomerID)
	form.Set("client_reference_id", p.TenantID)
	form.Set("line_items[0][price]", p.PriceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("success_url", p.SuccessURL)
	form.Set("cancel_url", p.CancelURL)
	form.Set("subscription_data[metadata][tenant_id]", p.TenantID)
	form.Set("subscription_data[metadata][plan_code]", p.PlanCode)
	var out struct {
		URL string `json:"url"`
	}
	if err := c.post(ctx, "/v1/checkout/sessions", "", form, &out); err != nil {
		return "", err
	}
	return out.URL, nil
}

// CreatePortalSession opens the Stripe customer portal and returns its URL.
func (c *StripeClient) CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("return_url", returnURL)
	var out struct {
		URL string `json:"url"`
	}
	if err := c.post(ctx, "/v1/billing_portal/sessions", "", form, &out); err != nil {
		return "", err
	}
	return out.URL, nil
}

func (c *StripeClient) post(ctx context.Context, path, idempotencyKey string, form url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, stripeRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.egress.Do(ctx, req)
	if err != nil {
		return fmt.Errorf("stripe %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("stripe %s: read response: %w", path, err)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &e); err != nil || strings.TrimSpace(e.Error.Message) == "" {
			snippet := strings.TrimSpace(string(body))
			if len(snippet) > 512 {
				snippet = snippet[:512]
			}
			if snippet == "" {
				snippet = "unreadable error body"
			}
			return fmt.Errorf("stripe %s: status %d: %s", path, resp.StatusCode, snippet)
		}
		return fmt.Errorf("stripe %s: status %d: %s", path, resp.StatusCode, e.Error.Message)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("stripe %s: decode response: %w", path, err)
	}
	return nil
}
