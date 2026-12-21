package finance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type trackingPostService struct {
	mockFinanceService
	lastReq financetypes.CreateJournalEntryRequest
}

func (s *trackingPostService) CreateJournalEntry(_ context.Context, req financetypes.CreateJournalEntryRequest) (*financetypes.AccountingResponse, error) {
	s.lastReq = req
	return &financetypes.AccountingResponse{Success: true, JournalID: "j-post-1"}, nil
}

func (s *trackingPostService) PostingAccounts(context.Context, string, string, []string) (map[string]string, error) {
	return nil, nil
}

// profilePostService is a finance service whose posting profile is profile.
type profilePostService struct {
	trackingPostService
	profile map[string]string
}

func (s *profilePostService) PostingAccount(_ context.Context, _, _, symbol string) (string, error) {
	if id := s.profile[symbol]; id != "" {
		return id, nil
	}
	return "", apperr.Validation("set the " + symbol + " posting account")
}

func (s *profilePostService) PostingAccounts(_ context.Context, _, _ string, refs []string) (map[string]string, error) {
	out := map[string]string{}
	for _, ref := range refs {
		if id := s.profile[ref]; id != "" {
			out[ref] = id
		}
	}
	return out, nil
}

type errPostService struct {
	trackingPostService
	err error
}

func (s *errPostService) CreateJournalEntry(_ context.Context, _ financetypes.CreateJournalEntryRequest) (*financetypes.AccountingResponse, error) {
	return nil, s.err
}

func seededAccountsPort() plugincaps.CRUDPort {
	return seededAccountsPortWithCurrency("USD")
}

func seededAccountsPortWithCurrency(currency string) plugincaps.CRUDPort {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": currency})
	mock.Seed("Account", map[string]any{"id": "a1", "tenant_id": "t1", "company_id": "c1", "account_code": "1000", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "a2", "tenant_id": "t1", "company_id": "c1", "account_code": "2000", "is_active": true})
	return crud.NewCRUDPort(mock)
}

func TestFinancePostPortKeepsFourDecimalJournal(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &trackingPostService{}
	port := NewFinancePostPort(svc, seededAccountsPortWithCurrency("CLF"))
	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c1", DedupeKey: "four-decimal:1",
		Lines: []plugincaps.JournalLine{{AccountID: "a1", Debit: 0.004}, {AccountID: "a2", Credit: 0.004}},
	})
	if err != nil || !res.Posted || res.EntryID != "j-post-1" {
		t.Fatalf("four-decimal posting = %+v, %v; want a persisted journal", res, err)
	}
}

func TestFinancePostPortNormalizesFloatNoiseBeforeJournalJSON(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &trackingPostService{}
	port := NewFinancePostPort(svc, seededAccountsPort())
	partA, partB := 0.1, 0.2
	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c1", DedupeKey: "float-noise:1",
		Lines: []plugincaps.JournalLine{{AccountID: "a1", Debit: partA + partB}, {AccountID: "a2", Credit: 0.3}},
	})
	if err != nil || !res.Posted || !strings.Contains(svc.lastReq.Entries, `"debit":0.3`) {
		t.Fatalf("float-noise posting = %+v, %v, entries=%s", res, err, svc.lastReq.Entries)
	}
}

func TestFinancePostPortSkipsValidZeroNetJournal(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &trackingPostService{}
	port := NewFinancePostPort(svc, seededAccountsPort())
	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c1", DedupeKey: "zero-net:1",
		Lines: []plugincaps.JournalLine{{AccountID: "a1", Debit: 1.25}, {AccountID: "a1", Credit: 1.25}},
	})
	if err != nil || !res.Posted || res.EntryID != "" || svc.lastReq.Entries != "" {
		t.Fatalf("zero-net posting = %+v, %v; unexpected persisted journal %+v", res, err, svc.lastReq)
	}
}

