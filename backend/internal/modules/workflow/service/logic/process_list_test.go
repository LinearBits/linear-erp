package logic

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// seedListedRuns stores n runs created one second apart; run-1 is the oldest.
func seedListedRuns(repo *processRepoFake, n int) {
	base := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= n; i++ {
		status := logicProcessStatusWaiting
		if i%2 == 0 {
			status = logicProcessStatusCompleted
		}
		repo.runs[fmt.Sprintf("run-%d", i)] = &ProcessRunRecord{
			ID: fmt.Sprintf("run-%d", i), LogicKey: "proc", Status: status, StartedBy: "user-7",
			NodeOutputs: map[string]map[string]any{},
			CreatedAt:   base.Add(time.Duration(i) * time.Second), UpdatedAt: base,
		}
	}
}

func runIDs(page *ProcessRunPage) []string {
	ids := make([]string, len(page.Runs))
	for i, run := range page.Runs {
		ids[i] = run.ID
	}
	return ids
}

func TestListLogicProcessRuns_PagesNewestFirst(t *testing.T) {
	repo := newProcessRepoFake()
	seedListedRuns(repo, 5)
	svc := processService(repo, wftypes.WorkflowGraph{}, false)

	var seen []string
	cursor := ""
	for pageNo := 1; ; pageNo++ {
		page, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{LogicKey: "proc", Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatalf("page %d: %v", pageNo, err)
		}
		if len(page.Runs) > 2 {
			t.Fatalf("page %d has %d runs, limit is 2", pageNo, len(page.Runs))
		}
		seen = append(seen, runIDs(page)...)
		if page.NextCursor == "" {
			break
		}
		if pageNo == 5 {
			t.Fatal("cursor never ended")
		}
		cursor = page.NextCursor
	}
	if want := []string{"run-5", "run-4", "run-3", "run-2", "run-1"}; !reflect.DeepEqual(seen, want) {
		t.Fatalf("paged runs = %v, want %v", seen, want)
	}
}

// Runs created in the same instant are ordered and paged by id, so none is
// repeated or lost at a page boundary.
func TestListLogicProcessRuns_CursorBreaksTiesByID(t *testing.T) {
	repo := newProcessRepoFake()
	at := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	for _, id := range []string{"a", "b", "c"} {
		repo.runs[id] = &ProcessRunRecord{ID: id, LogicKey: "proc", Status: logicProcessStatusWaiting, CreatedAt: at, UpdatedAt: at}
	}
	svc := processService(repo, wftypes.WorkflowGraph{}, false)

	first, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{Limit: 2, Cursor: first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if got := append(runIDs(first), runIDs(second)...); !reflect.DeepEqual(got, []string{"c", "b", "a"}) || second.NextCursor != "" {
		t.Fatalf("pages = %v (next cursor %q), want c b a and no further page", got, second.NextCursor)
	}
}

// GET …/runs?limit=10000000 used to load every run of the company.
func TestListLogicProcessRuns_BoundsThePageSize(t *testing.T) {
	for _, tc := range []struct {
		requested, want int
	}{
		{requested: 10_000_000, want: ProcessRunListMaxLimit},
		{requested: 0, want: ProcessRunListDefaultLimit},
		{requested: -5, want: ProcessRunListDefaultLimit},
		{requested: 25, want: 25},
	} {
		repo := newProcessRepoFake()
		svc := processService(repo, wftypes.WorkflowGraph{}, false)
		if _, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{Limit: tc.requested}); err != nil {
			t.Fatalf("limit %d: %v", tc.requested, err)
		}
		// The store is asked for one row beyond the page to detect a next page.
		if got := repo.listFilters[0].Limit; got != tc.want+1 {
			t.Fatalf("limit %d: store was asked for %d rows, want %d", tc.requested, got, tc.want+1)
		}
	}
}

func TestListLogicProcessRuns_FiltersAndRejectsBadQueries(t *testing.T) {
	repo := newProcessRepoFake()
	seedListedRuns(repo, 4)
	svc := processService(repo, wftypes.WorkflowGraph{}, false)

	waiting, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{Status: logicProcessStatusWaiting})
	if err != nil {
		t.Fatal(err)
	}
	if got := runIDs(waiting); !reflect.DeepEqual(got, []string{"run-3", "run-1"}) {
		t.Fatalf("waiting runs = %v", got)
	}
	if waiting.Runs[0].StartedBy != "user-7" {
		t.Fatalf("list row has no startedBy: %+v", waiting.Runs[0])
	}
	other, err := svc.ListLogicProcessRuns(context.Background(), ProcessRunListQuery{LogicKey: "other"})
	if err != nil || other.Runs == nil || len(other.Runs) != 0 {
		t.Fatalf("empty list must be an empty array, got runs=%v err=%v", other.Runs, err)
	}

	for name, query := range map[string]ProcessRunListQuery{
		"unknown status":   {Status: "done"},
		"malformed cursor": {Cursor: "not a cursor"},
		"cursor without a run id": {
			Cursor: "MjAyNi0xMC0wMVQwOTowMDowMFo", // base64url("2026-10-01T09:00:00Z")
		},
	} {
		if _, err := svc.ListLogicProcessRuns(context.Background(), query); !apperr.IsBadRequest(err) {
			t.Fatalf("%s: err=%v, want a bad request", name, err)
		}
	}
}

func TestProcessRunCursorRoundTrip(t *testing.T) {
	pos := wftypes.ProcessRunPosition{CreatedAt: time.Date(2026, 10, 1, 9, 0, 0, 123456000, time.UTC), ID: "0b9d1c1e-5a0f-4c58-9d0a-0c1f6c2f8a11"}
	got, err := decodeProcessRunCursor(encodeProcessRunCursor(pos))
	if err != nil {
		t.Fatal(err)
	}
	if !got.CreatedAt.Equal(pos.CreatedAt) || got.ID != pos.ID {
		t.Fatalf("cursor round trip = %+v, want %+v", got, pos)
	}
	if first, err := decodeProcessRunCursor(""); err != nil || first != nil {
		t.Fatalf("empty cursor = %+v, %v; want the first page", first, err)
	}
}
