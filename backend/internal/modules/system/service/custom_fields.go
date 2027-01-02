package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const customFieldEntity = "CustomField"

// customFieldAdmin keeps the definitions of a company's own fields.
type customFieldAdmin struct {
	pool db.Pool
	auth plugincaps.AuthorizationPort
}

// ListCustomFieldsRequest asks for one record type's fields, or every one's.
type ListCustomFieldsRequest struct {
	Entity string `json:"entity"`
	// IncludeRetired adds the fields no longer in use.
	IncludeRetired bool `json:"include_retired"`
}

type CustomFieldsResponse struct {
	Fields customfields.Fields `json:"fields"`
}

// SaveCustomFieldRequest adds a field, or changes the one id names. What a
// field holds, its record type and which companies have it are settled when it
// is added: the values already on the records depend on them.
type SaveCustomFieldRequest struct {
	ID           string   `json:"id"`
	Entity       string   `json:"entity"`
	Label        string   `json:"label"`
	Type         string   `json:"type"`
	Options      []string `json:"options"`
	Help         string   `json:"help"`
	Required     bool     `json:"required"`
	InList       bool     `json:"in_list"`
	AllCompanies bool     `json:"all_companies"`
}

type RetireCustomFieldRequest struct {
	ID      string `json:"id"`
	Retired bool   `json:"retired"`
}

type OrderCustomFieldsRequest struct {
	Entity string   `json:"entity"`
	IDs    []string `json:"ids"`
}

// RegisterCustomFieldFunctions registers the functions that list and manage a
// company's own fields.
func RegisterCustomFieldFunctions(registry *functions.Registry, pool db.Pool, auth plugincaps.AuthorizationPort) {
	s := &customFieldAdmin{pool: pool, auth: auth}
	manage := functions.WithPermission("customfield", plugincaps.ActionManage)
	// Every form and list needs the fields of its record; List answers only for
	// the record types the caller may open.
	functions.RegisterTyped(registry, "listCustomFields", s.List, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveCustomField", s.Save, manage, functions.WithWholeCompany())
	functions.RegisterTyped(registry, "retireCustomField", s.Retire, manage, functions.WithWholeCompany())
	functions.RegisterTyped(registry, "orderCustomFields", s.Order, manage, functions.WithWholeCompany())
}

func (s *customFieldAdmin) List(ctx context.Context, req ListCustomFieldsRequest) (*CustomFieldsResponse, error) {
	entity := strings.TrimSpace(req.Entity)
	if entity != "" {
		name, ok := customfields.RecordName(entity)
		if !ok {
			return nil, apperr.BadRequest("records of type " + entity + " have no fields of your own")
		}
		entity = name
	}
	fields, err := customfields.Load(ctx, postgres.Querier(ctx, s.pool), entity)
	if err != nil {
		return nil, err
	}
	if !req.IncludeRetired {
		fields = slices.DeleteFunc(fields, func(f customfields.Field) bool { return f.Retired })
	}
	if s.auth.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "customfield", plugincaps.ActionManage) != nil {
		fields = plugincaps.VisibleCustomFields(ctx, s.auth, fields)
	}
	if fields == nil {
		fields = customfields.Fields{}
	}
	return &CustomFieldsResponse{Fields: fields}, nil
}

// checkScope refuses a change to a field every company has by anyone but an
// administrator of the whole workspace.
func (s *customFieldAdmin) checkScope(ctx context.Context, f customfields.Field) error {
	scope := tenant.FromContext(ctx)
	if f.CompanyID == "" && !tenant.IsTenantAdminRole(scope.Role) {
		return apperr.Forbidden("only a workspace owner can change a field that every company has")
	}
	if f.CompanyID != "" && f.CompanyID != scope.CompanyID {
		return apperr.NotFound("custom field", f.ID)
	}
	return nil
}