func TestFinancePostPortZeroNetRespectsCompanyScope(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "a2", "tenant_id": "t1", "company_id": "c2", "is_active": true})
	port := NewFinancePostPort(&trackingPostService{}, crud.NewCRUDPort(mock))
	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c2", DedupeKey: "cross-company:1",
		Lines: []plugincaps.JournalLine{{AccountID: "a2", Debit: 1}, {AccountID: "a2", Credit: 1}},
	})
	if err != nil || res.Posted || len(res.ValidationErrors) == 0 || !strings.Contains(res.ValidationErrors[0], "company") {
		t.Fatalf("cross-company zero-net posting = %+v, %v; want validation", res, err)
	}
}

func TestFinancePostPortDoesNotSkipInvalidZeroNetLines(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name  string
		lines []plugincaps.JournalLine
	}{
		{"below currency precision", []plugincaps.JournalLine{{AccountID: "a1", Debit: 0.001}, {AccountID: "a1", Credit: 0.001}}},
		{"non-finite", []plugincaps.JournalLine{{AccountID: "a1", Debit: math.NaN()}, {AccountID: "a1", Credit: 1}}},
		{"both sides on one line", []plugincaps.JournalLine{{AccountID: "a1", Debit: 1, Credit: 1}}},
		{"total exceeds ledger range", []plugincaps.JournalLine{{AccountID: "a1", Debit: 6e9}, {AccountID: "a1", Debit: 6e9}, {AccountID: "a1", Credit: 6e9}, {AccountID: "a1", Credit: 6e9}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := NewFinancePostPort(&errPostService{err: apperr.Validation("invalid journal line")}, seededAccountsPort())
			res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{CompanyID: "c1", DedupeKey: "invalid:1", Lines: tc.lines})
			if err != nil || res.Posted || len(res.ValidationErrors) == 0 {
				t.Fatalf("invalid zero-net journal = %+v, %v; want validation", res, err)
			}
		})
	}
}

