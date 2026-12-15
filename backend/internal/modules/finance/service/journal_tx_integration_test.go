//go:build integration

package service

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func TestJournalPostingRetriesRealDedupeConflict(t *testing.T) {
	databaseURL := os.Getenv("INTEGRATION_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("INTEGRATION_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	schema := "finance_retry_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	schemaName := pgx.Identifier{schema}.Sanitize()
	tableName := pgx.Identifier{schema, "journal_keys"}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+schemaName+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	for _, statement := range []string{
		"CREATE TABLE " + tableName + " (id text PRIMARY KEY, dedupe_key text NOT NULL)",
		"CREATE UNIQUE INDEX ux_journals_dedupe_key ON " + tableName + " (dedupe_key)",
		"INSERT INTO " + tableName + " (id, dedupe_key) VALUES ('winner', 'same-key')",
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	svc := &DefaultService{txMgr: postgres.NewTxManager(pool)}
	attempts := 0
	var journalID string
	err = svc.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		attempts++
		tx := db.TxFromContext(txCtx)
		if attempts == 1 {
			_, err := tx.Exec(txCtx, "INSERT INTO "+tableName+" (id, dedupe_key) VALUES ('loser', 'same-key')")
			return err
		}
		return tx.QueryRow(txCtx, "SELECT id FROM "+tableName+" WHERE dedupe_key = 'same-key'").Scan(&journalID)
	})
	if err != nil || attempts != 2 || journalID != "winner" {
		t.Fatalf("dedupe retry: attempts=%d journal_id=%q err=%v", attempts, journalID, err)
	}
}
