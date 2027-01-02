package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	importDraft     = "draft"
	importPending   = "pending"
	importRunning   = "in_progress"
	importCompleted = "completed"
	importPartial   = "partial"
	importFailed    = "failed"
	importCancelled = "cancelled"
	importUndoing   = "rolling_back"
	importUndone    = "rolled_back"

	// What a row about a record that is already there does.
	matchAdd    = "add"
	matchSkip   = "skip"
	matchUpdate = "update"

	maxImportRows   = 5000
	maxRowsPerCall  = 500
	maxRowFields    = 60 + customfields.MaxFields
	maxFieldLength  = 10000
	importUndoDays  = 30
	draftLifetime   = 24 * time.Hour
	maxProblemsSent = 5000
)

// ImportService runs the imports of the wizard on the server: rows are stored
// first, checked against the live data, brought in by a background job, and can
// be taken back.
type ImportService struct {
	db            dbpkg.Pool
	tx            dbpkg.TxManager
	authz         plugincaps.AuthorizationPort
	access        *entityaccess.Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	now           func() time.Time
}

// NewImportService builds the service. Records go through the same policy as
// the entity API: an import can write what the person who runs it can write.
func NewImportService(deps pluginkit.ServiceDeps, db dbpkg.Pool) *ImportService {
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	services := entityaccess.NewResolver(crud.DefaultRegistry(), deps.CRUD, deps.EventBus, deps.Redis, deps.Outbox, deps.TxMgr)
	return &ImportService{
		db: db, tx: deps.TxMgr, authz: authz,
		access:        entityaccess.New(deps.CRUD, deps.TxMgr, authz, services),
		pluginEnabled: deps.PluginEnabled,
		now:           time.Now,
	}
}

func (s *ImportService) querier(ctx context.Context) dbpkg.DBTX { return dbpkg.Querier(ctx, s.db) }

// ImportCounts are the rows of an import by what happened, or will happen, to
// them.
type ImportCounts struct {
	Unchecked int `json:"unchecked"`
	ToCreate  int `json:"to_create"`
	ToUpdate  int `json:"to_update"`
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Skipped   int `json:"skipped"`
	Refused   int `json:"refused"`
	Undone    int `json:"undone"`
	Kept      int `json:"kept"`
}

// waiting is how many rows the run still has to bring in.
func (c ImportCounts) waiting() int { return c.Unchecked + c.ToCreate + c.ToUpdate }

// done is how many records an undo would take back.
func (c ImportCounts) done() int { return c.Created + c.Updated }

// ImportNote is a line of the file with something to say about it.
type ImportNote struct {
	Line    int    `json:"line"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ImportRun is an import with its progress.
type ImportRun struct {
	ID          string       `json:"id"`
	Entity      string       `json:"entity"`
	EntityLabel string       `json:"entity_label"`
	FileName    string       `json:"file_name"`
	Status      string       `json:"status"`
	OnMatch     string       `json:"on_match"`
	MatchField  string       `json:"match_field,omitempty"`
	Total       int          `json:"total"`
	Counts      ImportCounts `json:"counts"`
	Notes       []ImportNote `json:"notes"`
	// Ignored are columns of the file the caller's role may not write.
	Ignored     []string   `json:"ignored_fields"`
	Problem     string     `json:"problem,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	UndoUntil   *time.Time `json:"undo_until,omitempty"`
	CanUndo     bool       `json:"can_undo"`
	// Mine is whether the caller started it, and so may let it go on.
	Mine bool `json:"mine"`

	startedBy, undoneBy string
	attempts            int
}

const importColumns = `h.id, COALESCE(h.entity, ''), COALESCE(h.entity_label, ''), COALESCE(h.file_name, ''), COALESCE(h.status, ''),
	COALESCE(h.on_match, 'add'), COALESCE(h.match_field, ''), COALESCE(h.total_records, 0), COALESCE(h.metadata->>'problem', ''),
	h.completed_at, h.undo_until, COALESCE(h.started_by_id, ''), COALESCE(h.undone_by_id, ''), h.attempts`

