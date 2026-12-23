// Package types holds the attachments module's records and requests.
package types

import (
	"context"
	"io"
	"time"
)

// ModuleID is the module's plugin id.
const ModuleID = "attachments"

// What a file is to its record.
const (
	KindFile    = "file"
	KindReceipt = "receipt"
	// KindIssued is the copy of a document as the server issued it.
	KindIssued = "issued"
)

const (
	// MaxFilesPerRecord bounds the files on one record.
	MaxFilesPerRecord = 50
	// PurgeAfter is how long the bytes of a removed file are kept.
	PurgeAfter = 30 * 24 * time.Hour
)

// Attachment is one file kept with a record.
type Attachment struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"-"`
	CompanyID     string     `json:"-"`
	EntityType    string     `json:"entity_type"`
	EntityID      string     `json:"entity_id"`
	Kind          string     `json:"kind"`
	StorageKey    string     `json:"-"`
	FileName      string     `json:"file_name"`
	ContentType   string     `json:"content_type"`
	SizeBytes     int64      `json:"size_bytes"`
	SHA256        string     `json:"sha256"`
	UploadKey     string     `json:"-"`
	UploadedByID  string     `json:"uploaded_by_id,omitempty"`
	UploadedBy    string     `json:"uploaded_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	RemovedAt     *time.Time `json:"-"`
	RemovedByID   string     `json:"-"`
	RemovalReason string     `json:"-"`
}

// ListRequest names the record whose files to list.
type ListRequest struct {
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
}

// RecordFiles is a record's files, newest first, with what the caller may do.
type RecordFiles struct {
	Items     []Attachment `json:"items"`
	CanAdd    bool         `json:"can_add"`
	CanRemove bool         `json:"can_remove"`
	// KeepReason says why the files of this record cannot be removed.
	KeepReason string `json:"keep_reason,omitempty"`
	// Refused says why this record keeps no files here, or why the caller does
	// not see them.
	Refused  string `json:"refused,omitempty"`
	MaxBytes int64  `json:"max_bytes"`
	MaxFiles int    `json:"max_files"`
}

// RemoveRequest removes one file from its record.
type RemoveRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// AddRequest is a file to keep with a record. Body is read from its start.
type AddRequest struct {
	EntityType  string
	EntityID    string
	Kind        string
	FileName    string
	ContentType string
	SizeBytes   int64
	SHA256      string
	// UploadKey is the client's id of the upload: a repeat is one file.
	UploadKey string
	Body      io.Reader
}

// Repository stores attachment rows.
type Repository interface {
	// Insert stores a, refusing it past limit live files on the record. It
	// returns false when the upload, or the issued copy, is already stored.
	Insert(ctx context.Context, a *Attachment, limit int) (bool, error)
	Get(ctx context.Context, tenantID, companyID, id string) (*Attachment, error)
	ByUploadKey(ctx context.Context, tenantID, companyID, key string) (*Attachment, error)
	Issued(ctx context.Context, tenantID, companyID, entityType, entityID string) (*Attachment, error)
	List(ctx context.Context, tenantID, companyID, entityType, entityID string) ([]Attachment, error)
	Count(ctx context.Context, tenantID, companyID, entityType string, entityIDs []string) (map[string]int, error)
	// Remove marks a live file removed and reports whether it did.
	Remove(ctx context.Context, tenantID, companyID, id, byID, reason string) (bool, error)
	// DuePurge lists removed files of any tenant whose bytes are due to go.
	DuePurge(ctx context.Context, before time.Time, limit int) ([]Attachment, error)
	MarkPurged(ctx context.Context, tenantID, id string) error
	UserNames(ctx context.Context, tenantID string, ids []string) (map[string]string, error)
}
