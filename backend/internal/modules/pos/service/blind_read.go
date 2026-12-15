package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Blind close reaches every read of a till's running cash, not only the
// session operations: the entities API lists cashier sessions (Cashier
// Sessions, the till's session pickers) and registers (the register picker,
// whose card shows the register's current balance). An open register's
// current_balance moves with every cash sale and movement, so it is the
// expected drawer cash itself.

// blindRegisterFigures are the register fields a blind closer does not read
// while the register's shift is live.
var blindRegisterFigures = []string{"current_balance"}

// blindReadService is the entities-API view of cashier sessions or registers:
// rows a blind closer reads lose the running cash figures. Writes and
// internal reads (the service itself, the CRUD port) are untouched.
type blindReadService struct {
	crud.Service
	svc *DefaultService
	// hide reports which keys the caller may not read on row.
	// The caller is already known to read blind.
	hide func(rules posSettings, row map[string]any) []string
}

// BlindReadServices returns the cashier session and register services the
// entities API serves, with blind close applied to their reads. A service that
// is not the default implementation is returned unchanged.
func BlindReadServices(svc Service) (sessions, registers crud.Service) {
	d, ok := svc.(*DefaultService)
	if !ok {
		return svc, svc.Registers()
	}
	return &blindReadService{Service: svc, svc: d, hide: hiddenSessionFigures},
		&blindReadService{Service: svc.Registers(), svc: d, hide: hiddenRegisterFigures}
}

func hiddenSessionFigures(rules posSettings, row map[string]any) []string {
	if rules.BlindClose && sessionIsOpen(row) {
		return blindSessionFigures
	}
	return nil
}

func hiddenRegisterFigures(rules posSettings, row map[string]any) []string {
	if rules.BlindClose && registerShiftActive(row) {
		return blindRegisterFigures
	}
	return nil
}

// Config keeps the wrapped service's entity config visible to the registry
// and the entities API (archivable/voidable checks).
func (b *blindReadService) Config() crud.EntityConfig {
	if c, ok := b.Service.(interface{ Config() crud.EntityConfig }); ok {
		return c.Config()
	}
	return crud.EntityConfig{}
}

// redact applies blind close to rows. A caller who may approve or manage
// sessions reads everything; settings are read once per call.
func (b *blindReadService) redact(ctx context.Context, rows []map[string]any) ([]map[string]any, error) {
	if len(rows) == 0 || b.svc.canApproveSessions(ctx) || b.svc.canManageSessions(ctx) {
		return rows, nil
	}
	rules, err := b.svc.posSettingsFor(ctx, "")
	if err != nil {
		return nil, b.svc.LogInfraError(ctx, "blind_read.settings", err)
	}
	if !rules.BlindClose {
		return rows, nil
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		if keys := b.hide(rules, row); len(keys) > 0 {
			row = withoutKeys(row, keys)
		}
		out[i] = row
	}
	return out, nil
}

func (b *blindReadService) redactOne(ctx context.Context, row map[string]any, err error) (map[string]any, error) {
	if err != nil || row == nil {
		return row, err
	}
	rows, err := b.redact(ctx, []map[string]any{row})
	if err != nil {
		return nil, err
	}
	return rows[0], nil
}

func (b *blindReadService) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := b.Service.Get(ctx, id)
	return b.redactOne(ctx, row, err)
}

func (b *blindReadService) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := b.Service.List(ctx, filters, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	rows, err = b.redact(ctx, rows)
	return rows, total, err
}

func (b *blindReadService) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	rows, err := b.Service.ListData(ctx, filters, limit, offset)
	if err != nil {
		return nil, err
	}
	return b.redact(ctx, rows)
}

func (b *blindReadService) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	rows, err := b.Service.Search(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	return b.redact(ctx, rows)
}

func (b *blindReadService) SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error) {
	rows, total, err := b.Service.SearchPage(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	rows, err = b.redact(ctx, rows)
	return rows, total, err
}

func (b *blindReadService) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	rows, total, remaining, err := b.Service.ListWithCursor(ctx, filters, limit, cursor)
	if err != nil {
		return nil, 0, 0, err
	}
	rows, err = b.redact(ctx, rows)
	return rows, total, remaining, err
}

func (b *blindReadService) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	res, err := b.Service.QueryPage(ctx, params)
	if err != nil {
		return res, err
	}
	if res.Items, err = b.redact(ctx, res.Items); err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	for key, rows := range res.Groups {
		if res.Groups[key], err = b.redact(ctx, rows); err != nil {
			return plugincaps.QueryPageResult{}, err
		}
	}
	return res, nil
}

var _ crud.Service = (*blindReadService)(nil)

// readsBlindNow reports whether the caller reads open tills blind: the
// company closes blind and the caller may neither approve nor manage sessions.
func (s *DefaultService) readsBlindNow(ctx context.Context, companyID string) (bool, error) {
	if s.canApproveSessions(ctx) || s.canManageSessions(ctx) {
		return false, nil
	}
	rules, err := s.posSettingsFor(ctx, companyID)
	if err != nil {
		return false, s.LogInfraError(ctx, "blind_read.settings", err)
	}
	return rules.BlindClose, nil
}

// blindRegister drops a live register's drawer balance for a blind reader.
func (s *DefaultService) blindRegister(ctx context.Context, reg *types.Register) error {
	if reg == nil || reg.CurrentBalance == nil || !registerShiftActive(map[string]any{"status": reg.Status}) {
		return nil
	}
	blind, err := s.readsBlindNow(ctx, reg.CompanyID)
	if err != nil {
		return err
	}
	if blind {
		reg.CurrentBalance = nil
	}
	return nil
}

// blindRegisterRow is blindRegister for a register row.
func (s *DefaultService) blindRegisterRow(ctx context.Context, row map[string]any) (map[string]any, error) {
	if row == nil || !registerShiftActive(row) {
		return row, nil
	}
	blind, err := s.readsBlindNow(ctx, crud.Stringify(row["company_id"]))
	if err != nil || !blind {
		return row, err
	}
	return withoutKeys(row, blindRegisterFigures), nil
}

// blindSessionResponse drops an open session's running figures for a blind reader.
func (s *DefaultService) blindSessionResponse(ctx context.Context, r *types.SessionResponse) error {
	if r == nil || r.Status != sessionStatusOpen {
		return nil
	}
	blind, err := s.readsBlindNow(ctx, r.CompanyID)
	if err != nil {
		return err
	}
	if blind {
		r.TotalCash, r.TotalSales, r.ExpectedBalance, r.ClosingBalance, r.DisplayBalance = 0, 0, 0, 0, 0
	}
	return nil
}
