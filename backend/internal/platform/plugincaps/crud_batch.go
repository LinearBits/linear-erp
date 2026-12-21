package plugincaps

import (
	"context"
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// EntityRead is one read of ReadEach: a Get when ID is set, a Sum when Sum
// names a column, a ListForUpdate when Lock is set, else a ListData.
type EntityRead struct {
	Entity  string
	ID      string
	Filters map[string]any
	Limit   int32
	Lock    bool
	Sum     string
}

// EntityReadResult is what an EntityRead found: its rows (none when a Get finds
// nothing), or its total.
type EntityReadResult struct {
	Rows []map[string]any
	Sum  float64
}

// Row is the row a Get found, or nil.
func (r EntityReadResult) Row() map[string]any {
	if len(r.Rows) == 0 {
		return nil
	}
	return r.Rows[0]
}

// EntityWrite is one write of WriteEach: an Update of row ID, or a Create when
// ID is empty. The writer may change Payload, as Create and Update may.
type EntityWrite struct {
	Entity  string
	ID      string
	Payload map[string]any
}

// EntityBatcher is a CRUDPort that can send several reads or writes in one
// round trip. The statements are the ones the single calls send, in the order
// given, so rows are locked in that order too.
type EntityBatcher interface {
	ReadEach(ctx context.Context, reads []EntityRead) ([]EntityReadResult, error)
	WriteEach(ctx context.Context, writes []EntityWrite) (failed int, err error)
}

type entityReader interface {
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
	ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error)
	ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Sum(ctx context.Context, entity string, column string, filters map[string]any) (float64, error)
}

type entityWriter interface {
	Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
}

// ReadEach runs reads in order, in one round trip where port can. A list
// needs filters, so a blank id never becomes a read of the whole table.
func ReadEach(ctx context.Context, port entityReader, reads []EntityRead) ([]EntityReadResult, error) {
	for _, read := range reads {
		if read.ID == "" && read.Sum == "" && len(read.Filters) == 0 {
			return nil, fmt.Errorf("read of %s names no row and has no filters", read.Entity)
		}
	}
	if batcher, ok := port.(EntityBatcher); ok {
		return batcher.ReadEach(ctx, reads)
	}
	return ReadOneByOne(ctx, port, reads)
}

// EntityRef names a row. Ids are unique within an entity, not across them.
type EntityRef struct {
	Entity string
	ID     string
}

// GetEach reads the rows refs name, each once and in order, in one round trip
// where port can. A blank id and a row that is not there are left out.
func GetEach(ctx context.Context, port entityReader, refs []EntityRef) (map[EntityRef]map[string]any, error) {
	reads := make([]EntityRead, 0, len(refs))
	seen := make(map[EntityRef]struct{}, len(refs))
	for _, ref := range refs {
		if _, again := seen[ref]; again || ref.ID == "" {
			continue
		}
		seen[ref] = struct{}{}
		reads = append(reads, EntityRead{Entity: ref.Entity, ID: ref.ID})
	}
	found, err := ReadEach(ctx, port, reads)
	if err != nil {
		return nil, err
	}
	rows := make(map[EntityRef]map[string]any, len(reads))
	for i, read := range reads {
		if row := found[i].Row(); row != nil {
			rows[EntityRef{read.Entity, read.ID}] = row
		}
	}
	return rows, nil
}

// WriteEach runs writes in order, in one round trip where port can. On an error
// it returns the index of the write that failed; the caller's transaction must
// roll back, since the writes before it were made.
func WriteEach(ctx context.Context, port entityWriter, writes []EntityWrite) (failed int, err error) {
	if batcher, ok := port.(EntityBatcher); ok {
		return batcher.WriteEach(ctx, writes)
	}
	return WriteOneByOne(ctx, port, writes)
}

// ReadOneByOne is ReadEach with a call for each read.
func ReadOneByOne(ctx context.Context, port entityReader, reads []EntityRead) ([]EntityReadResult, error) {
	out := make([]EntityReadResult, len(reads))
	for i, read := range reads {
		var err error
		switch {
		case read.ID != "":
			var row map[string]any
			row, err = port.Get(ctx, read.Entity, read.ID)
			if apperr.IsNotFound(err) {
				row, err = nil, nil
			}
			if row != nil {
				out[i].Rows = []map[string]any{row}
			}
		case read.Sum != "":
			out[i].Sum, err = port.Sum(ctx, read.Entity, read.Sum, read.Filters)
		case read.Lock:
			out[i].Rows, _, err = port.ListForUpdate(ctx, read.Entity, read.Filters, read.Limit, 0)
		default:
			out[i].Rows, err = port.ListData(ctx, read.Entity, read.Filters, read.Limit, 0)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// WriteOneByOne is WriteEach with a call for each write.
func WriteOneByOne(ctx context.Context, port entityWriter, writes []EntityWrite) (failed int, err error) {
	for i, write := range writes {
		if write.ID == "" {
			_, err = port.Create(ctx, write.Entity, write.Payload)
		} else {
			_, err = port.Update(ctx, write.Entity, write.ID, write.Payload)
		}
		if err != nil {
			return i, err
		}
	}
	return len(writes), nil
}
