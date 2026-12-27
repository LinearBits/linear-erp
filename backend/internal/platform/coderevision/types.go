package coderevision

import (
	"encoding/json"
	"time"
)

const (
	ResourceWorkflow      = "workflow"
	ResourceTemplate      = "template"
	ResourceDecisionTable = "decision_table"
	ResourceLogic         = "logic"

	ResourcePlatformLogicTemplate    = "platform_logic_template"
	ResourcePlatformWorkflowTemplate = "platform_workflow_template"
	ResourceTenantLogicTemplate      = "tenant_logic_template"
	ResourceTenantWorkflowTemplate   = "tenant_workflow_template"
	ResourceFeatureFlagBundle        = "feature_flag_bundle"
	ResourcePluginSettings           = "plugin_settings"
)

type ScopeLevel string

const (
	ScopePlatform ScopeLevel = "platform"
	ScopeTenant   ScopeLevel = "tenant"
	ScopeCompany  ScopeLevel = "company"
)

type RevisionStatus string

const (
	StatusDraft           RevisionStatus = "draft"
	StatusPendingApproval RevisionStatus = "pending_approval"
	StatusPublished       RevisionStatus = "published"
	StatusSuperseded      RevisionStatus = "superseded"
	StatusRejected        RevisionStatus = "rejected"
)

// Revision is an immutable snapshot of config/code content.
type Revision struct {
	ID             string          `json:"id"`
	TenantID       string          `json:"tenantId,omitempty"`
	CompanyID      string          `json:"companyId,omitempty"`
	ScopeLevel     ScopeLevel      `json:"scopeLevel"`
	ResourceType   string          `json:"resourceType"`
	ResourceID     string          `json:"resourceId"`
	RevisionNumber int             `json:"revisionNumber"`
	Content        json.RawMessage `json:"content"`
	ContentHash    string          `json:"contentHash"`
	ChangeSummary  string          `json:"changeSummary,omitempty"`
	Status         RevisionStatus  `json:"status"`
	SubmittedByID  string          `json:"submittedById,omitempty"`
	SubmittedAt    *time.Time      `json:"submittedAt,omitempty"`
	ApprovedByID   string          `json:"approvedById,omitempty"`
	ApprovedAt     *time.Time      `json:"approvedAt,omitempty"`
	// RejectedByID is who sent a revision that waited for approval back, or took
	// their own back.
	RejectedByID     string     `json:"rejectedById,omitempty"`
	RejectedAt       *time.Time `json:"rejectedAt,omitempty"`
	RejectionReason  string     `json:"rejectionReason,omitempty"`
	ParentRevisionID string     `json:"parentRevisionId,omitempty"`
	CreatedByID      string     `json:"createdById,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	// The names of these people, filled in for whoever reads the history.
	SubmittedByName string `json:"submittedByName,omitempty"`
	ApprovedByName  string `json:"approvedByName,omitempty"`
	RejectedByName  string `json:"rejectedByName,omitempty"`
}

// decided fills in who decided about a revision that waited for approval, and
// when. The columns approved_by_id and approved_at hold both for an approval
// and for a rejection.
func (r *Revision) decided(by string, at *time.Time) {
	if r.Status == StatusRejected {
		r.RejectedByID, r.RejectedAt = by, at
		return
	}
	r.ApprovedByID, r.ApprovedAt = by, at
}

type ListOptions struct {
	Status      RevisionStatus
	Limit       int
	OnlyPending bool
}
