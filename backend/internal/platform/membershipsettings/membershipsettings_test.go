package membershipsettings

import (
	"context"
	"testing"
)

type rows []map[string]any

func (r rows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, 0, nil
}

func TestValidateRow(t *testing.T) {
	if err := ValidateRow(Category, KeyMoveUpByPoints, "true"); err != nil {
		t.Error(err)
	}
	for key, raw := range map[string]any{KeyMoveUpByPoints: `"yes"`, "auto_renew": "true"} {
		if ValidateRow(Category, key, raw) == nil {
			t.Errorf("%s=%v accepted", key, raw)
		}
	}
	if err := ValidateRow("sales", "auto_renew", "true"); err != nil {
		t.Errorf("another category's row: %v", err)
	}
}

func TestLoad(t *testing.T) {
	if got, err := Load(context.Background(), rows{}, "c1"); err != nil || got.MoveUpByPoints {
		t.Fatalf("a company that chose nothing = %+v, %v; want nobody moved", got, err)
	}
	got, err := Load(context.Background(), rows{{"setting_key": KeyMoveUpByPoints, "setting_value": "true"}}, "c1")
	if err != nil || !got.MoveUpByPoints {
		t.Fatalf("got %+v, %v", got, err)
	}
}
