package erp

import (
	"context"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

type tenantDirectory struct{}

func (tenantDirectory) TenantNamesByIDs(ctx context.Context, q erpcontract.TenantQueryer, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		select id::text, name
		from kernel.tenants
		where id::text = any($1::text[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string, len(ids))
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (tenantDirectory) SearchTenantIDsByName(ctx context.Context, q erpcontract.TenantQueryer, pattern string) ([]string, error) {
	if pattern == "" {
		return nil, nil
	}
	rows, err := q.Query(ctx, `
		select id::text
		from kernel.tenants
		where coalesce(name, '') ilike $1 escape '\'`, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}
