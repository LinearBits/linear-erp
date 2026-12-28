package personaldata

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

const publicFiles = "/public/files/"

// fileKey is the key a stored address names, or "" when it is not a file of the
// workspace: a picture elsewhere on the web, or another workspace's file.
func fileKey(tenantID, address string) string {
	if path.Clean(address) == address && strings.HasPrefix(address, storage.PrivateFolder(tenantID)) {
		return address
	}
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	_, key, found := strings.Cut(parsed.Path, publicFiles)
	if !found || path.Clean(key) != key || !strings.HasPrefix(key, strings.ToLower(tenantID)+"/") {
		return ""
	}
	return key
}

// storedFiles lists the uploaded files the rows point at.
func (s *Service) storedFiles(ctx context.Context, t personalTable, ids []string) ([]string, error) {
	var out []string
	for _, name := range slices.Concat(t.Files, t.StorageKeys) {
		col, ok := t.column(name)
		if !ok {
			return nil, fmt.Errorf("personal data: %s has no column %s", t.Table, name)
		}
		value := "t." + pgx.Identifier{name}.Sanitize()
		if strings.HasSuffix(col.Type, "[]") {
			value = "unnest(" + value + ")"
		}
		rows, err := s.querier(ctx).Query(ctx, pgkit.FormatSQL(`SELECT COALESCE(a, '') FROM (SELECT %s::text AS a FROM %s t WHERE t.tenant_id = $1 AND t.id::text = ANY ($2)) f`,
			pgkit.LiteralSQL(value), pgkit.LiteralSQL(t.quoted())).SQL(), scope(ctx), ids)
		if err != nil {
			return nil, err
		}
		addresses, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, address := range addresses {
			if key := fileKey(scope(ctx), address); key != "" {
				out = append(out, key)
			}
		}
	}
	return out, nil
}

// removeFiles deletes the person's stored files and forgets each once it is
// gone. What cannot be deleted now stays on the request for the next run.
func (s *Service) removeFiles(ctx context.Context, request Request) error {
	if len(request.files) == 0 {
		return nil
	}
	files, err := s.storage()
	if err != nil {
		return err
	}
	var failed error
	left := slices.Clone(request.files)
	for _, key := range request.files {
		if err := files.Delete(ctx, key); err != nil && !storage.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "privacy.file_not_deleted", slog.String("request_id", request.ID), logging.ErrorAttr(err))
			failed = err
			continue
		}
		left = slices.DeleteFunc(left, func(k string) bool { return k == key })
	}
	if _, err := s.querier(ctx).Exec(ctx, `UPDATE privacy_requests SET files_to_remove = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`,
		scope(ctx), request.ID, orEmpty(left)); err != nil {
		return err
	}
	return failed
}
