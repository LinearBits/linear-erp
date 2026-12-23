// Package collectionsettings is how a company chases late payers (Settings >
// Late payments): system_settings rows of the "collections" category. Validate
// refuses any other key and any value its reader cannot use. Readers use Load,
// which falls back to the default for a missing or unreadable value.
package collectionsettings

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
)

// Category is the system_settings category of these settings.
const Category = "collections"

// Setting keys.
const (
	// KeyAutomatic emails each reminder by itself on the day it is due.
	KeyAutomatic = "automatic_reminders"

	KeyReminderDays     = "reminder_days"
	KeySecondNoticeDays = "second_notice_days"
	KeyFinalNoticeDays  = "final_notice_days"
	KeyEscalateDays     = "escalate_days"

	// The company's own wording; empty uses the standard one.
	KeyReminderMessage     = "reminder_message"
	KeySecondNoticeMessage = "second_notice_message"
	KeyFinalNoticeMessage  = "final_notice_message"
)

// MaxMessage is the longest wording, in characters.
const MaxMessage = 4000

// Settings are a company's rules for chasing late payers.
type Settings struct {
	Automatic bool
	Policy    collections.Policy
	// Messages holds the company's own wording by stage.
	Messages map[string]string
}

var (
	dayKeys     = []string{KeyReminderDays, KeySecondNoticeDays, KeyFinalNoticeDays, KeyEscalateDays}
	messageKeys = map[string]string{
		KeyReminderMessage:     collections.StageReminder,
		KeySecondNoticeMessage: collections.StageSecondNotice,
		KeyFinalNoticeMessage:  collections.StageFinalNotice,
	}
)

// Defaults are the settings of a company that never saved any: nothing is sent
// by itself.
func Defaults() Settings {
	return Settings{Policy: collections.DefaultPolicy(), Messages: map[string]string{}}
}

// Load reads the company's settings. Days that do not follow one another are
// not used: the standard ones are.
func Load(ctx context.Context, crud taxsettings.Lister, companyID string) (Settings, error) {
	out := Defaults()
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || crud == nil {
		return out, nil
	}
	rows, _, err := crud.List(ctx, "SystemSetting", map[string]any{"category": Category, "company_id": companyID, "__skip_total": true}, 100, 0)
	if err != nil {
		return out, err
	}
	saved := map[string]any{}
	for _, row := range rows {
		key, value := strings.TrimSpace(conv.AsString(row["setting_key"])), taxsettings.DecodeValue(row["setting_value"])
		if Validate(key, value) != nil {
			continue
		}
		saved[key] = value
		if stage, ok := messageKeys[key]; ok {
			if text := strings.TrimSpace(conv.AsString(value)); text != "" {
				out.Messages[stage] = text
			}
		}
	}
	out.Automatic = conv.ToBool(saved[KeyAutomatic])
	if policy := policyOf(saved); policy.Valid() {
		out.Policy = policy
	}
	return out, nil
}

func policyOf(values map[string]any) collections.Policy {
	p := collections.DefaultPolicy()
	for key, days := range map[string]*int{
		KeyReminderDays: &p.ReminderDays, KeySecondNoticeDays: &p.SecondNoticeDays,
		KeyFinalNoticeDays: &p.FinalNoticeDays, KeyEscalateDays: &p.EscalateDays,
	} {
		if v, ok := values[key]; ok {
			*days = int(conv.ToFloat64(v))
		}
	}
	return p
}

// Validate refuses an unknown setting or a value its reader cannot use.
func Validate(key string, value any) error {
	if _, ok := messageKeys[key]; ok {
		text, isText := value.(string)
		if !isText || utf8.RuneCountInString(text) > MaxMessage {
			return apperr.Validation(fmt.Sprintf("a reminder's wording must be text of at most %d characters", MaxMessage))
		}
		return nil
	}
	switch key {
	case KeyAutomatic:
		switch value {
		case true, false, "true", "false":
			return nil
		}
		return apperr.Validation("automatic reminders must be true or false")
	case KeyReminderDays, KeySecondNoticeDays, KeyFinalNoticeDays, KeyEscalateDays:
		days := conv.ToFloat64(value)
		if days != math.Trunc(days) || days < 1 || days > 365 {
			return apperr.Validation("a reminder starts from 1 to 365 whole days past due")
		}
		return nil
	}
	return apperr.Validation(fmt.Sprintf("%q is not a late payment setting", key))
}

// ValidateRow validates a system_settings write: rows of other categories pass.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(strings.ToLower(category)) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), taxsettings.DecodeValue(raw))
}

// ValidateDays refuses days that do not follow one another. saved are the
// company's settings with the ones being written laid over them.
func ValidateDays(saved map[string]any) error {
	values := map[string]any{}
	for _, key := range dayKeys {
		if v, ok := saved[key]; ok {
			values[key] = taxsettings.DecodeValue(v)
		}
	}
	if !policyOf(values).Valid() {
		return apperr.Validation("each reminder must start later than the one before it")
	}
	return nil
}
