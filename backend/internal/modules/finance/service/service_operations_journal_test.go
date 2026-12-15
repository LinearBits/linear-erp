package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestPersistJournalReusesDedupeKeyBeforePosting(t *testing.T) {
	existing := &types.Journal{BaseModel: types.BaseModel{ID: "existing"}, Status: "posted"}
	repo := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"source:1": existing}}
	svc := &DefaultService{financeRepo: repo}
	journal := &types.Journal{BaseModel: types.BaseModel{ID: "new", TenantID: "t1", CompanyID: "c1"}, Status: "posted", DedupeKey: "source:1"}
	if err := svc.persistJournal(context.Background(), journal, nil); err != nil {
		t.Fatal(err)
	}
	if journal.ID != existing.ID || repo.createdJournal != nil {
		t.Fatalf("dedupe check posted again: id=%s created=%+v", journal.ID, repo.createdJournal)
	}
}

func TestPersistJournalRejectsNonPostedDedupeKey(t *testing.T) {
	repo := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		"source:1": {BaseModel: types.BaseModel{ID: "existing"}, Status: "draft"},
	}}
	svc := &DefaultService{financeRepo: repo}
	journal := &types.Journal{BaseModel: types.BaseModel{ID: "new", TenantID: "t1", CompanyID: "c1"}, Status: "posted", DedupeKey: "source:1"}
	if err := svc.persistJournal(context.Background(), journal, nil); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("non-posted dedupe key was accepted: %v", err)
	}
	if repo.createdJournal != nil {
		t.Fatal("new journal was posted with a non-posted dedupe key")
	}
}

func TestJournalDateParsingRejectsTrailingText(t *testing.T) {
	for _, raw := range []string{"2026-10-01extra", "2026-10-01T99:00:00Z"} {
		if parsed := parseJournalDate(raw); !parsed.IsZero() {
			t.Fatalf("invalid date %q parsed as %v", raw, parsed)
		}
		if _, err := journalDocDate(map[string]any{"journal_date": raw}); err == nil {
			t.Fatalf("posting accepted invalid journal_date %q", raw)
		}
	}
	date, err := journalDocDate(map[string]any{"journal_date": "2026-10-01"})
	if err != nil || date.Format(time.DateOnly) != "2026-10-01" {
		t.Fatalf("valid date = %v, err = %v", date, err)
	}
}

func TestParseManualJournalEntries_Valid(t *testing.T) {
	entries, raw, debit, credit, err := parseManualJournalEntries(`[
		{"account_id":"a1","debit":100,"credit":0},
		{"account_id":"a2","debit":0,"credit":100,"notes":"offset"}
	]`, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || debit != 100 || credit != 100 || len(raw) == 0 {
		t.Fatalf("entries=%d debit=%v credit=%v", len(entries), debit, credit)
	}
}

func TestParseManualJournalEntries_EmptyDefaultsToArray(t *testing.T) {
	entries, _, debit, credit, err := parseManualJournalEntries("", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 || debit != 0 || credit != 0 {
		t.Fatalf("entries=%d", len(entries))
	}
}

func TestParseManualJournalEntries_InvalidJSON(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`not-json`, 2)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseManualJournalEntriesRejectsHiddenSubMinorAmount(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`[{"account_id":"a1","debit":1.0000000000000001}]`, 2)
	if err == nil {
		t.Fatal("sub-cent digits must not disappear during JSON decoding")
	}
}

func TestParseManualJournalEntriesCurrencyPrecision(t *testing.T) {
	for _, tc := range []struct {
		name, amount string
		decimals     int
		valid        bool
	}{
		{"cents", "1e-2", 2, true},
		{"sub-cent", "0.001", 2, false},
		{"whole yen", "1", 0, true},
		{"fractional yen", "1.5", 0, false},
		{"fils", "0.001", 3, true},
		{"sub-fils", "0.0001", 3, false},
		{"four-decimal unit", "0.0001", 4, true},
		{"sub-four-decimal unit", "0.00001", 4, false},
		{"quoted number", `"1.23"`, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, _, err := parseManualJournalEntries(`[{"account_id":"a1","debit":`+tc.amount+`}]`, tc.decimals)
			if (err == nil) != tc.valid {
				t.Fatalf("amount %s at %d decimals: err=%v, want valid=%v", tc.amount, tc.decimals, err, tc.valid)
			}
		})
	}
}

func TestParseManualJournalEntries_BothDebitAndCredit(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`[{"account_id":"a1","debit":10,"credit":10}]`, 2)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestParseManualJournalEntries_NegativeAmount(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`[{"account_id":"a1","debit":-1}]`, 2)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestParseManualJournalEntries_RequiresAccountID(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`[{"account_id":" ","debit":10}]`, 2)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestParseManualJournalEntries_RequiresDebitOrCredit(t *testing.T) {
	_, _, _, _, err := parseManualJournalEntries(`[{"account_id":"a1"}]`, 2)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestJournalLinesFromEntriesRejectsMalformedAmount(t *testing.T) {
	for _, raw := range []string{
		`[{"account_id":"a1","debit":10,"credit":"unknown"}]`,
		`[{"account_id":"a1","debit":"unknown","credit":10}]`,
	} {
		if _, err := journalLinesFromEntries(raw); err == nil {
			t.Errorf("accepted malformed journal amount in %s", raw)
		}
	}
	lines, err := journalLinesFromEntries(`[{"account_id":"a1","debit":10}]`)
	if err != nil || len(lines) != 1 || lines[0].Debit != 10 || lines[0].Credit != 0 {
		t.Fatalf("valid journal debit = %+v, err = %v", lines, err)
	}
}

func TestJournalContentChangedRejectsMalformedAccountingFields(t *testing.T) {
	old := map[string]any{"entries": `[{"account_id":"a1","debit":10,"credit":"unknown"}]`}
	changed := map[string]any{"entries": `[{"account_id":"a2","debit":10,"credit":"unknown"}]`}
	if !journalContentChanged(old, changed) {
		t.Fatal("two malformed line payloads were treated as unchanged")
	}
	old = map[string]any{"entries": `[{"account_id":"a1","debit":10}]`, "total_debit": "unknown"}
	changed = map[string]any{"entries": `[{"account_id":"a1","debit":10}]`, "total_debit": 0.0}
	if !journalContentChanged(old, changed) {
		t.Fatal("a malformed posted total was treated as zero")
	}
}
