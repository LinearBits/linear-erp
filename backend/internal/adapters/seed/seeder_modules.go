package seed

import (
	"context"
	"fmt"
	"strings"
)

func (s *Seeder) reconcileModuleSeedIDs(ctx context.Context, records []map[string]any) error {
	if _, err := s.exec.Exec(ctx, `LOCK TABLE modules IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return fmt.Errorf("lock module identities during seed reconciliation: %w", err)
	}
	rows, err := s.exec.Query(ctx, `SELECT id, code FROM modules WHERE deleted_at IS NULL AND code IS NOT NULL AND code <> ''`)
	if err != nil {
		return fmt.Errorf("query existing module identities: %w", err)
	}
	defer rows.Close()
	idsByCode := make(map[string]string)
	for rows.Next() {
		var id, code string
		if err := rows.Scan(&id, &code); err != nil {
			return fmt.Errorf("scan existing module identity: %w", err)
		}
		idsByCode[code] = id
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate existing module identities: %w", err)
	}
	s.moduleSeedIDs = make(map[string]string, len(records))
	for i, rec := range records {
		seedID, _ := rec["id"].(string)
		code, _ := rec["code"].(string)
		if strings.TrimSpace(seedID) == "" || strings.TrimSpace(code) == "" {
			return fmt.Errorf("modules.json: item at index %d must have id and code", i)
		}
		id := idsByCode[code]
		if id == "" {
			id = seedID
			idsByCode[code] = id
		}
		s.moduleSeedIDs[seedID] = id
		rec["id"] = id
	}
	return nil
}
