package personaldata

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type pendingRedaction struct {
	ids      []string
	fields   []string
	called   []string
	accounts []string
}

// Erase carries out a request to erase: the person's own records in one
// transaction, then redacting copies via the bypass role (since
// redact_erased_person is revoked from runtime roles), then what is left of
// their name elsewhere. The caller checked that the approver is not the one
// who asked.
func (s *Service) Erase(ctx context.Context, id, note string) (Request, error) {
	if err := checkReason(note); err != nil {
		return Request{}, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return Request{}, err
	}
	var (
		out     Request
		pending []pendingRedaction
	)
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		out, pending, err = s.eraseOwnRecords(ctx, id, note, settings)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	if err := s.runRedactionsBypass(ctx, out, pending); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "privacy.redact_deferred", slog.String("request_id", id), logging.ErrorAttr(err))
	}
	// What follows also runs every few minutes, so a failure here only delays it.
	if err := s.finish(ctx, out.ID); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "privacy.finish_deferred", slog.String("request_id", id), logging.ErrorAttr(err))
		return out, nil
	}
	if done, err := s.load(ctx, id, false); err == nil {
		out = done
	}
	return out, nil
}

func (s *Service) eraseOwnRecords(ctx context.Context, id, note string, settings Settings) (Request, []pendingRedaction, error) {
	request, err := s.load(ctx, id, true)
	if err != nil {
		return Request{}, nil, err
	}
	if request.Kind != KindErase {
		return Request{}, nil, apperr.Validation("this request asks for a copy, not for erasure")
	}
	if request.Status != statusOpen {
		return Request{}, nil, errDecided
	}
	q := s.querier(ctx)
	if _, err := q.Exec(ctx, `SET LOCAL statement_timeout = '5min'`); err != nil {
		return Request{}, nil, err
	}
	list, err := tables(ctx, q, request.PersonKind)
	if err != nil {
		return Request{}, nil, err
	}
	name, erased, err := s.person(ctx, list, request.PersonID, true)
	if err != nil {
		return Request{}, nil, err
	}
	if erased {
		return Request{}, nil, apperr.Conflict("this person's details were already erased")
	}
	accounts, err := s.accounts(ctx, list, request.PersonID)
	if err != nil {
		return Request{}, nil, err
	}
	blockers, err := s.blockers(ctx, list, request.PersonID, accounts)
	if err != nil {
		return Request{}, nil, err
	}
	if len(blockers) > 0 {
		return Request{}, nil, apperr.Conflict("this person cannot be erased yet: " + blockers[0]).WithDetails(map[string]any{"blockers": blockers})
	}
	replacement := settings.replacement(request.PersonKind)
	// The approval stands before the first change: the audit log only lets go of
	// a person's details for a request that was approved.
	if _, err := q.Exec(ctx, `
		UPDATE privacy_requests SET status = 'completed', decided_by_id = $3, decided_at = $4, decision_note = NULLIF($5, ''),
		       replacement_name = $6, keep_names_years = $7, finish_on = $8, updated_at = now()
		 WHERE tenant_id = $1 AND id = $2`,
		scope(ctx), id, tenant.FromContext(ctx).UserID, s.now(), note, replacement, settings.KeepNamesYears, s.today(ctx)); err != nil {
		return Request{}, nil, err
	}

	// Every row is found before the first is changed: some are matched by the
	// address or the number on the person's own record.
	found := make([][]string, len(list))
	for i := range list {
		if list[i].OnlyNamed {
			continue
		}
		if list[i].OfRecords {
			list[i].Where = onRecords(list, notOnDocuments)
		}
		if found[i], err = s.ids(ctx, list[i], request.PersonID, accounts, "", 0); err != nil {
			return Request{}, nil, err
		}
	}

	totals := heldTotals{}
	var files []string
	var pending []pendingRedaction
	for i, t := range list {
		ids := found[i]
		if len(ids) == 0 {
			continue
		}
		held := Held{Label: t.Label, Records: int64(len(ids))}
		stored, err := s.storedFiles(ctx, t, ids)
		if err != nil {
			return Request{}, nil, err
		}
		files = append(files, stored...)
		// A document keeps its name here; finish replaces it once it is due.
		redactions, err := s.change(ctx, t, ids, t.Document == "", replacement, []string{name})
		if err != nil {
			return Request{}, nil, err
		}
		pending = append(pending, redactions...)
		if t.Document != "" && settings.KeepNamesYears > 0 {
			// #nosec G201 -- declared by the module that owns the table.
			if err := q.QueryRow(ctx, `SELECT count(*) `+t.from()+` AND `+t.documentDay()+` > $5`,
				scope(ctx), request.PersonID, accounts, companyScope(ctx), s.keptSince(ctx, settings.KeepNamesYears)).Scan(&held.NameStays); err != nil {
				return Request{}, nil, err
			}
		}
		totals.add(held)
	}
	// The request list is a place the name stands too, on earlier requests as well.
	result, err := json.Marshal(map[string]any{"removed": totals.list})
	if err != nil {
		return Request{}, nil, err
	}
	if _, err := q.Exec(ctx, `
		UPDATE privacy_requests SET person_name = $5, note = NULL,
		       result = CASE WHEN id = $6 THEN $7::jsonb ELSE result END,
		       files_to_remove = CASE WHEN id = $6 THEN $8::text[] ELSE files_to_remove END, updated_at = now()
		 WHERE tenant_id = $1 AND company_id = $2 AND person_kind = $3 AND person_id = $4`,
		scope(ctx), tenant.FromContext(ctx).CompanyID, request.PersonKind, request.PersonID, replacement, id, result,
		orEmpty(slices.Compact(slices.Sorted(slices.Values(files))))); err != nil {
		return Request{}, nil, err
	}
	if err := s.audit(ctx, "PrivacyRequest", id, "erase", map[string]any{
		"person_kind": request.PersonKind, "person_id": request.PersonID, "removed": totals.list, "decision_note": note,
	}); err != nil {
		return Request{}, nil, err
	}
	if err := announceDecided(ctx, request, statusCompleted); err != nil {
		return Request{}, nil, err
	}
	done, err := s.load(ctx, id, false)
	return done, pending, err
}

