package plugincaps

import (
	"context"
	"time"
)

// CapAttachments is the private files kept with records.
const CapAttachments = "attachments.records"

// RecordFile is a file kept with a record.
type RecordFile struct {
	ID          string    `json:"id"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
}

// IssuedDocument is the copy of a document as the server issued it.
type IssuedDocument struct {
	TenantID    string
	CompanyID   string
	EntityType  string
	EntityID    string
	FileName    string
	ContentType string
	Content     []byte
}

// AttachmentsPort is provided by the attachments module of the kernel. It
// serves the module that owns the record, which has decided that the caller may
// see it: nothing here checks a permission.
type AttachmentsPort interface {
	// CountRecordFiles counts the files on each of the records entityIDs,
	// leaving out the ones that have none.
	CountRecordFiles(ctx context.Context, tenantID, companyID, entityType string, entityIDs []string) (map[string]int, error)
	// KeepIssuedDocument stores doc once per record: a second call returns the
	// copy the first one kept.
	KeepIssuedDocument(ctx context.Context, doc IssuedDocument) (*RecordFile, error)
	// IssuedDocument returns the kept copy and its bytes, or nil when none was.
	IssuedDocument(ctx context.Context, tenantID, companyID, entityType, entityID string) (*RecordFile, []byte, error)
}
