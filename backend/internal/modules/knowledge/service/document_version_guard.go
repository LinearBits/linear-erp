package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DocumentVersionService numbers each stored version of a document.
type DocumentVersionService struct {
	*crud.CompositeService
	tx db.TxManager
}

// Create stores the document's next version.
func (s *DocumentVersionService) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	var row map[string]any
	err := db.WithReadCommittedTx(ctx, s.tx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		row, err = s.CompositeService.Create(txCtx, data)
		return err
	})
	return row, err
}

func NewDocumentVersionService(deps pluginkit.ServiceDeps) *DocumentVersionService {
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	cfg := crud.EntityConfigFor("DocumentVersion", "knowledge")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.Validators = crud.RequireFields("document_id", "version_number")
	// The client numbers a version from documents.version, which no write can
	// set (version is the row's lock counter): every version came out as "1".
	// The number is the document's next one.
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		documentID := strings.TrimSpace(crud.Stringify(data["document_id"]))
		if documentID == "" {
			return nil
		}
		// A version is part of a save of the document: it names one of this
		// company's documents, kept by someone who may edit it.
		if !managesArticles(ctx, authz) {
			return apperr.Forbidden("a version is kept by someone who may edit the document")
		}
		if doc, err := deps.CRUD.Get(ctx, "Document", documentID); err != nil || doc == nil {
			if err != nil && !apperr.IsNotFound(err) && !apperr.IsBadRequest(err) {
				return err
			}
			return apperr.Validation("a version needs a document that exists")
		}
		delete(data, "created_by_name")
		if name := documentUserName(ctx, deps, strings.TrimSpace(tenant.FromContext(ctx).UserID)); name != "" {
			data["created_by_name"] = name
		}
		// Two saves of one document both counted N and both wrote N+1. The
		// transaction lock makes the second count wait for the first insert. Create
		// runs at read committed, so that count sees that insert.
		if tx := db.TxFromContext(ctx); tx != nil {
			if _, err := tx.Exec(ctx,
				"SELECT pg_advisory_xact_lock(hashtextextended('knowledge-document-version:' || $1::text, 0))",
				documentID,
			); err != nil {
				return fmt.Errorf("lock document versions: %w", err)
			}
		}
		stored, err := deps.CRUD.Count(ctx, "DocumentVersion", map[string]any{"document_id": documentID})
		if err != nil {
			return err
		}
		data["version_number"] = strconv.FormatInt(stored+1, 10)
		return nil
	}
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error {
		return documentVersionRewriteForbidden()
	}
	cfg.BeforeDelete = func(context.Context, string) error {
		return documentVersionRewriteForbidden()
	}
	return &DocumentVersionService{CompositeService: crud.NewCompositeServiceFromDeps(cfg, deps), tx: deps.TxMgr}
}

func documentVersionRewriteForbidden() error {
	return apperr.Forbidden("a document save appends a version; a later save cannot rewrite it")
}
