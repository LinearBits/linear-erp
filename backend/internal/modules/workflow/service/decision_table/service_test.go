package decision_table

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubDecisionTableRepo struct {
	list []DecisionTable
	get  *DecisionTable
}

func (s *stubDecisionTableRepo) ListDecisionTables(_ context.Context, _ string) ([]DecisionTable, error) {
	if s.list == nil {
		return []DecisionTable{}, nil
	}
	return s.list, nil
}

func (s *stubDecisionTableRepo) GetDecisionTable(_ context.Context, _ string) (*DecisionTable, error) {
	return s.get, nil
}

func (s *stubDecisionTableRepo) CreateDecisionTable(_ context.Context, dt *DecisionTable) error {
	s.list = append(s.list, *dt)
	return nil
}

func (s *stubDecisionTableRepo) CreateSoleDecisionTable(_ context.Context, dt *DecisionTable) error {
	if len(s.list) > 0 {
		return ErrTableExists
	}
	s.list = append(s.list, *dt)
	return nil
}

func (s *stubDecisionTableRepo) UpdateDecisionTable(_ context.Context, dt *DecisionTable) error {
	s.get.Version++
	dt.Version = s.get.Version
	return nil
}

func (s *stubDecisionTableRepo) UpdateDecisionTableIfVersion(ctx context.Context, dt *DecisionTable, baseVersion int64) error {
	if s.get.Version != baseVersion {
		return ErrVersionConflict
	}
	return s.UpdateDecisionTable(ctx, dt)
}

func (s *stubDecisionTableRepo) DeleteDecisionTable(_ context.Context, _ string) error {
	return nil
}

func (s *stubDecisionTableRepo) ListAllDecisionTables(_ context.Context, _, _ string) ([]DecisionTable, error) {
	return s.list, nil
}

func (s *stubDecisionTableRepo) ListAllDecisionTablesWithContent(_ context.Context, _, _ string) ([]DecisionTable, error) {
	return s.list, nil
}

