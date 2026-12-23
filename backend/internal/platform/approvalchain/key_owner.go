package approvalchain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const apiKeyUserPrefix = "apikey:"

// KeyOwner is the person whose API key userID ("apikey:<key id>") names, ""
// when it names a person. What a key entered counts as entered by its owner,
// who else could write a record with the key and approve it themselves. It
// reads in ctx's transaction and knows nobody outside one.
func KeyOwner(ctx context.Context, userID string) (string, error) {
	keyID, isKey := strings.CutPrefix(strings.TrimSpace(userID), apiKeyUserPrefix)
	tx := db.TxFromContext(ctx)
	if !isKey || tx == nil {
		return "", nil
	}
	var owner string
	err := tx.QueryRow(ctx, `SELECT created_by FROM company_api_keys WHERE id = $1 AND tenant_id = $2::uuid`,
		keyID, tenant.FromContext(ctx).TenantID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("look up the API key's owner: %w", err)
	}
	return owner, nil
}

// WithKeyOwners adds to ids the owners of the API keys among them.
func WithKeyOwners(ctx context.Context, ids []string) ([]string, error) {
	out := slices.Clone(ids)
	for _, id := range ids {
		owner, err := KeyOwner(ctx, id)
		if err != nil {
			return nil, err
		}
		if owner != "" && !slices.Contains(out, owner) {
			out = append(out, owner)
		}
	}
	return out, nil
}
