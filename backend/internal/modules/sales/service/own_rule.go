package service

import (
	"context"
	"log/slog"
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

// ruleWords is a reason a rule gives, as part of a sentence: some rules answer
// a code (over_limit), others a sentence with its own full stop.
func ruleWords(reason string) string {
	return strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(reason), "_", " "), ".")
}
