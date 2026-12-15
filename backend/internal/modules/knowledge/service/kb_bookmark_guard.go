package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func NewKbBookmarkService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("KbBookmark", "knowledge")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		return normalizeKbBookmark(ctx, deps, data, true)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, _ string, data map[string]any) error {
		return normalizeKbBookmark(ctx, deps, data, false)
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func normalizeKbBookmark(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any, create bool) error {
	if _, ok := data["status"]; ok {
		return apperr.Validation("a bookmark does not store status")
	}
	if err := normalizeKbBookmarkList(data, create); err != nil {
		return err
	}
	return normalizeKbBookmarkDocument(ctx, deps, data, create)
}

func normalizeKbBookmarkList(data map[string]any, create bool) error {
	raw, ok := data["list_id"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			data["list_id"] = "favorites"
		}
		return nil
	}
	listID := strings.TrimSpace(conv.AsString(raw))
	if len(listID) > 128 {
		return apperr.Validation("a bookmark list name is at most 128 characters")
	}
	data["list_id"] = listID
	return nil
}

func normalizeKbBookmarkDocument(ctx context.Context, deps pluginkit.ServiceDeps, data map[string]any, create bool) error {
	raw, ok := data["document_id"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			return apperr.Validation("a bookmark needs a document")
		}
		return nil
	}
	documentID := strings.TrimSpace(conv.AsString(raw))
	data["document_id"] = documentID
	if deps.CRUD == nil {
		return apperr.Validation("a bookmark needs a document")
	}
	if _, err := deps.CRUD.Get(ctx, "Document", documentID); err != nil {
		return apperr.Validation("a bookmark needs a document that exists")
	}
	return nil
}