func scanImport(row pgx.Row) (ImportRun, error) {
	r := ImportRun{Notes: []ImportNote{}, Ignored: []string{}}
	err := row.Scan(&r.ID, &r.Entity, &r.EntityLabel, &r.FileName, &r.Status, &r.OnMatch, &r.MatchField, &r.Total, &r.Problem,
		&r.CompletedAt, &r.UndoUntil, &r.startedBy, &r.undoneBy, &r.attempts)
	return r, err
}

// NewImport is what the wizard sends before the rows.
type NewImport struct {
	Entity      string `json:"entity"`
	EntityLabel string `json:"entity_label"`
	FileName    string `json:"file_name"`
	TotalRows   int    `json:"total_rows"`
	OnMatch     string `json:"on_match"`
	MatchField  string `json:"match_field"`
	// RequestKey names the attempt, so a repeated call gets the same import.
	RequestKey string `json:"request_key"`
}

// Create opens an import that waits for its rows.
func (s *ImportService) Create(ctx context.Context, in NewImport) (ImportRun, error) {
	entity := targetName(in.Entity)
	if entity == "" {
		return ImportRun{}, apperr.Validation("this kind of record cannot be imported from a file")
	}
	key := strings.TrimSpace(in.RequestKey)
	if key == "" || len(key) > 100 {
		return ImportRun{}, apperr.Validation("request_key is required (at most 100 characters)")
	}
	if in.TotalRows < 1 || in.TotalRows > maxImportRows {
		return ImportRun{}, apperr.Validation(fmt.Sprintf("an import has 1 to %d rows", maxImportRows))
	}
	if len(in.FileName) > 255 || len(in.EntityLabel) > 100 {
		return ImportRun{}, apperr.Validation("the file name is too long")
	}
	if err := checkMatching(entity, in.OnMatch, in.MatchField); err != nil {
		return ImportRun{}, err
	}
	if err := s.may(ctx, entity, in.OnMatch, in.MatchField); err != nil {
		return ImportRun{}, err
	}
	scope := tenant.FromContext(ctx)
	var out ImportRun
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		if _, err := s.querier(ctx).Exec(ctx, `
			INSERT INTO import_histories (id, tenant_id, company_id, import_type, entity, entity_label, file_name, status, on_match, match_field,
			       request_key, started_by_id, created_by_id, imported_by, import_date, total_records,
			       successful_records, failed_records, processed_records, progress_percentage)
			VALUES ($1, $2, $3, lower($4), $4, NULLIF($5, ''), NULLIF($6, ''), 'draft', $7, NULLIF($8, ''), $9, $10, $10,
			        (SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM workspace_members u WHERE u.id::text = $10 AND u.tenant_id = $2), $11, $12, 0, 0, 0, 0)
			ON CONFLICT (tenant_id, company_id, request_key) WHERE request_key IS NOT NULL DO NOTHING`,
			uuid.NewString(), scope.TenantID, scope.CompanyID, entity, strings.TrimSpace(in.EntityLabel), strings.TrimSpace(in.FileName),
			in.OnMatch, in.MatchField, key, scope.UserID, s.now(), in.TotalRows); err != nil {
			return err
		}
		var err error
		out, err = scanImport(s.querier(ctx).QueryRow(ctx, `SELECT `+importColumns+` FROM import_histories h
			WHERE h.tenant_id = $1 AND h.company_id = $2 AND h.request_key = $3 AND h.started_by_id = $4`, scope.TenantID, scope.CompanyID, key, scope.UserID))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Conflict("this request_key belongs to another import")
		}
		return err
	})
	if err != nil {
		return out, err
	}
	return s.describe(ctx, out)
}

