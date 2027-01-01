package repository

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	columnCacheTTL = 5 * time.Minute
	columnCacheMax = 5000
)

type tableColumnMetadata struct {
	quoted    []string
	names     map[string]struct{}
	expiresAt time.Time
}

func newTableColumnMetadata(names []string, expiresAt time.Time) *tableColumnMetadata {
	metadata := &tableColumnMetadata{
		quoted:    make([]string, 0, len(names)),
		names:     make(map[string]struct{}, len(names)),
		expiresAt: expiresAt,
	}
	for _, name := range names {
		metadata.quoted = append(metadata.quoted, `"`+strings.ReplaceAll(name, `"`, `""`)+`"`)
		metadata.names[name] = struct{}{}
	}
	return metadata
}

type tableColumnCache struct {
	mu         sync.RWMutex
	entries    map[string]*tableColumnMetadata
	generation uint64
}

func (c *tableColumnCache) load(table string, now time.Time) (*tableColumnMetadata, uint64) {
	c.mu.RLock()
	entry, generation := c.entries[table], c.generation
	c.mu.RUnlock()
	if entry == nil || now.Before(entry.expiresAt) {
		return entry, generation
	}

	c.mu.Lock()
	if c.entries[table] == entry {
		delete(c.entries, table)
	}
	c.mu.Unlock()
	return nil, generation
}

func (c *tableColumnCache) store(table string, entry *tableColumnMetadata, generation uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if c.entries == nil {
		c.entries = make(map[string]*tableColumnMetadata)
	}
	if _, exists := c.entries[table]; !exists && len(c.entries) == columnCacheMax {
		for victim := range c.entries {
			delete(c.entries, victim)
			break
		}
	}
	c.entries[table] = entry
}

func (c *tableColumnCache) invalidate(table string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	if table = strings.TrimSpace(table); table == "" {
		c.entries = nil
	} else {
		delete(c.entries, table)
	}
}

func (r *PostgresEntityRepository) loadTableColumnMetadata(ctx context.Context, table string) (*tableColumnMetadata, error) {
	const location = "repository.PostgresEntityRepository.loadTableColumnMetadata"
	now := time.Now()
	entry, generation := r.tableColsCache.load(table, now)
	if entry != nil || r.db == nil {
		return entry, nil
	}

	rows, err := r.queryTableColumns(ctx, table)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.metadata.columns_query_failed", location, "query", "table", table, err)
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			logEntityAttrFailure(ctx, "db.entity.metadata.columns_scan_failed", location, "scan", "table", table, err)
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, "db.entity.metadata.columns_rows_err", location, "rows_err", "table", table, err)
		return nil, err
	}

	entry = newTableColumnMetadata(names, now.Add(columnCacheTTL))
	r.tableColsCache.store(table, entry, generation)
	return entry, nil
}

func (r *PostgresEntityRepository) getTableColumns(ctx context.Context, table string) ([]string, error) {
	entry, err := r.loadTableColumnMetadata(ctx, table)
	if err != nil {
		return nil, err
	}
	if entry == nil || len(entry.quoted) == 0 {
		err := fmt.Errorf("no columns found for table %s", table)
		logEntityAttrFailure(ctx, "db.entity.metadata.columns_empty", "repository.PostgresEntityRepository.getTableColumns", "empty", "table", table, err)
		return nil, err
	}
	return entry.quoted, nil
}

// InvalidateColumnCache drops a table's metadata, or all metadata for an empty table name.
func (r *PostgresEntityRepository) InvalidateColumnCache(table string) {
	r.tableColsCache.invalidate(table)
	InvalidateFilterASTCache()
}

func (r *PostgresEntityRepository) tableHasColumn(ctx context.Context, table, column string) bool {
	exists, _ := r.columnExists(ctx, table, column)
	return exists
}

// A failed lookup leaves the column's existence unknown so list filters stay in place.
func (r *PostgresEntityRepository) columnExists(ctx context.Context, table, column string) (exists, known bool) {
	entry, err := r.loadTableColumnMetadata(ctx, table)
	if err != nil {
		return false, false
	}
	if entry == nil {
		return false, true
	}
	_, exists = entry.names[column]
	return exists, true
}

func (r *PostgresEntityRepository) columnExistsErr(ctx context.Context, table, column string) (bool, error) {
	entry, err := r.loadTableColumnMetadata(ctx, table)
	if err != nil {
		return false, err
	}
	if entry == nil {
		return false, nil
	}
	_, exists := entry.names[column]
	return exists, nil
}

func splitQualifiedTable(table string) (schema, bareTable string, qualified bool) {
	if s, t, ok := strings.Cut(table, "."); ok && s != "" && t != "" {
		return s, t, true
	}
	return "", table, false
}

func (r *PostgresEntityRepository) queryTableColumns(ctx context.Context, table string) (pgx.Rows, error) {
	if schema, bareTable, qualified := splitQualifiedTable(table); qualified {
		return r.querier(ctx).Query(ctx,
			"SELECT column_name FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
			schema, bareTable)
	}
	// An unqualified table resolves through search_path, so the columns are
	// found whether the table is still in public or in its suite's schema.
	return r.querier(ctx).Query(ctx,
		`SELECT c.column_name
FROM information_schema.columns c
JOIN pg_class t ON t.oid = to_regclass(quote_ident($1))
JOIN pg_namespace n ON n.oid = t.relnamespace
WHERE c.table_schema = n.nspname AND c.table_name = t.relname
ORDER BY c.ordinal_position`,
		table)
}
