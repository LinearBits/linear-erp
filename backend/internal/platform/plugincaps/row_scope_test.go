package plugincaps

import (
	"errors"
	"reflect"
	"testing"
)

func TestRowScopeSQLPredicates(t *testing.T) {
	cases := []struct {
		name     string
		scope    RowScope
		next     int
		wantSQL  string
		wantArgs []any
		wantErr  bool
	}{
		{"company-wide", nil, 6, "", nil, false},
		{"own records", RowScope{"created_by": "u1"}, 6, " AND s.created_by::text = $6", []any{"u1"}, false},
		{"sorted columns", RowScope{"customer_id": "c9", "created_by": "u1"}, 4,
			" AND s.created_by::text = $4 AND s.customer_id::text = $5", []any{"u1", "c9"}, false},
		{"injection", RowScope{"created_by = created_by OR 1": "x"}, 6, "", nil, true},
		{"uppercase", RowScope{"CreatedBy": "x"}, 6, "", nil, true},
		{"leading digit", RowScope{"1bad": "x"}, 6, "", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := tc.scope.SQLPredicates("s", tc.next)
			if tc.wantErr {
				if !errors.Is(err, ErrUnsupportedRowScope) || !errors.Is(tc.scope.Validate(), ErrUnsupportedRowScope) {
					t.Fatalf("err = %v, want ErrUnsupportedRowScope", err)
				}
				return
			}
			if err != nil || sql != tc.wantSQL || !reflect.DeepEqual(args, tc.wantArgs) || tc.scope.Validate() != nil {
				t.Fatalf("sql=%q args=%v err=%v; want %q %v", sql, args, err, tc.wantSQL, tc.wantArgs)
			}
		})
	}
}
