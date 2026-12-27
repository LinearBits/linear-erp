package workflow

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A built-in template may leave a few values to the person who installs it: a
// limit, a number of days, who decides. Its texts and inputs hold them as
// [[key]], and each key is one TemplateSetting with a default that works. The
// gallery and every install that names no value get the default.
//
// A value reaches step expressions, so only a number within the setting's
// range or one of the approver roles is accepted, never free text.

const (
	settingAmount  = "amount"
	settingCount   = "count"
	settingPercent = "percent"
	settingDays    = "days"
	settingHour    = "hour"
	settingRole    = "role"

	// delayInput is the one input that takes a number of days as milliseconds.
	delayInput = "delayMs"
)

var settingToken = regexp.MustCompile(`\[\[([a-z_]+)\]\]`)

func numberSetting(kind, key, label, help string, def, minimum, maximum float64) wftypes.TemplateSetting {
	return wftypes.TemplateSetting{Key: key, Label: label, Help: help, Kind: kind,
		Default: plainNumber(def), Min: minimum, Max: maximum}
}

func amountSetting(key, label, help string, def float64) wftypes.TemplateSetting {
	return numberSetting(settingAmount, key, label, help, def, 0, 1_000_000_000)
}

func countSetting(key, label, help string, def, maximum float64) wftypes.TemplateSetting {
	return numberSetting(settingCount, key, label, help, def, 1, maximum)
}

func percentSetting(key, label, help string, def float64) wftypes.TemplateSetting {
	return numberSetting(settingPercent, key, label, help, def, 0, 100)
}

// daysSetting is a wait or a length in whole days. A wait may last a year at
// most (nodes/builtin's delay limit).
func daysSetting(key, label, help string, def float64) wftypes.TemplateSetting {
	return numberSetting(settingDays, key, label, help, def, 1, 365)
}

// hourSetting is an hour of the day from earliest on: a flow that reports on
// its own day has nothing to say in the morning.
func hourSetting(key, label, help string, def, earliest float64) wftypes.TemplateSetting {
	return numberSetting(settingHour, key, label, help, def, earliest, 23)
}

func roleSetting(key, label, help, def string) wftypes.TemplateSetting {
	return wftypes.TemplateSetting{Key: key, Label: label, Help: help, Kind: settingRole, Default: def}
}

// with gives a template its settings.
func (s builtinTemplateSpec) with(settings ...wftypes.TemplateSetting) builtinTemplateSpec {
	s.Settings = settings
	return s
}

// settingValue is a checked value: a role, or a number of its kind.
type settingValue struct {
	kind   string
	number float64
	role   string
}

// templateSettingValues checks the values given for a template's settings and
// fills in the defaults of the others.
func templateSettingValues(settings []wftypes.TemplateSetting, given map[string]string) (map[string]settingValue, error) {
	for key := range given {
		if !slices.ContainsFunc(settings, func(s wftypes.TemplateSetting) bool { return s.Key == key }) {
			return nil, settingError(key, fmt.Sprintf("this template has no setting %q", key))
		}
	}
	values := make(map[string]settingValue, len(settings))
	for _, setting := range settings {
		raw := strings.TrimSpace(given[setting.Key])
		if raw == "" {
			raw = setting.Default
		}
		value, err := parseSetting(setting, raw)
		if err != nil {
			return nil, err
		}
		values[setting.Key] = value
	}
	return values, nil
}

func parseSetting(setting wftypes.TemplateSetting, raw string) (settingValue, error) {
	if setting.Kind == settingRole {
		if !slices.Contains(approvalchain.ApproverRoles, raw) {
			return settingValue{}, settingError(setting.Key, fmt.Sprintf("%s must be one of %s",
				setting.Label, strings.Join(approvalchain.ApproverRoles, ", ")))
		}
		return settingValue{kind: settingRole, role: raw}, nil
	}
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(number) || number < setting.Min || number > setting.Max {
		return settingValue{}, settingError(setting.Key, fmt.Sprintf("%s must be a number from %s to %s",
			setting.Label, readableNumber(setting.Min), readableNumber(setting.Max)))
	}
	fractional := setting.Kind == settingAmount || setting.Kind == settingPercent
	if !fractional && number != math.Trunc(number) {
		return settingValue{}, settingError(setting.Key, setting.Label+" must be a whole number")
	}
	return settingValue{kind: setting.Kind, number: number}, nil
}

func settingError(key, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": "settings." + key})
}