func checkMatching(entity, onMatch, field string) error {
	switch onMatch {
	case matchAdd:
		return nil
	case matchSkip, matchUpdate:
		if !canMatchOn(entity, field) {
			return apperr.Validation("choose which column tells that a record is already there")
		}
		return nil
	}
	return apperr.Validation("on_match is add, skip or update")
}

// may refuses a caller who could not do by hand what the import does.
func (s *ImportService) may(ctx context.Context, entity, onMatch, matchField string) error {
	if s.pluginEnabled != nil {
		if owner := ownerOf(entity); owner != "" {
			on, err := s.pluginEnabled(ctx, tenant.FromContext(ctx).TenantID, owner)
			if err != nil {
				return err
			}
			if !on {
				return apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled, "this app is switched off for your workspace")
			}
		}
	}
	if err := entityaccess.Authorize(ctx, s.authz, entity, plugincaps.ActionCreate); err != nil {
		return err
	}
	if onMatch != matchAdd {
		// Which lines are already there tells what the field holds.
		if _, shown := s.access.Readable(ctx, entity, map[string]any{matchField: ""})[matchField]; !shown {
			return apperr.Forbidden("your role does not show the column that tells which records are already there")
		}
	}
	if onMatch == matchUpdate {
		return entityaccess.Authorize(ctx, s.authz, entity, plugincaps.ActionEdit)
	}
	return nil
}

// ImportRowInput is one line of the file. Problem is set when the wizard could
// not read it; the row is then only listed.
type ImportRowInput struct {
	Line    int            `json:"line"`
	Data    map[string]any `json:"data"`
	Problem string         `json:"problem"`
}

var importFieldPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (r ImportRowInput) check() error {
	if r.Line < 1 {
		return apperr.Validation("every row needs its line in the file")
	}
	if own, sent := r.Data[customfields.Column]; sent {
		if _, ok := own.(map[string]any); !ok {
			return apperr.Validation(fmt.Sprintf("line %d: %s must be an object", r.Line, customfields.Column))
		}
	}
	values := flat(r.Data)
	if len(values) > maxRowFields {
		return apperr.Validation(fmt.Sprintf("line %d has too many columns", r.Line))
	}
	for field, value := range values {
		if !importFieldPattern.MatchString(strings.TrimPrefix(field, customfields.Prefix)) || field == "id" {
			return apperr.Validation(fmt.Sprintf("line %d: %q is not a column of these records", r.Line, field))
		}
		switch v := value.(type) {
		case string:
			if len(v) > maxFieldLength {
				return apperr.Validation(fmt.Sprintf("line %d: %s is too long", r.Line, field))
			}
		case float64, json.Number, bool:
		default:
			return apperr.Validation(fmt.Sprintf("line %d: %s is not a single value", r.Line, field))
		}
	}
	return nil
}

// AddRows stores rows of an import that has not started. A line that is already
// stored stays as it is, so a repeated upload changes nothing.
func (s *ImportService) AddRows(ctx context.Context, id string, rows []ImportRowInput) (ImportRun, error) {
	if len(rows) == 0 || len(rows) > maxRowsPerCall {
		return ImportRun{}, apperr.Validation(fmt.Sprintf("send 1 to %d rows at a time", maxRowsPerCall))
	}
	lines := make([]int32, len(rows))
	data := make([]string, len(rows))
	problems := make([]string, len(rows))
	for i, row := range rows {
		if err := row.check(); err != nil {
			return ImportRun{}, err
		}
		problems[i] = truncate(strings.TrimSpace(row.Problem), 500)
		values := row.Data
		if values == nil || problems[i] != "" {
			values = map[string]any{}
		}
		raw, err := json.Marshal(values)
		if err != nil {
			return ImportRun{}, err
		}
		lines[i], data[i] = int32(row.Line), string(raw)
	}
	scope := tenant.FromContext(ctx)
	var out ImportRun
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := s.lockOwn(ctx, id)
		if err != nil {
			return err
		}
		if run.Status != importDraft {
			return apperr.Conflict("this import has already started")
		}
		if _, err := s.querier(ctx).Exec(ctx, `
			INSERT INTO import_rows (tenant_id, company_id, import_id, line, data, status, message)
			SELECT $1, $2, $3, r.line, r.data::jsonb, CASE WHEN r.problem = '' THEN 'new' ELSE 'refused' END, NULLIF(r.problem, '')
			  FROM unnest($4::int[], $5::text[], $6::text[]) AS r(line, data, problem)
			ON CONFLICT (import_id, line) DO NOTHING`,
			scope.TenantID, scope.CompanyID, id, lines, data, problems); err != nil {
			return err
		}
		if run.Counts, err = s.counts(ctx, id); err != nil {
			return err
		}
		if stored := run.Counts.waiting() + run.Counts.Skipped + run.Counts.Refused; stored > run.Total {
			return apperr.Validation("there are more rows than the import was opened with")
		}
		out = run
		return nil
	})
	return out, err
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

