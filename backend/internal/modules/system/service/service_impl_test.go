package service

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubSystemRepo struct{ testutil.StubEntityRepository }

func (s *stubSystemRepo) Get(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, errors.New("not found")
}

func (s *stubSystemRepo) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if out["id"] == nil || out["id"] == "" {
		out["id"] = "gen-id"
	}
	return out, nil
}

func (s *stubSystemRepo) Update(_ context.Context, _, _ string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (s *stubSystemRepo) Delete(_ context.Context, _, _ string) (bool, error) { return true, nil }

func (s *stubSystemRepo) HardDelete(_ context.Context, _, _ string) (bool, error) { return true, nil }

func (s *stubSystemRepo) List(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

var _ plugincaps.CRUDPort = crud.NewCRUDPort((*stubSystemRepo)(nil))