// change takes the personal data out of the rows and returns the copy
// redactions to run on the bypass role after the caller's transaction commits.
func (s *Service) change(ctx context.Context, t personalTable, ids []string, names bool, replacement string, called []string) ([]pendingRedaction, error) {
	c, err := t.newChange(names, replacement, 2)
	if err != nil {
		return nil, err
	}
	if len(c.sets) == 0 {
		return nil, nil
	}
	// #nosec G201 -- declared by the module that owns the table; names are quoted.
	if _, err := s.querier(ctx).Exec(ctx, fmt.Sprintf(`UPDATE %s t SET %s WHERE t.tenant_id = $1 AND t.id::text = ANY ($2)`,
		t.quoted(), strings.Join(c.sets, ", ")), append([]any{scope(ctx), ids}, c.args...)...); err != nil {
		return nil, fmt.Errorf("erase %s: %w", t.Table, err)
	}
	out := []pendingRedaction{{ids: ids, fields: c.fields, called: called}}
	if len(t.RecordHistory) == 0 {
		return out, nil
	}
	// #nosec G201 -- declared by the module that owns the table; names are quoted.
	rows, err := s.querier(ctx).Query(ctx, fmt.Sprintf(`SELECT DISTINCT t.entity_id FROM %s t WHERE t.tenant_id = $1 AND t.id::text = ANY ($2)`, t.quoted()), scope(ctx), ids)
	if err != nil {
		return nil, err
	}
	records, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out = append(out, pendingRedaction{ids: records, fields: t.RecordHistory})
	return out, nil
}

