// Package service keeps private files with business records.
package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxFileNameRunes = 150

// Records opens any business record under the caller's rights to it
// (entityaccess.Service).
type Records interface {
	Open(ctx context.Context, entity, id string) (map[string]any, error)
	ShowsAll(ctx context.Context, entity string, row map[string]any) bool
	InScopeFor(ctx context.Context, entity string, row map[string]any, action string) bool
}

// Rows moves the version of a business record.
type Rows interface {
	Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error)
}

// Service is the attachments service.
type Service struct {
	pool     db.Pool
	tx       db.TxManager
	repo     types.Repository
	files    storage.Storage
	records  Records
	rows     Rows
	authz    plugincaps.AuthorizationPort
	audit    audit.Writer
	maxBytes int64
}

// New returns the service. maxBytes bounds one file.
func New(pool db.Pool, tx db.TxManager, repo types.Repository, files storage.Storage, records Records, rows Rows, authz plugincaps.AuthorizationPort, log audit.Writer, maxBytes int64) *Service {
	if log == nil {
		log = audit.NullWriter{}
	}
	return &Service{pool: pool, tx: tx, repo: repo, files: files, records: records, rows: rows, authz: authz, audit: log, maxBytes: maxBytes}
}

// MaxBytes is the size limit of one file.
func (s *Service) MaxBytes() int64 { return s.maxBytes }

// List returns the files of a record the caller may open.
func (s *Service) List(ctx context.Context, req types.ListRequest) (*types.RecordFiles, error) {
	a, err := s.open(ctx, req.EntityType, req.EntityID)
	if err != nil {
		return nil, err
	}
	out := &types.RecordFiles{
		Items: []types.Attachment{}, CanAdd: a.canEdit, CanRemove: a.canRemove, KeepReason: a.keep, Refused: a.refused,
		MaxBytes: s.maxBytes, MaxFiles: types.MaxFilesPerRecord,
	}
	if a.refused != "" {
		return out, nil
	}
	scope := tenant.FromContext(ctx)
	if out.Items, err = s.repo.List(ctx, scope.TenantID, scope.CompanyID, a.entity, a.id); err != nil {
		return nil, apperr.Internal("list attachments", err)
	}
	ids := make([]string, 0, len(out.Items))
	for _, f := range out.Items {
		if f.UploadedByID != "" {
			ids = append(ids, f.UploadedByID)
		}
	}
	names, err := s.repo.UserNames(ctx, scope.TenantID, ids)
	if err != nil {
		return nil, apperr.Internal("read uploader names", err)
	}
	for i := range out.Items {
		out.Items[i].UploadedBy = names[out.Items[i].UploadedByID]
	}
	return out, nil
}

// CheckAdd reports whether the caller may add a file to the record, before its
// body is read.
func (s *Service) CheckAdd(ctx context.Context, entityType, entityID string) error {
	_, err := s.addTo(ctx, entityType, entityID)
	return err
}

func (s *Service) addTo(ctx context.Context, entityType, entityID string) (*recordAccess, error) {
	a, err := s.open(ctx, entityType, entityID)
	if err != nil {
		return nil, err
	}
	if a.refused != "" {
		return nil, apperr.Forbidden(a.refused)
	}
	if !a.canEdit {
		return nil, apperr.Forbidden("You can open this record but not change it, so you cannot add a file to it.")
	}
	return a, nil
}

