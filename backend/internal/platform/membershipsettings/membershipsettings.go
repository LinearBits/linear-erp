// Package membershipsettings is what a company chose about its memberships
// (Settings > Memberships): system_settings rows of the "memberships"
// category. Nothing moves by itself until the company switches it on.
package membershipsettings

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Category is the system_settings category of these settings.
const Category = "memberships"

// KeyMoveUpByPoints moves a member to the highest tier their points reach.
const KeyMoveUpByPoints = "move_up_by_points"

// Settings are one company's choices.
type Settings struct {
	MoveUpByPoints bool
}

// Lister reads system_settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's settings; a value never saved keeps its default.
func Load(ctx context.Context, crud Lister, companyID string) (Settings, error) {
	var out Settings
	rows, _, err := crud.List(ctx, "SystemSetting", map[string]any{
		"category": Category, "company_id": companyID, "__skip_total": true,
	}, 20, 0)
	if err != nil {
		return out, fmt.Errorf("read the membership settings: %w", err)
	}
	for _, row := range rows {
		key, value := strings.TrimSpace(conv.AsString(row["setting_key"])), workflowsettings.DecodeValue(row["setting_value"])
		if Validate(key, value) == nil && key == KeyMoveUpByPoints {
			out.MoveUpByPoints = value.(bool)
		}
	}
	return out, nil
}

// Validate checks one setting's decoded value. A key this package does not
// know is refused.
func Validate(key string, value any) error {
	if key != KeyMoveUpByPoints {
		return apperr.Validation(fmt.Sprintf("unknown memberships setting %q", key))
	}
	if _, ok := value.(bool); !ok {
		return apperr.Validation("moving members up by points is on or off")
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass untouched.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(category) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), workflowsettings.DecodeValue(raw))
}