// change runs fn and its audit entry in one transaction, holding the workspace's
// lock on its fields so two people adding one at once cannot give both the same
// key. It reads at READ COMMITTED: whoever waited for the lock must see what the
// other one added.
func (s *customFieldAdmin) change(ctx context.Context, fn func(ctx context.Context, q db.DBTX) (*audit.Entry, error)) error {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return err
	}
	if scope.CompanyID == "" {
		return apperr.BadRequest("open a company first")
	}
	return postgres.NewTxManager(s.pool).WithReadCommittedTx(ctx, func(ctx context.Context, _ db.Tx) error {
		q := postgres.Querier(ctx, s.pool)
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('custom_fields:' || $1::text, 0))`, scope.TenantID); err != nil {
			return err
		}
		entry, err := fn(ctx, q)
		if err != nil || entry == nil {
			return err
		}
		return audit.Insert(ctx, q, *entry)
	})
}

func (s *customFieldAdmin) Save(ctx context.Context, req SaveCustomFieldRequest) (*customfields.Field, error) {
	field := customfields.Field{
		ID: strings.TrimSpace(req.ID), Entity: req.Entity, Label: req.Label, Type: customfields.Type(strings.TrimSpace(req.Type)),
		Options: req.Options, Help: req.Help, Required: req.Required, InList: req.InList,
	}
	var saved customfields.Field
	err := s.change(ctx, func(ctx context.Context, q db.DBTX) (*audit.Entry, error) {
		var err error
		if field.ID == "" {
			saved, err = s.add(ctx, q, field, req.AllCompanies)
			if err != nil {
				return nil, err
			}
			return customFieldEntry(ctx, "create", nil, &saved), nil
		}
		before, err := s.locked(ctx, q, field.ID)
		if err != nil {
			return nil, err
		}
		field.Entity, field.Type, field.Key, field.CompanyID = before.Entity, before.Type, before.Key, before.CompanyID
		field.Position, field.Retired = before.Position, before.Retired
		if saved, err = field.Check(); err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, `UPDATE custom_field_definitions
			SET label = $2, options = $3::jsonb, help_text = $4, is_required = $5, show_in_list = $6, updated_by_id = $7, updated_at = now()
			WHERE id = $1 AND tenant_id = $8::uuid`,
			saved.ID, saved.Label, optionsJSON(saved), saved.Help, saved.Required, saved.InList, tenant.FromContext(ctx).UserID, tenant.FromContext(ctx).TenantID,
		); err != nil {
			return nil, err
		}
		return customFieldEntry(ctx, "update", &before, &saved), nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func optionsJSON(f customfields.Field) string {
	raw, _ := json.Marshal(f.Options)
	return string(raw)
}

func (s *customFieldAdmin) add(ctx context.Context, q db.DBTX, field customfields.Field, allCompanies bool) (customfields.Field, error) {
	scope := tenant.FromContext(ctx)
	if !allCompanies {
		field.CompanyID = scope.CompanyID
	}
	if err := s.checkScope(ctx, field); err != nil {
		return field, err
	}
	field, err := field.Check()
	if err != nil {
		return field, err
	}
	// A key is new to the whole workspace, not only to this company: a field
	// added for every company later must not meet another company's.
	rows, err := q.Query(ctx, `SELECT field_key, COALESCE(company_id, ''), label, retired_at IS NOT NULL, position
		FROM custom_field_definitions WHERE tenant_id = $1::uuid AND entity_type = $2`, scope.TenantID, field.Entity)
	if err != nil {
		return field, err
	}
	taken := map[string]bool{}
	inUse := 0
	var key, company, label string
	var retired bool
	var position int
	_, err = pgx.ForEachRow(rows, []any{&key, &company, &label, &retired, &position}, func() error {
		taken[key] = true
		if company != "" && field.CompanyID != "" && company != field.CompanyID {
			return nil
		}
		field.Position = max(field.Position, position+1)
		if retired {
			return nil
		}
		if strings.EqualFold(label, field.Label) {
			return apperr.Conflict("there is already a field called " + label + " on this record").WithDetails(map[string]any{"field": "label"})
		}
		inUse++
		return nil
	})
	if err != nil {
		return field, err
	}
	if inUse >= customfields.MaxFields {
		return field, apperr.Conflict("this record already has the most fields it can have. Retire one first")
	}
	field.ID = uuid.NewString()
	field.Key = customfields.NewKey(field.Label, func(key string) bool { return taken[key] })
	_, err = q.Exec(ctx, `INSERT INTO custom_field_definitions
		(id, tenant_id, company_id, entity_type, field_key, label, field_type, options, help_text, is_required, show_in_list, position, created_by_id, updated_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11, $12, $13, $13)`,
		field.ID, scope.TenantID, conv.NullIfEmpty(field.CompanyID), field.Entity, field.Key, field.Label, string(field.Type),
		optionsJSON(field), field.Help, field.Required, field.InList, field.Position, scope.UserID,
	)
	return field, err
}

// locked reads a field the caller may change and holds its row.
func (s *customFieldAdmin) locked(ctx context.Context, q db.DBTX, id string) (customfields.Field, error) {
	fields, err := customfields.Load(ctx, q, "")
	if err != nil {
		return customfields.Field{}, err
	}
	i := slices.IndexFunc(fields, func(f customfields.Field) bool { return f.ID == id })
	if i < 0 {
		return customfields.Field{}, apperr.NotFound("custom field", id)
	}
	return fields[i], s.checkScope(ctx, fields[i])
}

// Retire takes a field off the screens, or brings it back. The records keep
// what they hold for it either way.
func (s *customFieldAdmin) Retire(ctx context.Context, req RetireCustomFieldRequest) (*customfields.Field, error) {
	var saved customfields.Field
	err := s.change(ctx, func(ctx context.Context, q db.DBTX) (*audit.Entry, error) {
		before, err := s.locked(ctx, q, strings.TrimSpace(req.ID))
		if err != nil {
			return nil, err
		}
		saved = before
		if before.Retired == req.Retired {
			return nil, nil
		}
		if !req.Retired {
			if err := s.checkRestore(ctx, q, before); err != nil {
				return nil, err
			}
		}
		saved.Retired = req.Retired
		if _, err := q.Exec(ctx, `UPDATE custom_field_definitions
			SET retired_at = CASE WHEN $2 THEN now() END, updated_by_id = $3, updated_at = now()
			WHERE id = $1 AND tenant_id = $4::uuid`,
			saved.ID, saved.Retired, tenant.FromContext(ctx).UserID, tenant.FromContext(ctx).TenantID,
		); err != nil {
			return nil, err
		}
		return customFieldEntry(ctx, "update", &before, &saved), nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// checkRestore refuses bringing back a field whose name another one has taken
// since, or that would make one too many.
func (s *customFieldAdmin) checkRestore(ctx context.Context, q db.DBTX, field customfields.Field) error {
	tenantID := tenant.FromContext(ctx).TenantID
	rows, err := q.Query(ctx, `SELECT COALESCE(company_id, ''), label
		FROM custom_field_definitions
		WHERE tenant_id = $1::uuid AND entity_type = $2 AND retired_at IS NULL`,
		tenantID, field.Entity,
	)
	if err != nil {
		return err
	}
	var company, label string
	inUse := 0
	sharedCount := 0
	byCompany := map[string]int{}
	if _, err := pgx.ForEachRow(rows, []any{&company, &label}, func() error {
		if field.CompanyID == "" {
			if strings.EqualFold(label, field.Label) {
				return apperr.Conflict("there is already a field called " + label + " on this record. Rename it first")
			}
			if company == "" {
				sharedCount++
			} else {
				byCompany[company]++
			}
			return nil
		}
		if company != "" && company != field.CompanyID {
			return nil
		}
		if strings.EqualFold(label, field.Label) {
			return apperr.Conflict("there is already a field called " + label + " on this record. Rename it first")
		}
		inUse++
		return nil
	}); err != nil {
		return err
	}
	if field.CompanyID == "" {
		if sharedCount >= customfields.MaxFields {
			return apperr.Conflict("this record already has the most fields it can have. Retire one first")
		}
		for _, count := range byCompany {
			if sharedCount+count >= customfields.MaxFields {
				return apperr.Conflict("this record already has the most fields it can have. Retire one first")
			}
		}
		return nil
	}
	if inUse >= customfields.MaxFields {
		return apperr.Conflict("this record already has the most fields it can have. Retire one first")
	}
	return nil
}

// Order puts the fields of a record type in the order given, those it does not
// name after them.
func (s *customFieldAdmin) Order(ctx context.Context, req OrderCustomFieldsRequest) (*CustomFieldsResponse, error) {
	entity, ok := customfields.RecordName(req.Entity)
	if !ok {
		return nil, apperr.BadRequest("choose which records' fields to put in order")
	}
	var saved customfields.Fields
	err := s.change(ctx, func(ctx context.Context, q db.DBTX) (*audit.Entry, error) {
		fields, err := customfields.Load(ctx, q, entity)
		if err != nil {
			return nil, err
		}
		place := func(f customfields.Field) int {
			if i := slices.Index(req.IDs, f.ID); i >= 0 {
				return i
			}
			return len(req.IDs)
		}
		saved = slices.Clone(fields)
		slices.SortStableFunc(saved, func(a, b customfields.Field) int { return place(a) - place(b) })
		var labels []string
		next, owner := 0, tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role)
		for i := range saved {
			position := next
			if saved[i].CompanyID == "" && !owner {
				// Other companies' fields can leave a gap before one that every
				// company has. It stays where it is as long as there is room.
				position = max(next, saved[i].Position)
			}
			next = position + 1
			moved := saved[i].Position != position
			saved[i].Position = position
			labels = append(labels, saved[i].Label)
			if !moved {
				continue
			}
			if err := s.checkScope(ctx, saved[i]); err != nil {
				return nil, err
			}
			if _, err := q.Exec(ctx, `UPDATE custom_field_definitions SET position = $2, updated_at = now() WHERE id = $1 AND tenant_id = $3::uuid`,
				saved[i].ID, position, tenant.FromContext(ctx).TenantID); err != nil {
				return nil, err
			}
		}
		entry := audit.NewEntry(ctx, customFieldEntity, entity, "update")
		entry.Metadata = map[string]any{"order": labels}
		return &entry, nil
	})
	if err != nil {
		return nil, err
	}
	return &CustomFieldsResponse{Fields: saved}, nil
}

func customFieldEntry(ctx context.Context, action string, before, after *customfields.Field) *audit.Entry {
	changes := audit.Diff(customFieldAudit(before), customFieldAudit(after))
	if len(changes) == 0 {
		return nil
	}
	entry := audit.NewEntry(ctx, customFieldEntity, after.ID, action)
	entry.EntityName, entry.Changes = after.Label, changes
	return &entry
}

func customFieldAudit(f *customfields.Field) map[string]any {
	if f == nil {
		return map[string]any{}
	}
	return map[string]any{
		"record": f.Entity, "key": f.Key, "label": f.Label, "type": string(f.Type), "options": strings.Join(f.Options, ", "),
		"help": f.Help, "required": f.Required, "in_list": f.InList, "retired": f.Retired, "all_companies": f.CompanyID == "",
	}
}
