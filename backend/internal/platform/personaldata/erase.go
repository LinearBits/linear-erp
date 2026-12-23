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

// Erase carries out a request to erase: the person's own records in one
// transaction, then what is left of their name elsewhere. The caller checked
// that the approver is not the one who asked.
func (s *Service) Erase(ctx context.Context, id, note string) (Request, error) {
	if err := checkReason(note); err != nil {
		return Request{}, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return Request{}, err
	}
	var out Request
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		out, err = s.eraseOwnRecords(ctx, id, note, settings)
		return err
	})
	if err != nil {
		return Request{}, err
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

func (s *Service) eraseOwnRecords(ctx context.Context, id, note string, settings Settings) (Request, error) {
	request, err := s.load(ctx, id, true)
	if err != nil {
		return Request{}, err
	}
	if request.Kind != KindErase {
		return Request{}, apperr.Validation("this request asks for a copy, not for erasure")
	}
	if request.Status != statusOpen {
		return Request{}, errDecided
	}
	q := s.querier(ctx)
	if _, err := q.Exec(ctx, `SET LOCAL statement_timeout = '5min'`); err != nil {
		return Request{}, err
	}
	list, err := tables(ctx, q, request.PersonKind)
	if err != nil {
		return Request{}, err
	}
	name, erased, err := s.person(ctx, list, request.PersonID, true)
	if err != nil {
		return Request{}, err
	}
	if erased {
		return Request{}, apperr.Conflict("this person's details were already erased")
	}
	accounts, err := s.accounts(ctx, list, request.PersonID)
	if err != nil {
		return Request{}, err
	}
	blockers, err := s.blockers(ctx, list, request.PersonID, accounts)
	if err != nil {
		return Request{}, err
	}
	if len(blockers) > 0 {
		return Request{}, apperr.Conflict("this person cannot be erased yet: " + blockers[0]).WithDetails(map[string]any{"blockers": blockers})
	}
	replacement := settings.replacement(request.PersonKind)
	// The approval stands before the first change: the audit log only lets go of
	// a person's details for a request that was approved.
	if _, err := q.Exec(ctx, `
		UPDATE privacy_requests SET status = 'completed', decided_by_id = $3, decided_at = $4, decision_note = NULLIF($5, ''),
		       replacement_name = $6, keep_names_years = $7, finish_on = $8, updated_at = now()
		 WHERE tenant_id = $1 AND id = $2`,
		scope(ctx), id, tenant.FromContext(ctx).UserID, s.now(), note, replacement, settings.KeepNamesYears, s.today(ctx)); err != nil {
		return Request{}, err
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
			return Request{}, err
		}
	}

	totals := heldTotals{}
	var files []string
	for i, t := range list {
		ids := found[i]
		if len(ids) == 0 {
			continue
		}
		held := Held{Label: t.Label, Records: int64(len(ids))}
		stored, err := s.storedFiles(ctx, t, ids)
		if err != nil {
			return Request{}, err
		}
		files = append(files, stored...)
		// A document keeps its name here; finish replaces it once it is due.
		if err := s.change(ctx, request, t, ids, t.Document == "", replacement, []string{name}); err != nil {
			return Request{}, err
		}
		if t.Document != "" && settings.KeepNamesYears > 0 {
			// #nosec G201 -- declared by the module that owns the table.
			if err := q.QueryRow(ctx, `SELECT count(*) `+t.from()+` AND `+t.documentDay()+` > $4`,
				scope(ctx), request.PersonID, accounts, s.keptSince(ctx, settings.KeepNamesYears)).Scan(&held.NameStays); err != nil {
				return Request{}, err
			}
		}
		totals.add(held)
	}
	// The request list is a place the name stands too, on earlier requests as well.
	result, err := json.Marshal(map[string]any{"removed": totals.list})
	if err != nil {
		return Request{}, err
	}
	if _, err := q.Exec(ctx, `
		UPDATE privacy_requests SET person_name = $5, note = NULL,
		       result = CASE WHEN id = $6 THEN $7::jsonb ELSE result END,
		       files_to_remove = CASE WHEN id = $6 THEN $8::text[] ELSE files_to_remove END, updated_at = now()
		 WHERE tenant_id = $1 AND company_id = $2 AND person_kind = $3 AND person_id = $4`,
		scope(ctx), tenant.FromContext(ctx).CompanyID, request.PersonKind, request.PersonID, replacement, id, result,
		orEmpty(slices.Compact(slices.Sorted(slices.Values(files))))); err != nil {
		return Request{}, err
	}
	if err := s.audit(ctx, "PrivacyRequest", id, "erase", map[string]any{
		"person_kind": request.PersonKind, "person_id": request.PersonID, "removed": totals.list, "decision_note": note,
	}); err != nil {
		return Request{}, err
	}
	return s.load(ctx, id, false)
}

