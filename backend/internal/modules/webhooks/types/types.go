package types

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

type WebhookRecord struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	CompanyID string    `json:"company_id"`
	Name      string    `json:"name,omitempty"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret,omitempty"`
	Events    []string  `json:"events"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type WebhookLogRecord struct {
	ID              string         `json:"id"`
	WebhookID       string         `json:"webhook_id"`
	TenantID        string         `json:"tenant_id"`
	CompanyID       string         `json:"company_id"`
	Event           string         `json:"event"`
	URL             string         `json:"url"`
	StatusCode      int            `json:"status_code"`
	Success         bool           `json:"success"`
	Attempt         int            `json:"attempt"`
	ErrorMessage    string         `json:"error_message"`
	DurationMs      int64          `json:"duration_ms"`
	DeadLetter      bool           `json:"dead_letter"`
	IsTest          bool           `json:"is_test"`
	PayloadSnapshot map[string]any `json:"payload_snapshot,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

type RegisterWebhookRequest struct {
	TenantID  string   `json:"tenant_id"`
	CompanyID string   `json:"company_id"`
	Name      string   `json:"name,omitempty"`
	URL       string   `json:"url"`
	Events    []string `json:"events"`
	Secret    string   `json:"secret"`
}

type ListWebhooksRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	WebhookID string `json:"webhook_id,omitempty"`
	Query     string `json:"query,omitempty"`
	Sort      string `json:"sort,omitempty"`
	Page      int    `json:"page"`
	Size      int    `json:"size"`
}

type WebhookListResponse struct {
	Items []WebhookRecord `json:"items"`
	Total int             `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}

type UpdateWebhookRequest struct {
	WebhookID string   `json:"webhook_id"`
	Name      *string  `json:"name,omitempty"`
	URL       string   `json:"url"`
	Events    []string `json:"events"`
	Status    string   `json:"status"`
	Secret    string   `json:"secret"`
}

type DeleteWebhookRequest struct {
	WebhookID string `json:"webhook_id"`
}

type GetWebhookLogsRequest struct {
	WebhookID string `json:"webhook_id"`
	LogID     string `json:"log_id,omitempty"`
	Query     string `json:"query,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
	Sort      string `json:"sort,omitempty"`
	Summary   bool   `json:"summary,omitempty"`
	Page      int    `json:"page"`
	Size      int    `json:"size"`
}

type WebhookLogsResponse struct {
	Items []WebhookLogRecord `json:"items"`
	Total int                `json:"total"`
	Page  int                `json:"page"`
	Size  int                `json:"size"`
}

type ListDeadLetterLogsRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Page      int    `json:"page"`
	Size      int    `json:"size"`
}

type RetryDeadLetterRequest struct {
	LogID string `json:"log_id"`
}

// SendTestWebhookRequest sends a sample event to one webhook. Event defaults
// to the webhook's first subscribed event.
type SendTestWebhookRequest struct {
	WebhookID string `json:"webhook_id"`
	Event     string `json:"event,omitempty"`
}

// TestWebhookResult is the endpoint's answer to a test event. Without an
// answer, ErrorKind is timeout, dns, tls, refused, blocked, address or network.
type TestWebhookResult struct {
	Success           bool   `json:"success"`
	Event             string `json:"event"`
	LogID             string `json:"log_id"`
	StatusCode        int    `json:"status_code"`
	DurationMs        int64  `json:"duration_ms"`
	ResponseBody      string `json:"response_body,omitempty"`
	ResponseTruncated bool   `json:"response_truncated,omitempty"`
	ErrorKind         string `json:"error_kind,omitempty"`
	Error             string `json:"error,omitempty"`
}

type WebhookActionResponse struct {
	// Success is false when a retried delivery failed again; Message says why.
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	ID      string `json:"id,omitempty"`
}

// WebhookService manages webhook registration and delivery.
type WebhookService interface {
	crud.Service
	Logs() crud.Service
	DeliveryQueue() crud.Service
	RegisterWebhook(ctx context.Context, req RegisterWebhookRequest) (WebhookRecord, error)
	ListWebhooks(ctx context.Context, req ListWebhooksRequest) (WebhookListResponse, error)
	UpdateWebhook(ctx context.Context, req UpdateWebhookRequest) (WebhookRecord, error)
	DeleteWebhook(ctx context.Context, req DeleteWebhookRequest) (WebhookActionResponse, error)
	GetWebhookLogs(ctx context.Context, req GetWebhookLogsRequest) (WebhookLogsResponse, error)
	ListDeadLetterLogs(ctx context.Context, req ListDeadLetterLogsRequest) (WebhookLogsResponse, error)
	RetryDeadLetter(ctx context.Context, req RetryDeadLetterRequest) (WebhookActionResponse, error)
	SendTestWebhook(ctx context.Context, req SendTestWebhookRequest) (TestWebhookResult, error)
	DeliverWebhook(ctx context.Context, tenantID string, event string, payload map[string]any) error
	SubscribeToEventBus()
	StartDeliveryWorker(ctx context.Context)
	// StopDeliveryWorker signals the delivery worker to stop. Idempotent.
	StopDeliveryWorker()
}