func TestNewFinancePostPort_PostJournalEntry(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	svc := &trackingPostService{}
	port := NewFinancePostPort(svc, seededAccountsPort())
	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   "c1",
		Description: "test post",
		DedupeKey:   "test:1",
		Lines: []plugincaps.JournalLine{
			{AccountID: "a1", Debit: 50, Description: "debit"},
			{AccountID: "a2", Credit: 50, Description: "credit"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Posted || res.EntryID != "j-post-1" {
		t.Fatalf("res=%+v", res)
	}
	if svc.lastReq.CompanyID != "c1" {
		t.Fatalf("req=%+v", svc.lastReq)
	}
}

func TestNewFinancePostPort_EmptyLines(t *testing.T) {
	port := NewFinancePostPort(&trackingPostService{}, crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	res, err := port.PostJournalEntry(context.Background(), plugincaps.JournalEntryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Posted || len(res.ValidationErrors) == 0 {
		t.Fatalf("res=%+v", res)
	}
}

func TestNewFinancePostPort_GetAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "acc-1", "company_id": "c1", "account_code": "1000"})
	port := NewFinancePostPort(&trackingPostService{}, crud.NewCRUDPort(mock))
	row, err := port.GetAccount(context.Background(), "c1", "1000")
	if err != nil || row["id"] != "acc-1" {
		t.Fatalf("row=%v err=%v", row, err)
	}
}

func TestNewFinancePostPort_GetAccount_NotFound(t *testing.T) {
	port := NewFinancePostPort(&trackingPostService{}, crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	row, err := port.GetAccount(context.Background(), "c1", "9999")
	if err != nil || row != nil {
		t.Fatalf("row=%v err=%v", row, err)
	}
}

func TestNewFinancePostPort_PostJournalEntry_ServiceError(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	req := plugincaps.JournalEntryRequest{
		CompanyID: "c1",
		DedupeKey: "test:1",
		Lines: []plugincaps.JournalLine{
			{AccountID: "a1", Debit: 10},
			{AccountID: "a2", Credit: 10},
		},
	}

	// Validation failures come back in the result, per the port contract.
	port := NewFinancePostPort(&errPostService{err: apperr.Validation("posting date falls in a closed fiscal period")}, seededAccountsPort())
	res, err := port.PostJournalEntry(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Posted || len(res.ValidationErrors) == 0 {
		t.Fatalf("res=%+v", res)
	}

	// Infrastructure failures are errors so callers roll back.
	port = NewFinancePostPort(&errPostService{err: fmt.Errorf("post failed")}, seededAccountsPort())
	res, err = port.PostJournalEntry(ctx, req)
	if err == nil || res.Posted {
		t.Fatalf("expected infra error, res=%+v err=%v", res, err)
	}
}

// The dedupe key is required and kept apart from the business reference.
func TestNewFinancePostPort_PostJournalEntry_DedupeKey(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &trackingPostService{}
	port := NewFinancePostPort(svc, seededAccountsPort())
	req := plugincaps.JournalEntryRequest{
		CompanyID: "c1",
		Lines: []plugincaps.JournalLine{
			{AccountID: "a1", Debit: 25, Description: "dr"},
			{AccountID: "a2", Credit: 25, Description: "cr"},
		},
		ReferenceType:   "payroll_run",
		ReferenceID:     "run-1",
		ReferenceNumber: "PR-1",
	}
	if res, err := port.PostJournalEntry(ctx, req); err != nil || res.Posted {
		t.Fatalf("a posting without a dedupe key must be refused: %+v %v", res, err)
	}
	req.DedupeKey = "payroll-run:run-1"
	if _, err := port.PostJournalEntry(ctx, req); err != nil {
		t.Fatal(err)
	}
	got := svc.lastReq
	if got.DedupeKey != "payroll-run:run-1" || got.ReferenceType != "payroll_run" || got.ReferenceID != "run-1" || got.ReferenceNumber != "PR-1" {
		t.Fatalf("req=%+v", got)
	}
	if got.JournalType != "payroll_run" {
		t.Fatalf("an untyped posting is filed under what it posts for, got journal type %q", got.JournalType)
	}
	req.JournalType, req.ReferenceType = "", ""
	if _, err := port.PostJournalEntry(ctx, req); err != nil {
		t.Fatal(err)
	}
	if svc.lastReq.JournalType != "general" {
		t.Fatalf("journal type = %q, want general", svc.lastReq.JournalType)
	}
}

// A posting symbol books to the account the company's posting profile maps
// it to; one it does not map refuses the posting; an account id books to that
// account; anything else (a name, a code, another company's account) is not
// an account.
func TestNewFinancePostPort_ResolvesThroughThePostingProfile(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &profilePostService{profile: map[string]string{"cash": "a1", "sales_revenue": "a2"}}
	port := NewFinancePostPort(svc, seededAccountsPort())

	res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c1",
		DedupeKey: "test:1",
		Lines:     []plugincaps.JournalLine{{AccountID: "cash", Debit: 10}, {AccountID: "sales_revenue", Credit: 10}},
	})
	if err != nil || !res.Posted {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !strings.Contains(svc.lastReq.Entries, `"account_id":"a1"`) || !strings.Contains(svc.lastReq.Entries, `"account_id":"a2"`) {
		t.Fatalf("entries = %s, want accounts a1 and a2", svc.lastReq.Entries)
	}

	if _, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID: "c1",
		DedupeKey: "test:1",
		Lines:     []plugincaps.JournalLine{{AccountID: "tips_payable", Debit: 10}, {AccountID: "a2", Credit: 10}},
	}); err == nil || !strings.Contains(err.Error(), "tips_payable") {
		t.Fatalf("an unmapped symbol must refuse the posting, got %v", err)
	}

	for _, ref := range []string{"1000", "Cash", "pos_cash", "payroll-expense"} {
		res, err := port.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
			CompanyID: "c1",
			Lines:     []plugincaps.JournalLine{{AccountID: ref, Debit: 10}, {AccountID: "a2", Credit: 10}},
		})
		if err != nil || res.Posted || len(res.ValidationErrors) != 1 {
			t.Fatalf("%q: res=%+v err=%v, want it refused as not an account", ref, res, err)
		}
	}
}
