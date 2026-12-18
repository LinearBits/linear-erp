package pagination

import (
	"context"
	"net/url"
	"testing"
)

func TestSelectPageExplicitStopsAtOnePage(t *testing.T) {
	ctx := WithResolved(context.Background(), 1, 2)
	calls := 0
	got, err := SelectPage(ctx, func(limit, offset int32) ([]int, error) {
		calls++
		if limit != 2 || offset != 0 {
			t.Fatalf("limit=%d offset=%d", limit, offset)
		}
		return []int{1, 2, 3}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(got) != 3 {
		t.Fatalf("calls=%d got=%v", calls, got)
	}
}

func TestSelectPageUnpagedWalksUntilShort(t *testing.T) {
	calls := 0
	got, err := SelectPage(context.Background(), func(limit, offset int32) ([]int, error) {
		calls++
		if calls == 1 {
			out := make([]int, limit)
			return out, nil
		}
		if offset != int32(InternalScanBatch) {
			t.Fatalf("offset=%d", offset)
		}
		return []int{7}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(got) != InternalScanBatch+1 || got[len(got)-1] != 7 {
		t.Fatalf("calls=%d len=%d", calls, len(got))
	}
}

func TestWithQueryOmitsUnset(t *testing.T) {
	ctx := WithQuery(context.Background(), url.Values{})
	if _, _, ok := Requested(ctx); ok {
		t.Fatal("empty query should stay unpaged")
	}
	ctx = WithQuery(context.Background(), url.Values{"limit": {"25"}})
	size, offset, ok := Requested(ctx)
	if !ok || size != 25 || offset != 0 {
		t.Fatalf("size=%d offset=%d ok=%v", size, offset, ok)
	}
}

func TestSlice(t *testing.T) {
	got := Slice([]int{1, 2, 3, 4}, 1, 2)
	if len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("%v", got)
	}
	if len(Slice([]int{1}, 5, 1)) != 0 {
		t.Fatal("expected empty slice past the end")
	}
}

func TestUnpagedClearsExplicitPage(t *testing.T) {
	paged := WithResolved(context.Background(), 2, 5)
	if _, _, ok := Requested(paged); !ok {
		t.Fatal("expected explicit page on paged context")
	}
	unpaged := Unpaged(paged)
	if _, _, ok := Requested(unpaged); ok {
		t.Fatal("expected Unpaged to strip explicit page request")
	}
	calls := 0
	got, err := SelectPage(unpaged, func(limit, offset int32) ([]int, error) {
		calls++
		if calls == 1 {
			return make([]int, limit), nil
		}
		return []int{99}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(got) != InternalScanBatch+1 {
		t.Fatalf("expected unpaged multi-batch scan, got calls=%d len=%d", calls, len(got))
	}
}
