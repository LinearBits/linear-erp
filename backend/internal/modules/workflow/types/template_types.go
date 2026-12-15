package types

import (
	"encoding/json"
	"time"
)

const (
	TemplateScopePlatform = "platform"
	TemplateScopeTenant   = "tenant"
	TemplateScopeCompany  = "company"

	LogicSourceCompany = "company_override"
)

// PlatformLogicTemplate is a global logic bundle template (no tenant/company scope).
type PlatformLogicTemplate struct {
	ID             string          `json:"id"`
	LogicKey       string          `json:"logicKey"`
	VariantKey     string          `json:"variantKey,omitempty"`
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	Tags           []string        `json:"tags,omitempty"`
	Representation string          `json:"representation"`
	TableContent   json.RawMessage `json:"tableContent,omitempty"`
	GraphData      json.RawMessage `json:"graphData,omitempty"`
	InputSchema    json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema   json.RawMessage `json:"outputSchema,omitempty"`
	Version        int             `json:"version"`
	Status         string          `json:"status"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// TenantLogicTemplate is a tenant-default logic bundle forked from platform.
type TenantLogicTemplate struct {
	PlatformLogicTemplate
	TenantID                 string `json:"tenantId"`
	SourcePlatformTemplateID string `json:"sourcePlatformTemplateId,omitempty"`
	SourcePlatformVersion    int    `json:"sourcePlatformVersion,omitempty"`
}

// PlatformWorkflowTemplate is a global workflow starter template.
type PlatformWorkflowTemplate struct {
	ID          string          `json:"id"`
	TemplateKey string          `json:"templateKey"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
	Trigger     string          `json:"trigger,omitempty"`
	Category    string          `json:"category,omitempty"`
	Data        json.RawMessage `json:"data"`
	Version     int             `json:"version"`
	Status      string          `json:"status"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// TenantWorkflowTemplate is a tenant-default workflow template forked from platform.
type TenantWorkflowTemplate struct {
	PlatformWorkflowTemplate
	TenantID                 string `json:"tenantId"`
	SourcePlatformTemplateID string `json:"sourcePlatformTemplateId,omitempty"`
	SourcePlatformVersion    int    `json:"sourcePlatformVersion,omitempty"`
}

// TemplateProvenance describes where a resolved bundle/template came from.
type TemplateProvenance struct {
	Source             string `json:"source"` // platform, tenant, company
	Customized         bool   `json:"customized"`
	SourceTemplateID   string `json:"sourceTemplateId,omitempty"`
	SourceVersion      int    `json:"sourceVersion,omitempty"`
	InheritedFrom      string `json:"inheritedFrom,omitempty"` // platform or tenant when not customized
	PlatformTemplateID string `json:"platformTemplateId,omitempty"`
	TenantTemplateID   string `json:"tenantTemplateId,omitempty"`
}

// WorkflowStarterTemplate is an installable workflow starter: a built-in
// approval chain starter, or a platform or tenant tier template.
type WorkflowStarterTemplate struct {
	ID          string `json:"id"`
	TemplateKey string `json:"templateKey"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Trigger     string `json:"trigger,omitempty"`
	Category    string `json:"category,omitempty"`
	Kind        string `json:"kind,omitempty"`
	// RecordType and ApprovalStages describe an approval starter: the record
	// type its chain approves and the stages, each decided by a company role
	// (a role code such as manager), installed as they are.
	RecordType     string                 `json:"recordType,omitempty"`
	ApprovalStages []ApprovalStarterStage `json:"approvalStages,omitempty"`
	Tags           []string               `json:"tags,omitempty"`
	Source         string                 `json:"source"`
}

// ApprovalStarterStage is one stage of an approval starter: its name and the
// role code that decides it.
type ApprovalStarterStage struct {
	Name string `json:"name"`
	Role string `json:"role"`
}
