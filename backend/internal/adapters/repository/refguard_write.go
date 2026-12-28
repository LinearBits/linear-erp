package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
)

// guardedWrite runs write and checks the row it returns against table's
// decoupled foreign keys (refguard). The payload check before a write misses
// a key column the database generates (customer_interactions'
// employee_target_id) and one an update leaves as stored; the written row
// has both. The check runs in the write's transaction, so a refused row is
// rolled back; a write outside a caller's transaction gets one of its own.
// Without decoupled keys on table it is just write.
func (r *PostgresEntityRepository) guardedWrite(ctx context.Context, table string, write func(context.Context) (map[string]any, error)) (map[string]any, error) {
	return r.guardedUpdate(ctx, table, "", nil, write)
}

// guardedUpdate is guardedWrite for an update of row id setting columns: when
// one of them is a column decoupled keys reference (a company or parent
// move), the rows still pointing at the row as it was refuse the update, as
// the dropped keys' ON UPDATE NO ACTION did.
func (r *PostgresEntityRepository) guardedUpdate(ctx context.Context, table, id string, columns []string, write func(context.Context) (map[string]any, error)) (map[string]any, error) {
	guard := refguard.Default()
	guarded, err := guard.Guards(ctx, table)
	if err != nil {
		return nil, err
	}
	keyChange := false
	if id != "" && len(columns) > 0 {
		referenced, err := guard.ReferencedColumns(ctx, table)
		if err != nil {
			return nil, err
		}
		for _, c := range columns {
			if c != "id" && slices.Contains(referenced, c) {
				keyChange = true
				break
			}
		}
	}
	if !guarded && !keyChange {
		return write(ctx)
	}
	checked := func(ctx context.Context) (map[string]any, error) {
		var old map[string]any
		if keyChange {
			var err error
			if old, err = r.rowAsWritten(ctx, table, id); err != nil {
				return nil, err
			}
		}
		row, err := write(ctx)
		if err != nil {
			return nil, err
		}
		if guarded {
			if err := guard.CheckWrite(ctx, r.querier(ctx), table, row); err != nil {
				return nil, err
			}
		}
		if old != nil {
			if err := guard.CheckKeyUpdate(ctx, r.querier(ctx), table, old, row); err != nil {
				return nil, err
			}
		}
		return row, nil
	}
	if db.TxFromContext(ctx) != nil || r.db == nil {
		return checked(ctx)
	}
	var out map[string]any
	err = typedrepo.NewTxManager(r.db).WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := checked(txCtx)
		out = row
		return err
	})
	return out, err
}

// rowAsWritten reads row id of table as the update's RETURNING row_to_json
// shows it; nil when there is none (the update then reports it missing).
func (r *PostgresEntityRepository) rowAsWritten(ctx context.Context, table, id string) (map[string]any, error) {
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = r.querier(ctx).QueryRow(ctx, pgkit.FormatSQL("SELECT row_to_json(t.*) FROM %s t WHERE t.id = $1", tbl).SQL(), id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s %s before update: %w", table, id, err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return row, nil
}
