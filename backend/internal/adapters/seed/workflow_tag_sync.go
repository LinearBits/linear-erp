package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type seededWorkflowTags struct {
	Tags []string `json:"tags"`
}

// syncWorkflowTagMappingsFromSeed aligns workflows_tags_mapping with tags stored in
// workflows.data JSONB after generic JSON upsert. API create/update already sync
// mappings; this keeps seeded rows consistent for SQL analytics. Outside the
// development profile only the workflows this run inserted are synced.
func (s *Seeder) syncWorkflowTagMappingsFromSeed(ctx context.Context) error {
	const q = `SELECT id, tenant_id, company_id, data
		FROM workflows
		WHERE deleted_at IS NULL AND data IS NOT NULL AND ($1::text[] IS NULL OR id::text = ANY($1::text[]))`
	rows, err := s.exec.Query(ctx, q, s.seededRowFilter("workflows"))
	if err != nil {
		return fmt.Errorf("list workflows for tag sync: %w", err)
	}
	defer rows.Close()

	type workflowTagRow struct {
		id, tenantID, companyID string
		data                    []byte
	}
	var batch []workflowTagRow
	for rows.Next() {
		var row workflowTagRow
		if err := rows.Scan(&row.id, &row.tenantID, &row.companyID, &row.data); err != nil {
			return fmt.Errorf("scan workflow for tag sync: %w", err)
		}
		batch = append(batch, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, row := range batch {
		var graph seededWorkflowTags
		if len(row.data) > 0 {
			if err := json.Unmarshal(row.data, &graph); err != nil {
				return fmt.Errorf("unmarshal workflow %s tags: %w", row.id, err)
			}
		}
		if err := s.syncOneWorkflowTagMappings(ctx, row.id, row.tenantID, row.companyID, graph.Tags); err != nil {
			return err
		}
	}
	return nil
}

func (s *Seeder) syncOneWorkflowTagMappings(
	ctx context.Context,
	workflowID, tenantID, companyID string,
	tagNames []string,
) error {
	tagNames = normalizeSeedTags(tagNames)

	const del = `DELETE FROM workflows_tags_mapping WHERE workflow_id = $1`
	if _, err := s.exec.Exec(ctx, del, workflowID); err != nil {
		return fmt.Errorf("clear tag mappings for %s: %w", workflowID, err)
	}

	for _, name := range tagNames {
		tagID, err := s.resolveSeedWorkflowTagID(ctx, tenantID, companyID, name)
		if err != nil {
			return err
		}
		const ins = `INSERT INTO workflows_tags_mapping (workflow_id, tag_id, created_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (workflow_id, tag_id) DO NOTHING`
		if _, err := s.exec.Exec(ctx, ins, workflowID, tagID); err != nil {
			return fmt.Errorf("map tag %q to workflow %s: %w", name, workflowID, err)
		}
	}
	return nil
}

func normalizeSeedTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Seeder) resolveSeedWorkflowTagID(
	ctx context.Context,
	tenantID, companyID, name string,
) (string, error) {
	const sel = `SELECT id FROM workflow_tags
		WHERE tenant_id = $1 AND company_id = $2 AND name = $3 AND deleted_at IS NULL`
	var id string
	err := s.exec.QueryRow(ctx, sel, tenantID, companyID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("lookup workflow tag %q: %w", name, err)
	}
	id = uuid.New().String()
	const ins = `INSERT INTO workflow_tags (id, tenant_id, company_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())`
	if _, err := s.exec.Exec(ctx, ins, id, tenantID, companyID, name); err != nil {
		return "", fmt.Errorf("insert workflow tag %q: %w", name, err)
	}
	return id, nil
}