// runRedactionsBypass runs redact_erased_person on the RLS bypass pool with
// app.tenant_id pinned to the request's tenant. redact_erased_person is
// revoked from PUBLIC and runtime roles.
func (s *Service) runRedactionsBypass(ctx context.Context, request Request, batch []pendingRedaction) error {
	if len(batch) == 0 {
		return nil
	}
	tenantID := scope(ctx)
	return s.tx.WithTx(tenant.BypassContext(ctx), func(txCtx context.Context, _ dbpkg.Tx) error {
		q := s.querier(txCtx)
		if _, err := q.Exec(txCtx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID); err != nil {
			return fmt.Errorf("pin tenant for redaction: %w", err)
		}
		for _, item := range batch {
			var n int64
			if err := q.QueryRow(txCtx, `SELECT redact_erased_person($1, $2, $3, $4, $5)`,
				request.ID, append(slices.Clone(item.ids), request.PersonID), item.fields, orEmpty(item.called), orEmpty(item.accounts)).Scan(&n); err != nil {
				return fmt.Errorf("remove the person from the history: %w", err)
			}
		}
		return nil
	})
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// finishBatch is how many rows of other records lose the name in one
// transaction: a cashier can stand on a hundred thousand sales.
const finishBatch = 2000

// finish does what is due of an approved erasure outside the person's own
// records: their name on records about something else, on documents whose time
// is over, their account in the history, and the stored files. Every step looks
// for what is left, so it can stop and start again anywhere.
func (s *Service) finish(ctx context.Context, id string) error {
	request, err := s.load(ctx, id, false)
	if err != nil {
		return err
	}
	if request.Kind != KindErase || request.Status != statusCompleted || request.finishOn == nil {
		return nil
	}
	list, err := tables(ctx, s.querier(ctx), request.PersonKind)
	if err != nil {
		return err
	}
	accounts, err := s.accounts(ctx, list, request.PersonID)
	if err != nil {
		return err
	}
	var next, last *time.Time
	for _, t := range list {
		switch {
		case t.OfRecords:
			t.Where = onRecords(list, onDocumentsUntil(s.keptSince(ctx, request.keepYears)))
		case !t.OnlyNamed && t.Document == "":
			continue
		}
		due := ""
		var args []any
		if t.Document != "" {
			due, args = " AND "+t.documentDay()+" <= $5", []any{s.keptSince(ctx, request.keepYears)}
		}
		if err := s.finishTable(ctx, &request, t, accounts, due, args); err != nil {
			return err
		}
		if t.Document == "" {
			continue
		}
		var first, final *time.Time
		// #nosec G201 -- declared by the module that owns the table.
		if err := s.querier(ctx).QueryRow(ctx, `SELECT min(`+t.documentDay()+`), max(`+t.documentDay()+`) `+t.from()+` AND `+t.documentDay()+` > $5`,
			scope(ctx), request.PersonID, accounts, companyScope(ctx), s.keptSince(ctx, request.keepYears)).Scan(&first, &final); err != nil {
			return err
		}
		next, last = earlier(next, plusYears(first, request.keepYears)), later(last, plusYears(final, request.keepYears))
	}
	if err := s.removeFiles(ctx, request); err != nil {
		return err
	}
	// Who did what stays readable in the history for as long as their name
	// stays on documents.
	if next == nil && len(accounts) > 0 {
		if err := s.runRedactionsBypass(ctx, request, []pendingRedaction{{fields: []string{}, accounts: accounts}}); err != nil {
			return err
		}
	}
	return s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		_, err := s.querier(ctx).Exec(ctx, `
			UPDATE privacy_requests
			   SET finish_on = $3,
			       names_kept_until = COALESCE($4, names_kept_until),
			       redacted_at = CASE WHEN $3::date IS NULL THEN COALESCE(redacted_at, now()) ELSE redacted_at END,
			       updated_at = now()
			 WHERE tenant_id = $1 AND id = $2`, scope(ctx), id, next, last)
		return err
	})
}

func (s *Service) finishTable(ctx context.Context, request *Request, t personalTable, accounts []string, due string, args []any) error {
	c, err := t.newChange(true, request.replacement, 4+len(args))
	if err != nil || len(c.sets) == 0 {
		return err
	}
	extra := due + " AND (" + strings.Join(c.left, " OR ") + ")"
	args = append(slices.Clone(args), c.args...)
	for {
		var (
			found   int
			pending []pendingRedaction
		)
		err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
			ids, err := s.ids(ctx, t, request.PersonID, accounts, extra, finishBatch, args...)
			if err != nil {
				return err
			}
			if found = len(ids); found == 0 {
				return nil
			}
			files, err := s.storedFiles(ctx, t, ids)
			if err != nil {
				return err
			}
			if len(files) > 0 {
				if _, err := s.querier(ctx).Exec(ctx, `UPDATE privacy_requests SET files_to_remove = files_to_remove || $3::text[] WHERE tenant_id = $1 AND id = $2`,
					scope(ctx), request.ID, files); err != nil {
					return err
				}
				request.files = append(request.files, files...)
			}
			pending, err = s.change(ctx, t, ids, true, request.replacement, nil)
			return err
		})
		if err != nil {
			return err
		}
		if err := s.runRedactionsBypass(ctx, *request, pending); err != nil {
			return err
		}
		if found < finishBatch {
			return nil
		}
	}
}

func plusYears(day *time.Time, years int) *time.Time {
	if day == nil {
		return nil
	}
	at := day.AddDate(years, 0, 0)
	return &at
}

func earlier(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func later(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

// RunDue finishes every erasure that has something left to do today, across
// workspaces. One that fails is tried again on the next run.
func (s *Service) RunDue(ctx context.Context) {
	rows, err := s.db.Query(tenant.BypassContext(ctx), `
		SELECT id, tenant_id::text, company_id FROM privacy_requests
		 WHERE finish_on <= $1 ORDER BY finish_on, id LIMIT 200`, s.now().UTC().AddDate(0, 0, 1))
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "privacy.finish_list_failed", logging.ErrorAttr(err))
		return
	}
	type due struct{ ID, TenantID, CompanyID string }
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "privacy.finish_list_failed", logging.ErrorAttr(err))
		return
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.TenantID, CompanyID: d.CompanyID})
		if err := s.finish(scoped, d.ID); err != nil {
			logging.InfraEvent(scoped, slog.LevelError, "privacy.finish_failed", slog.String("request_id", d.ID), logging.ErrorAttr(err))
		}
	}
}
