package pagination

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type pageCtxKey struct{}

type pageRequest struct {
	Size   int32
	Offset int32
}

// WithResolved stores an explicit page on ctx. page and size use ResolveWithMax
// with a 1000-row ceiling, matching the old hard list caps.
func WithResolved(ctx context.Context, page, size int) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	res := ResolveWithMax(page, size, 1000)
	return context.WithValue(ctx, pageCtxKey{}, pageRequest{Size: res.Size, Offset: res.Offset})
}

// WithQuery applies page/limit/size query params when any of them is set.
// A request that omits them leaves the list unpaged so callers still receive
// every row (read in batches).
func WithQuery(ctx context.Context, q url.Values) context.Context {
	if q == nil {
		return ctx
	}
	if q.Get("page") == "" && q.Get("limit") == "" && q.Get("size") == "" {
		return ctx
	}
	page, _ := strconv.Atoi(q.Get("page"))
	sizeRaw := q.Get("limit")
	if sizeRaw == "" {
		sizeRaw = q.Get("size")
	}
	size, _ := strconv.Atoi(sizeRaw)
	return WithResolved(ctx, page, size)
}

// Requested reports an explicit page stored by WithResolved or WithQuery.
func Requested(ctx context.Context) (size, offset int32, ok bool) {
	if ctx == nil {
		return 0, 0, false
	}
	p, ok := ctx.Value(pageCtxKey{}).(pageRequest)
	if !ok || p.Size <= 0 {
		return 0, 0, false
	}
	return p.Size, p.Offset, true
}

// Unpaged clears any explicit page stored by WithResolved or WithQuery so
// SelectPage reads every row up to MaxUnpagedRows while preserving deadlines,
// tracing, and tenant scope on ctx.
func Unpaged(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	if _, _, ok := Requested(ctx); !ok {
		return ctx
	}
	return context.WithValue(ctx, pageCtxKey{}, pageRequest{})
}

// AppendLimitOffset adds bound LIMIT/OFFSET placeholders after args.
func AppendLimitOffset(query string, args []any, limit, offset int32) (string, []any) {
	if limit <= 0 {
		limit = int32(InternalScanBatch)
	}
	if offset < 0 {
		offset = 0
	}
	n := len(args) + 1
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", n, n+1)
	return query, append(args, limit, offset)
}

// MaxUnpagedRows is the most rows SelectPage returns to a caller that asked for
// no page.
const MaxUnpagedRows = 10000

// ErrUnpagedListTooLong is returned by SelectPage when a list requested without
// a page holds more than MaxUnpagedRows rows. It answers 400: the caller can
// ask for pages.
var ErrUnpagedListTooLong error = apperr.BadRequest("this list is too long to return at once; request it in pages (page and size)")

// SelectPage returns one page when ctx carries WithResolved, and otherwise
// every row, read in batches (so no fixed LIMIT drops rows). The whole list is
// bounded all the same: past MaxUnpagedRows it fails with
// ErrUnpagedListTooLong instead of reading a table of any size into memory or
// answering with a silently shortened list.
func SelectPage[T any](ctx context.Context, list func(limit, offset int32) ([]T, error)) ([]T, error) {
	if size, offset, ok := Requested(ctx); ok {
		return list(size, offset)
	}
	rows, err := ScanCapped(MaxUnpagedRows+1, list)
	if err != nil {
		return rows, err
	}
	if len(rows) > MaxUnpagedRows {
		return nil, ErrUnpagedListTooLong
	}
	return rows, nil
}

// Slice returns items[offset:offset+size], clamped to the slice bounds.
func Slice[T any](items []T, offset, size int) []T {
	if size <= 0 || offset >= len(items) {
		return []T{}
	}
	if offset < 0 {
		offset = 0
	}
	end := offset + size
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}