// withTemplateSettings returns the template with every [[key]] replaced: as
// people write it in the texts they read, as a plain value everywhere else.
func withTemplateSettings(tpl *wftypes.WorkflowTemplate, values map[string]settingValue, language string) *wftypes.WorkflowTemplate {
	if len(values) == 0 {
		return tpl
	}
	language = templateLanguage(language)
	readable := func(text string) string { return replaceSettings(text, values, readableSetting(language)) }
	out := *tpl
	out.Description = readable(tpl.Description)
	out.Nodes = make([]wftypes.Node, len(tpl.Nodes))
	for i, node := range tpl.Nodes {
		node.Name = readable(node.Name)
		inputs := slices.Clone(node.Inputs)
		for j := range inputs {
			if text, ok := inputs[j].Value.(string); ok && templateTextInputs[inputs[j].Name] {
				inputs[j].Value = readable(text)
				continue
			}
			inputs[j].Value = settingInput(inputs[j].Name, inputs[j].Value, values)
		}
		node.Inputs = inputs
		out.Nodes[i] = node
	}
	return &out
}

// settingInput fills in the settings of one input's value. An input that is a
// setting alone gets a number, not text.
func settingInput(name string, value any, values map[string]settingValue) any {
	switch v := value.(type) {
	case string:
		match := settingToken.FindStringSubmatch(v)
		if match == nil {
			return v
		}
		if setting, known := values[match[1]]; known && match[0] == v && setting.kind != settingRole {
			if name == delayInput {
				return int(setting.number) * dayMs
			}
			return setting.number
		}
		return replaceSettings(v, values, plainSetting)
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = settingInput(key, item, values)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = settingInput(name, item, values)
		}
		return out
	default:
		return value
	}
}

func replaceSettings(text string, values map[string]settingValue, write func(settingValue) string) string {
	return settingToken.ReplaceAllStringFunc(text, func(token string) string {
		value, known := values[token[2:len(token)-2]]
		if !known {
			return token
		}
		return write(value)
	})
}

func plainSetting(v settingValue) string {
	if v.kind == settingRole {
		return v.role
	}
	return plainNumber(v.number)
}

// readableSetting writes a value inside a sentence.
func readableSetting(language string) func(settingValue) string {
	return func(v settingValue) string {
		switch v.kind {
		case settingRole:
			return readableRole(v.role, language)
		case settingDays:
			return readableDays(int(v.number), language)
		case settingHour:
			return fmt.Sprintf("%02d:00", int(v.number))
		default:
			return readableNumber(v.number)
		}
	}
}

func readableDays(days int, language string) string {
	if language != "ar" {
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	switch {
	case days == 1:
		return "يوم واحد"
	case days == 2:
		return "يومين"
	case days%100 >= 3 && days%100 <= 10:
		return fmt.Sprintf("%d أيام", days)
	default:
		return fmt.Sprintf("%d يوماً", days)
	}
}

func readableRole(role, language string) string {
	names := map[string][2]string{
		approvalchain.RoleCompanyAdmin: {"a company admin", "أحد مديري الشركة"},
		approvalchain.RoleSupervisor:   {"a supervisor", "أحد المشرفين"},
	}
	name, known := names[role]
	if !known {
		name = [2]string{"a manager", "أحد المديرين"}
	}
	if language == "ar" {
		return name[1]
	}
	return name[0]
}

func plainNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// readableNumber groups the thousands: 1,250.5.
func readableNumber(n float64) string {
	whole, fraction, hasFraction := strings.Cut(plainNumber(n), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if hasFraction {
		return whole + "." + fraction
	}
	return whole
}

// settingTexts are the texts of a template that change with its settings, for
// the gallery to show what the typed values do before anything is created.
func settingTexts(raw wftypes.WorkflowTemplate) *wftypes.TemplateTexts {
	texts := wftypes.TemplateTexts{Steps: map[string]string{}, Roles: map[string]string{}}
	if settingToken.MatchString(raw.Description) {
		texts.Description = raw.Description
	}
	for _, node := range raw.Nodes {
		if settingToken.MatchString(node.Name) {
			texts.Steps[node.ID] = node.Name
		}
		if key := roleSettingOf(node); key != "" {
			texts.Roles[node.ID] = key
		}
	}
	if texts.Description == "" && len(texts.Steps) == 0 && len(texts.Roles) == 0 {
		return nil
	}
	return &texts
}

// roleSettingOf is the setting that picks who a step addresses, or empty.
func roleSettingOf(node wftypes.Node) string {
	for _, input := range node.Inputs {
		if input.Name != "role" && input.Name != "approverRole" {
			continue
		}
		value, _ := input.Value.(string)
		if token := settingToken.FindStringSubmatch(value); token != nil && token[0] == value {
			return token[1]
		}
	}
	return ""
}