func TestMarshalDecisionTableContent(t *testing.T) {
	tests := []struct {
		name    string
		content json.RawMessage
		wantErr bool
	}{
		{name: "empty defaults to skeleton", content: nil, wantErr: false},
		{name: "valid json", content: json.RawMessage(`{"nodes":[],"edges":[]}`), wantErr: false},
		{name: "invalid json", content: json.RawMessage(`{`), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := MarshalDecisionTableContent(tt.content)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestService_ListDecisionTables_UnknownLogicKey(t *testing.T) {
	notFound := errors.New("logic key not found")
	svc := NewService(&stubDecisionTableRepo{}, Rules{Exists: func(key string) bool { return key == "known.key" }}, notFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	_, err := svc.ListDecisionTables(ctx, "unknown.key")
	if !errors.Is(err, notFound) {
		t.Fatalf("expected notFound, got %v", err)
	}

	out, err := svc.ListDecisionTables(ctx, "known.key")
	if err != nil {
		t.Fatalf("ListDecisionTables: %v", err)
	}
	if out == nil {
		t.Fatal("expected non-nil slice")
	}
}

func TestValidateJDM_RejectsEmptyContent(t *testing.T) {
	if err := ValidateJDM(nil); err == nil {
		t.Fatal("expected error for empty JDM content")
	}
}

func TestDecisionTablePolicy_NormalizesInputAndUpdate(t *testing.T) {
	if got := normalizeDecisionTableInput(nil); got == nil || len(got) != 0 {
		t.Fatalf("expected empty input map, got %#v", got)
	}

	existing := &DecisionTable{
		Name:        "Old",
		Description: "Old description",
		DraftStatus: "published",
	}
	now := time.Unix(100, 0)
	applyDecisionTableUpdate(
		existing,
		UpsertDecisionTableRequest{
			Name:        " New ",
			Description: " ",
		},
		[]byte(`{"nodes":[],"edges":[]}`),
		now,
	)

	if existing.Name != "New" {
		t.Fatalf("expected trimmed name, got %q", existing.Name)
	}
	if existing.Description != "Old description" {
		t.Fatalf("expected blank description update to preserve old value, got %q", existing.Description)
	}
	if existing.DraftStatus != "draft" || !existing.UpdatedAt.Equal(now) {
		t.Fatalf("expected draft status and updated timestamp, got %q %v", existing.DraftStatus, existing.UpdatedAt)
	}
}

func companyScope() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

func TestService_SaveRejectsInvalidContentAsValidationError(t *testing.T) {
	existing := &DecisionTable{ID: "dt-1", LogicKey: "sales.credit_check", Version: 1}
	svc := NewService(&stubDecisionTableRepo{get: existing}, Rules{}, nil)

	for name, content := range map[string]string{
		"not json":           `{`,
		"not a decision doc": `{"nodes":[{"id":"n1","type":"decisionTableNode"}],"edges":[]}`,
	} {
		_, err := svc.UpdateDecisionTable(companyScope(), "dt-1", UpsertDecisionTableRequest{Content: json.RawMessage(content)})
		if apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("%s: a bad document is the author's mistake (422), got %v", name, err)
		}
	}
}

func TestService_SaveAcceptsRowsTheLintOnlyWarnsAbout(t *testing.T) {
	collect := lintJDM(t, "collect", ageIn, catOut, []map[string]any{
		{"inAge": "> 18", "outCat": `"adult"`},
		{"inAge": "> 18", "outCat": `"senior"`},
	})
	existing := &DecisionTable{ID: "dt-1", LogicKey: "sales.credit_check", Version: 1}
	svc := NewService(&stubDecisionTableRepo{get: existing}, Rules{}, nil)

	if _, err := svc.UpdateDecisionTable(companyScope(), "dt-1", UpsertDecisionTableRequest{Content: collect}); err != nil {
		t.Fatalf("two collect rows with the same condition are a valid table, got %v", err)
	}
}

func TestService_UpdateHonoursTheBaseVersion(t *testing.T) {
	existing := &DecisionTable{ID: "dt-1", LogicKey: "sales.credit_check", Version: 4}
	svc := NewService(&stubDecisionTableRepo{get: existing}, Rules{}, nil)
	content := json.RawMessage(logicdefaults.SalesCreditCheckJDM)
	stale, current := int64(3), int64(4)

	if _, err := svc.UpdateDecisionTable(companyScope(), "dt-1", UpsertDecisionTableRequest{Content: content, Version: &stale}); !apperr.IsConflict(err) {
		t.Fatalf("a save based on an old version must be a conflict, got %v", err)
	}
	saved, err := svc.UpdateDecisionTable(companyScope(), "dt-1", UpsertDecisionTableRequest{Content: content, Version: &current})
	if err != nil {
		t.Fatalf("a save based on the current version must succeed: %v", err)
	}
	if saved.Version != 5 {
		t.Fatalf("the response must carry the stored version, got %d", saved.Version)
	}
}

func TestService_TableOnlyRuleHoldsOneTable(t *testing.T) {
	repo := &stubDecisionTableRepo{}
	svc := NewService(repo, Rules{TableOnly: func(key string) bool { return key == "sales.credit_check" }}, nil)

	if _, err := svc.CreateDecisionTable(companyScope(), "sales.credit_check", UpsertDecisionTableRequest{Name: "First"}); err != nil {
		t.Fatalf("first table: %v", err)
	}
	if _, err := svc.CreateDecisionTable(companyScope(), "sales.credit_check", UpsertDecisionTableRequest{Name: "Second"}); !apperr.IsConflict(err) {
		t.Fatalf("a second table for a table-only rule must be a conflict, got %v", err)
	}
	if _, err := svc.CreateDecisionTable(companyScope(), "pricing.resolve", UpsertDecisionTableRequest{Name: "A"}); err != nil {
		t.Fatalf("graph rules may hold several tables: %v", err)
	}
	if _, err := svc.CreateDecisionTable(companyScope(), "pricing.resolve", UpsertDecisionTableRequest{Name: "B"}); err != nil {
		t.Fatalf("graph rules may hold several tables: %v", err)
	}
}

func TestService_CreateRequiresACompany(t *testing.T) {
	svc := NewService(&stubDecisionTableRepo{}, Rules{}, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if _, err := svc.CreateDecisionTable(ctx, "sales.credit_check", UpsertDecisionTableRequest{}); !apperr.IsBadRequest(err) {
		t.Fatalf("a table cannot be created outside a company, got %v", err)
	}
}

func TestIsSyntheticTableID(t *testing.T) {
	for id, want := range map[string]bool{
		"": true, " ": true, "platform-default": true, "platform-anything": true,
		"tenant-default": true, "template-table": true,
		"0b9f6c1e-1c9c-4f5e-9a51-3d2b8f0a7c11": false, "dt-totsy-promotions_apply": false,
	} {
		if got := IsSyntheticTableID(id); got != want {
			t.Fatalf("IsSyntheticTableID(%q) = %v, want %v", id, got, want)
		}
	}
}
