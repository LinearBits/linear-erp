package http

import "github.com/LinearBits/linear-erp/internal/platform/pagination"

const (
	DefaultPageSize = pagination.DefaultPageSize
	MaxPageSize     = pagination.MaxPageSize
)

// PageRequest represents a standardized pagination request.
type PageRequest struct {
	Page int    `json:"page"` // 1-based page number
	Size int    `json:"size"` // items per page
	Sort string `json:"sort"` // e.g. "created_at:desc"
}

// Normalize clamps the page and size to valid ranges and returns the
// SQL-compatible limit and offset values.
func (p PageRequest) Normalize() (limit int32, offset int32) {
	resolved := pagination.Resolve(p.Page, p.Size)
	return resolved.Size, resolved.Offset
}

// NormalizedSize returns the clamped size.
func (p PageRequest) NormalizedSize() int {
	return int(pagination.Resolve(1, p.Size).Size)
}

// NormalizedPage returns at least 1.
func (p PageRequest) NormalizedPage() int {
	if p.Page < 1 {
		return 1
	}
	return p.Page
}

// PaginationMeta is the canonical pagination metadata block for list endpoints.
type PaginationMeta struct {
	Total   int64 `json:"total"`
	Page    int   `json:"page"`
	Size    int   `json:"size"`
	HasMore bool  `json:"has_more"`
}

// PaginatedResponse is the canonical list envelope: data items plus meta.
type PaginatedResponse[T any] struct {
	Data T              `json:"data"`
	Meta PaginationMeta `json:"meta"`
}

// ListMetaForItems builds pagination metadata for a full in-memory list (page 1, no further pages).
func ListMetaForItems(count int) PaginationMeta {
	if count < 0 {
		count = 0
	}
	return PaginationMeta{
		Total:   int64(count),
		Page:    1,
		Size:    count,
		HasMore: false,
	}
}
