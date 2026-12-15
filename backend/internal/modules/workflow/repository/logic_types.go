package repository

import (
	"encoding/json"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// LogicExecution records one logic key evaluation for audit and debugging.
type LogicExecution = wftypes.LogicExecution

// LogicBundleTemplateRecord is a tenant-shared logic bundle template row.
type LogicBundleTemplateRecord struct {
	ID          string
	LogicKey    string
	Name        string
	Description string
	Tags        []string
	Content     json.RawMessage
	CreatedByID string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TriggerRow is a generic workflow trigger binding.
type TriggerRow struct {
	WorkflowID string            `json:"workflowId"`
	ResourceID string            `json:"resourceId,omitempty"`
	EndpointID string            `json:"endpointId,omitempty"`
	EmailID    string            `json:"emailId,omitempty"`
	BotID      *string           `json:"botId"`
	Provider   string            `json:"provider,omitempty"`
	Metadata   map[string]string `json:"metadata"`
	Active     bool              `json:"active"`
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}
