package store

import (
	"time"

	"github.com/google/uuid"
)

// BaseModel is embedded by most tenant-scoped entities. Version is optional for
// optimistic locking; the entity_versions table (migration 000015) can back it when used.
// Archive fields: entities that support archive use Archived/ArchivedAt/ArchivedByID;
// ArchiveReason is optional for audit. See docs/archive-vs-delete-policy.md.
type BaseModel struct {
	ID            string     `json:"id"                       db:"id"`
	TenantID      string     `json:"tenant_id,omitempty"      db:"tenant_id"`
	CompanyID     string     `json:"company_id,omitempty"     db:"company_id"`
	CreatedAt     time.Time  `json:"created_at"               db:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"               db:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"     db:"deleted_at"`
	CreatedByID   string     `json:"created_by_id,omitempty"  db:"created_by_id"`
	CreatedBy     string     `json:"created_by,omitempty"     db:"created_by"`
	IsSample      bool       `json:"is_sample,omitempty"     db:"is_sample"`
	Version       int64      `json:"version,omitempty"        db:"version"` // optional; for optimistic locking
	Archived      bool       `json:"archived"                 db:"archived"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"    db:"archived_at"`
	ArchivedByID  string     `json:"archived_by_id,omitempty" db:"archived_by_id"`
	ArchiveReason string     `json:"archive_reason,omitempty" db:"archive_reason"`
}

func NewBaseModel(tenantID, companyID string) BaseModel {
	now := time.Now()
	return BaseModel{
		ID:        uuid.New().String(),
		TenantID:  tenantID,
		CompanyID: companyID,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

type Pagination struct {
	Page   int32 `json:"page"`
	Size   int32 `json:"size"`
	Limit  int32 `json:"limit"`
	Offset int32 `json:"offset"`
}

type SortOption struct {
	Field string `json:"field"`
	Desc  bool   `json:"desc"`
}

type FilterOption struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

type AggregationOption struct {
	Field string `json:"field"`
	Type  string `json:"type"` // sum, avg, count, min, max
	Alias string `json:"alias"`
}

type GroupOption struct {
	Field        string `json:"field"`
	DateGrouping string `json:"date_grouping,omitempty"` // day, month, year
}

type ListResult[T any] struct {
	Items        []T            `json:"items"`
	Total        int64          `json:"total"`
	Aggregations map[string]any `json:"aggregations,omitempty"`
}