// change takes the personal data out of the rows and out of the copies the
// audit log, the revisions and the outbox keep of them.
func (s *Service) change(ctx context.Context, request Request, t personalTable, ids []string, names bool, replacement string, called []string) error {
	c, err := t.newChange(names, replacement, 2)
	if err != nil {
		return err
	}
	if len(c.sets) == 0 {
		return nil
	}
	// #nosec G201 -- declared by the module that owns the table; names are quoted.
	if _, err := s.querier(ctx).Exec(ctx, fmt.Sprintf(`UPDATE %s t SET %s WHERE t.tenant_id = $1 AND t.id::text = ANY ($2)`,
		t.quoted(), strings.Join(c.sets, ", ")), append([]any{scope(ctx), ids}, c.args...)...); err != nil {
		return fmt.Errorf("erase %s: %w", t.Table, err)
	}
	if err := s.redactCopies(ctx, request, ids, c.fields, called, nil); err != nil || len(t.RecordHistory) == 0 {
		return err
	}
	// #nosec G201 -- declared by the module that owns the table; names are quoted.
	rows, err := s.querier(ctx).Query(ctx, fmt.Sprintf(`SELECT DISTINCT t.entity_id FROM %s t WHERE t.tenant_id = $1 AND t.id::text = ANY ($2)`, t.quoted()), scope(ctx), ids)
	if err != nil {
		return err
	}
	records, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return s.redactCopies(ctx, request, records, t.RecordHistory, nil, nil)
}

func (s *Service) redactCopies(ctx context.Context, request Request, ids, fields, called, accounts []string) error {
	var n int64
	if err := s.querier(ctx).QueryRow(ctx, `SELECT public.redact_erased_person($1, $2, $3, $4, $5)`,
		request.ID, append(slices.Clone(ids), request.PersonID), fields, orEmpty(called), orEmpty(accounts)).Scan(&n); err != nil {
		return fmt.Errorf("remove the person from the history: %w", err)
	}
	return nil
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
			due, args = " AND "+t.documentDay()+" <= $4", []any{s.keptSince(ctx, request.keepYears)}
		}
		if err := s.finishTable(ctx, &request, t, accounts, due, args); err != nil {
			return err
		}
		if t.Document == "" {
			continue
		}
		var first, final *time.Time
		// #nosec G201 -- declared by the module that owns the table.
		if err := s.querier(ctx).QueryRow(ctx, `SELECT min(`+t.documentDay()+`), max(`+t.documentDay()+`) `+t.from()+` AND `+t.documentDay()+` > $4`,
			scope(ctx), request.PersonID, accounts, s.keptSince(ctx, request.keepYears)).Scan(&first, &final); err != nil {
			return err
		}
		next, last = earlier(next, plusYears(first, request.keepYears)), later(last, plusYears(final, request.keepYears))
	}
	if err := s.removeFiles(ctx, request); err != nil {
		return err
	}
	return s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		// Who did what stays readable in the history for as long as their name
		// stays on documents.
		if next == nil && len(accounts) > 0 {
			if err := s.redactCopies(ctx, request, nil, []string{}, nil, accounts); err != nil {
				return err
			}
		}
		_, err := s.querier(ctx).Exec(ctx, `
			UPDATE privacy_requests SET finish_on = $3, names_kept_until = COALESCE($4, names_kept_until), updated_at = now()
			 WHERE tenant_id = $1 AND id = $2`, scope(ctx), id, next, last)
		return err
	})
}

func (s *Service) finishTable(ctx context.Context, request *Request, t personalTable, accounts []string, due string, args []any) error {
	c, err := t.newChange(true, request.replacement, 3+len(args))
	if err != nil || len(c.sets) == 0 {
		return err
	}
	extra := due + " AND (" + strings.Join(c.left, " OR ") + ")"
	args = append(slices.Clone(args), c.args...)
	for {
		var found int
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
			return s.change(ctx, *request, t, ids, true, request.replacement, nil)
		})
		if err != nil {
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
