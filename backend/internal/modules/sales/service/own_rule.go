package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// ownRule reports whether a rule the company or the workspace wrote runs under
// key. The platform's tables are examples nobody here chose, so a rule that
// would hold back what the module lets through is asked only when this is true.
// A rule that cannot be read decides nothing.
func ownRule(ctx context.Context, key string) bool {
	own, err := runner.Own(ctx, key)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.rule.read_failed",
			slog.String("logic_key", key), logging.ErrorAttr(err))
	}
	return err == nil && own
}

// ownRuleNames reports whether such a rule says one of the texts. Naming a
// value is how a company asks to decide on something its rule was not asked
// about before.
func ownRuleNames(ctx context.Context, key string, texts ...string) bool {
	said, err := runner.OwnTexts(ctx, key)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.rule.read_failed",
			slog.String("logic_key", key), logging.ErrorAttr(err))
	}
	return slices.ContainsFunc(texts, func(text string) bool { return slices.Contains(said, text) })
}

// ruleWords is a reason a rule gives, as part of a sentence: some rules answer
// a code (over_limit), others a sentence with its own full stop.
func ruleWords(reason string) string {
	return strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(reason), "_", " "), ".")
}