// Add keeps a file with a record. The same upload sent again is the same file.
func (s *Service) Add(ctx context.Context, req types.AddRequest) (*types.Attachment, error) {
	a, err := s.addTo(ctx, req.EntityType, req.EntityID)
	if err != nil {
		return nil, err
	}
	switch req.Kind {
	case "":
		req.Kind = types.KindFile
	case types.KindFile, types.KindReceipt:
	default:
		return nil, apperr.Validation("kind must be file or receipt")
	}
	if req.SizeBytes <= 0 {
		return nil, apperr.Validation("the file is empty")
	}
	if req.SizeBytes > s.maxBytes {
		return nil, apperr.PayloadTooLarge("file too large")
	}
	scope := tenant.FromContext(ctx)
	req.UploadKey = strings.TrimSpace(req.UploadKey)
	if len(req.UploadKey) > 100 {
		return nil, apperr.Validation("upload_id is too long")
	}
	if done, err := s.uploaded(ctx, scope, a, req); done != nil || err != nil {
		return done, err
	}
	f := s.newFile(scope.TenantID, scope.CompanyID, a.entity, a.id, req)
	f.UploadedByID = scope.UserID
	if err := s.files.Upload(ctx, f.StorageKey, req.Body, f.ContentType); err != nil {
		return nil, apperr.Internal("store file", err)
	}
	stored := false
	// Read committed: the count of the record's files is taken after the lock,
	// so it must see what the uploads that held it before stored.
	err = db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		return postgres.WithAudit(ctx, s.pool, func(ctx context.Context) (*audit.Entry, error) {
			if stored, err = s.repo.Insert(ctx, f, types.MaxFilesPerRecord); err != nil || !stored {
				return nil, err
			}
			if err := s.moveCheckedRecord(ctx, a); err != nil {
				return nil, err
			}
			if err := crud.PublishCreated(ctx, fileEntity, f.ID, fileRecord(a.name, f)); err != nil {
				return nil, err
			}
			return fileEntry(ctx, a.name, f, "file_added", nil), nil
		})
	})
	if err != nil || !stored {
		s.discard(ctx, f.StorageKey)
	}
	if err != nil {
		return nil, err
	}
	if !stored {
		done, err := s.uploaded(ctx, scope, a, req)
		if done == nil && err == nil {
			err = apperr.Conflict("this upload is already being stored; try again")
		}
		return done, err
	}
	return f, nil
}

// uploaded returns the file an earlier request with the same upload key stored.
func (s *Service) uploaded(ctx context.Context, scope tenant.Scope, a *recordAccess, req types.AddRequest) (*types.Attachment, error) {
	if req.UploadKey == "" {
		return nil, nil
	}
	f, err := s.repo.ByUploadKey(ctx, scope.TenantID, scope.CompanyID, req.UploadKey)
	if err != nil {
		return nil, apperr.Internal("read attachment", err)
	}
	if f == nil {
		return nil, nil
	}
	if f.EntityType != a.entity || f.EntityID != a.id || f.SHA256 != req.SHA256 {
		return nil, apperr.Conflict("this upload id was used for another file")
	}
	if f.RemovedAt != nil {
		return nil, apperr.Conflict("this file was added and then removed; choose it again to add it once more")
	}
	return f, nil
}

func (s *Service) newFile(tenantID, companyID, entity, id string, req types.AddRequest) *types.Attachment {
	return &types.Attachment{
		ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyID, EntityType: entity, EntityID: id, Kind: req.Kind,
		StorageKey: path.Join(storage.PrivateFolder(tenantID), companyID, uuid.NewString()),
		FileName:   cleanFileName(req.FileName), ContentType: req.ContentType, SizeBytes: req.SizeBytes, SHA256: req.SHA256, UploadKey: req.UploadKey,
	}
}

