package repository

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// LogicStore handles logic workflow, process, execution, and template persistence.
type LogicStore struct {
	pool db.Pool
}

// NewLogicStore creates a logic persistence store.
func NewLogicStore(pool db.Pool) *LogicStore {
	return &LogicStore{pool: pool}
}

func (s *LogicStore) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.pool)
}

// TriggerStore handles workflow trigger bindings (queue, email, endpoint, bot).
type TriggerStore struct {
	pool db.Pool
}

// NewTriggerStore creates a trigger persistence store.
func NewTriggerStore(pool db.Pool) *TriggerStore {
	return &TriggerStore{pool: pool}
}

func (s *TriggerStore) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.pool)
}