func (s *ImportService) load(ctx context.Context, id string, lock bool) (ImportRun, error) {
	scope := tenant.FromContext(ctx)
	query := `SELECT ` + importColumns + ` FROM import_histories h WHERE h.tenant_id = $1 AND h.company_id = $2 AND h.id = $3 AND h.entity IS NOT NULL`
	if lock {
		query += ` FOR UPDATE`
	}
	run, err := scanImport(s.querier(ctx).QueryRow(ctx, query, scope.TenantID, scope.CompanyID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return run, apperr.NotFound("ImportHistory", id)
	}
	return run, err
}

// lockOwn locks an import the caller started. Nobody adds rows to, checks or
// starts someone else's.
func (s *ImportService) lockOwn(ctx context.Context, id string) (ImportRun, error) {
	run, err := s.load(ctx, id, true)
	if err != nil {
		return run, err
	}
	if run.startedBy != tenant.FromContext(ctx).UserID {
		return run, apperr.NotFound("ImportHistory", id)
	}
	return run, s.may(ctx, run.Entity, run.OnMatch, run.MatchField)
}

func (s *ImportService) counts(ctx context.Context, id string) (ImportCounts, error) {
	var c ImportCounts
	err := s.querier(ctx).QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'new'), count(*) FILTER (WHERE status = 'to_create'), count(*) FILTER (WHERE status = 'to_update'),
		       count(*) FILTER (WHERE status = 'created'), count(*) FILTER (WHERE status = 'updated'), count(*) FILTER (WHERE status = 'skipped'),
		       count(*) FILTER (WHERE status = 'refused'), count(*) FILTER (WHERE status = 'undone'), count(*) FILTER (WHERE status = 'kept')
		  FROM import_rows WHERE tenant_id = $1 AND import_id = $2`, tenant.FromContext(ctx).TenantID, id).
		Scan(&c.Unchecked, &c.ToCreate, &c.ToUpdate, &c.Created, &c.Updated, &c.Skipped, &c.Refused, &c.Undone, &c.Kept)
	return c, err
}

// Get returns an import with its progress and what there is to say about its
// lines, to the person who started it or anyone who may see the import history.
func (s *ImportService) Get(ctx context.Context, id string) (ImportRun, error) {
	run, err := s.load(ctx, id, false)
	if err != nil {
		return run, err
	}
	if run.startedBy != tenant.FromContext(ctx).UserID {
		if err := s.authz.CheckPermission(ctx, "importhistory", plugincaps.ActionView); err != nil {
			return ImportRun{}, apperr.NotFound("ImportHistory", id)
		}
	}
	return s.describe(ctx, run)
}

func (s *ImportService) describe(ctx context.Context, run ImportRun) (ImportRun, error) {
	var err error
	run.Mine = run.startedBy == tenant.FromContext(ctx).UserID
	if run.Counts, err = s.counts(ctx, run.ID); err != nil {
		return run, err
	}
	// While rows are still being worked on the page only shows figures.
	if run.active() || run.Status == importDraft && run.Counts.Unchecked > 0 {
		return run, nil
	}
	rows, err := s.querier(ctx).Query(ctx, `
		SELECT line, status, message FROM import_rows
		 WHERE tenant_id = $1 AND import_id = $2 AND message IS NOT NULL ORDER BY line LIMIT $3`, tenant.FromContext(ctx).TenantID, run.ID, maxProblemsSent)
	if err != nil {
		return run, err
	}
	notes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ImportNote])
	if err != nil {
		return run, err
	}
	if notes != nil {
		run.Notes = notes
	}
	run.CanUndo = s.undoRefusal(ctx, run) == nil
	return run, nil
}

// Start hands a checked import to the job. Starting one that is running changes
// nothing; one that was stopped or failed goes on with the rows that are left.
func (s *ImportService) Start(ctx context.Context, id string) (ImportRun, error) {
	return s.move(ctx, id, s.lockOwn, func(run ImportRun) (string, error) {
		switch run.Status {
		case importPending, importRunning:
			return "", nil
		case importDraft:
			stored := run.Counts.waiting() + run.Counts.Skipped + run.Counts.Refused
			if stored < run.Total {
				return "", apperr.Conflict(fmt.Sprintf("only %d of %d rows arrived; upload the file again", stored, run.Total))
			}
			if run.Counts.Unchecked > 0 {
				return "", apperr.Conflict("the rows are not checked yet")
			}
		case importCancelled, importFailed:
		default:
			return "", apperr.Conflict("this import is already finished")
		}
		if run.Counts.waiting() == 0 {
			return "", apperr.Conflict("no row of this import is left to bring in")
		}
		return importPending, nil
	})
}

// Cancel stops an import: the caller's own, or anyone's for a person who may
// change import records. What is already in stays, and can be undone.
func (s *ImportService) Cancel(ctx context.Context, id string) (ImportRun, error) {
	find := s.lockOwn
	if s.authz.CheckPermission(ctx, "importhistory", plugincaps.ActionEdit) == nil {
		find = func(ctx context.Context, id string) (ImportRun, error) { return s.load(ctx, id, true) }
	}
	return s.move(ctx, id, find, func(run ImportRun) (string, error) {
		switch run.Status {
		case importCancelled:
			return "", nil
		case importPending, importRunning:
			return importCancelled, nil
		}
		return "", apperr.Conflict("this import is not running")
	})
}

// move changes the status of the import find locks; next returns "" to leave it.
func (s *ImportService) move(ctx context.Context, id string, find func(context.Context, string) (ImportRun, error), next func(ImportRun) (string, error)) (ImportRun, error) {
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := find(ctx, id)
		if err != nil {
			return err
		}
		if run.Counts, err = s.counts(ctx, id); err != nil {
			return err
		}
		status, err := next(run)
		if err != nil || status == "" {
			return err
		}
		if status == importCancelled {
			return s.finish(ctx, run, importCancelled, "")
		}
		_, err = s.querier(ctx).Exec(ctx, `
			UPDATE import_histories SET status = $3, attempts = 0, last_run_at = NULL, completed_at = NULL, undo_until = NULL,
			       metadata = metadata - 'problem', updated_at = now()
			 WHERE tenant_id = $1 AND id = $2`, tenant.FromContext(ctx).TenantID, id, status)
		return err
	})
	if err != nil {
		return ImportRun{}, err
	}
	return s.Get(ctx, id)
}

func (s *ImportService) audit(ctx context.Context, run ImportRun, action string, details map[string]any) error {
	scope := tenant.FromContext(ctx)
	details["entity"], details["file_name"] = run.Entity, run.FileName
	return audit.Insert(ctx, s.querier(ctx), audit.Entry{
		EntityType: "ImportHistory", EntityID: run.ID, Action: action, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		UserID: scope.UserID, ImpersonatorID: scope.ImpersonatorID, ImpersonatorRole: scope.ImpersonatorRole, Metadata: details,
	})
}