// Open returns a file and its bytes to a caller who may open its record. The
// read is written to the record's audit log. The caller closes the body.
func (s *Service) Open(ctx context.Context, id string) (*types.Attachment, io.ReadCloser, error) {
	f, a, err := s.file(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	body, err := s.files.Download(ctx, f.StorageKey)
	if storage.IsNotFound(err) {
		return nil, nil, errNoFile
	}
	if err != nil {
		return nil, nil, apperr.Internal("read file", err)
	}
	s.audit.WriteEntry(ctx, *fileEntry(ctx, a.name, f, "file_opened", nil))
	return f, body, nil
}

// Remove takes a file off its record. Its bytes go after types.PurgeAfter.
func (s *Service) Remove(ctx context.Context, req types.RemoveRequest) (map[string]any, error) {
	f, a, err := s.file(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(req.Reason)
	switch {
	case !a.canEdit:
		return nil, apperr.Forbidden("You can open this record but not change it, so you cannot remove its files.")
	case f.Kind == types.KindIssued:
		return nil, apperr.Conflict("This is the document as it was issued, so it stays with the record.")
	case !a.canRemove:
		return nil, apperr.Conflict(a.keep)
	case reason == "":
		return nil, apperr.Validation("say why the file is removed")
	case len([]rune(reason)) > 500:
		return nil, apperr.Validation("the reason is too long")
	}
	scope := tenant.FromContext(ctx)
	removed := false
	err = postgres.WithAudit(ctx, s.pool, func(ctx context.Context) (*audit.Entry, error) {
		if removed, err = s.repo.Remove(ctx, scope.TenantID, scope.CompanyID, f.ID, scope.UserID, reason); err != nil || !removed {
			return nil, err
		}
		if err := s.moveCheckedRecord(ctx, a); err != nil {
			return nil, err
		}
		record := fileRecord(a.name, f)
		record["removal_reason"], record["removed_by_id"] = reason, scope.UserID
		if err := crud.PublishDeleted(ctx, fileEntity, f.ID, record); err != nil {
			return nil, err
		}
		return fileEntry(ctx, a.name, f, "file_removed", map[string]any{"removal_reason": reason}), nil
	})
	if err != nil {
		return nil, apperr.Wrap("remove attachment", err)
	}
	if !removed {
		return nil, errNoFile
	}
	return map[string]any{"id": f.ID, "removed": true}, nil
}

// Purge deletes the bytes of files removed more than types.PurgeAfter ago.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	due, err := s.repo.DuePurge(ctx, now.Add(-types.PurgeAfter), 1000)
	if err != nil {
		return err
	}
	var failed []error
	for _, f := range due {
		if ctx.Err() != nil {
			failed = append(failed, ctx.Err())
			break
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: f.TenantID, CompanyID: f.CompanyID})
		if err := s.files.Delete(scoped, f.StorageKey); err != nil && !storage.IsNotFound(err) {
			failed = append(failed, fmt.Errorf("purge attachment %s: %w", f.ID, err))
			continue
		}
		if err := s.repo.MarkPurged(scoped, f.TenantID, f.ID); err != nil {
			failed = append(failed, fmt.Errorf("mark attachment %s purged: %w", f.ID, err))
		}
	}
	return errors.Join(failed...)
}

// CountRecordFiles implements plugincaps.AttachmentsPort.
func (s *Service) CountRecordFiles(ctx context.Context, tenantID, companyID, entityType string, entityIDs []string) (map[string]int, error) {
	return s.repo.Count(ctx, tenantID, companyID, normalize(entityType), entityIDs)
}

// KeepIssuedDocument implements plugincaps.AttachmentsPort.
func (s *Service) KeepIssuedDocument(ctx context.Context, doc plugincaps.IssuedDocument) (*plugincaps.RecordFile, error) {
	entity := normalize(doc.EntityType)
	kept, err := s.repo.Issued(ctx, doc.TenantID, doc.CompanyID, entity, doc.EntityID)
	if err != nil {
		return nil, err
	}
	if kept != nil {
		return recordFile(kept), nil
	}
	sum := sha256.Sum256(doc.Content)
	f := s.newFile(doc.TenantID, doc.CompanyID, entity, doc.EntityID, types.AddRequest{
		Kind: types.KindIssued, FileName: doc.FileName, ContentType: doc.ContentType, SizeBytes: int64(len(doc.Content)), SHA256: hex.EncodeToString(sum[:]),
	})
	f.UploadedByID = tenant.FromContext(ctx).UserID
	if err := s.files.Upload(ctx, f.StorageKey, bytes.NewReader(doc.Content), f.ContentType); err != nil {
		return nil, apperr.Internal("store file", err)
	}
	stored := false
	// Read committed: a copy kept at the same moment is met as one, not as a
	// serialization failure.
	err = db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		stored, err = s.repo.Insert(ctx, f, 0)
		return err
	})
	if err == nil && stored {
		return recordFile(f), nil
	}
	s.discard(ctx, f.StorageKey)
	if err != nil {
		return nil, err
	}
	if kept, err = s.repo.Issued(ctx, doc.TenantID, doc.CompanyID, entity, doc.EntityID); err != nil {
		return nil, err
	}
	if kept == nil {
		return nil, apperr.Conflict("this document is already being issued; try again")
	}
	return recordFile(kept), nil
}

// IssuedDocument implements plugincaps.AttachmentsPort.
func (s *Service) IssuedDocument(ctx context.Context, tenantID, companyID, entityType, entityID string) (*plugincaps.RecordFile, []byte, error) {
	f, err := s.repo.Issued(ctx, tenantID, companyID, normalize(entityType), entityID)
	if err != nil || f == nil {
		return nil, nil, err
	}
	body, err := s.files.Download(ctx, f.StorageKey)
	if err != nil {
		return nil, nil, apperr.Internal("read file", err)
	}
	defer body.Close()
	content, err := io.ReadAll(io.LimitReader(body, f.SizeBytes+1))
	if err != nil {
		return nil, nil, apperr.Internal("read file", err)
	}
	if sum := sha256.Sum256(content); hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, nil, apperr.Internal("the stored document does not match its checksum", nil)
	}
	return recordFile(f), content, nil
}

// discard removes bytes no row points at, even when the request was cancelled.
func (s *Service) discard(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.files.Delete(ctx, key); err != nil && !storage.IsNotFound(err) {
		logging.LogInfraFailure(ctx, "attachments.discard_failed", "attachments.Service.discard", "storage_delete", err)
	}
}

func recordFile(f *types.Attachment) *plugincaps.RecordFile {
	return &plugincaps.RecordFile{
		ID: f.ID, EntityType: f.EntityType, EntityID: f.EntityID, Kind: f.Kind, FileName: f.FileName, ContentType: f.ContentType,
		SizeBytes: f.SizeBytes, SHA256: f.SHA256, CreatedAt: f.CreatedAt,
	}
}

const fileEntity = "Attachment"

// fileRecord is a file as the company's workflows read it, with the record it
// is kept with. Where its bytes are stays on the server.
func fileRecord(entity string, f *types.Attachment) map[string]any {
	return map[string]any{
		"id": f.ID, "tenant_id": f.TenantID, "company_id": f.CompanyID,
		"record_type": recordfields.Spelled(entity), "record_id": f.EntityID,
		"kind": f.Kind, "file_name": f.FileName, "content_type": f.ContentType, "size_bytes": f.SizeBytes,
		"uploaded_by_id": f.UploadedByID, "created_at": f.CreatedAt,
	}
}

func fileEntry(ctx context.Context, entity string, f *types.Attachment, action string, extra map[string]any) *audit.Entry {
	entry := audit.NewEntry(ctx, entity, f.EntityID, action)
	entry.PluginID = types.ModuleID
	entry.Metadata = map[string]any{"file_id": f.ID, "file_name": f.FileName, "sha256": f.SHA256}
	for k, v := range extra {
		entry.Metadata[k] = v
	}
	return &entry
}

// cleanFileName is a name safe to show and to save under: no folders, no
// control or direction marks (which can disguise an extension), of a sensible
// length with its extension kept.
func cleanFileName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, name))
	if runes := []rune(name); len(runes) > maxFileNameRunes {
		ext := []rune(path.Ext(name))
		if len(ext) > 10 {
			ext = nil
		}
		name = string(runes[:maxFileNameRunes-len(ext)]) + string(ext)
	}
	if strings.Trim(name, ". ") == "" {
		return "file"
	}
	return name
}
