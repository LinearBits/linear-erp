package bundle

import (
	"encoding/json"
	"log/slog"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// PlatformDefaultGraph returns the embedded platform graph for a logic key when available.
func PlatformDefaultGraph(logicKey string) (*wftypes.WorkflowGraph, bool) {
	switch logicKey {
	case "pricing.resolve":
		return unmarshalDefaultGraph(logicKey, logicdefaults.PricingResolveGraph)
	case "promotions.apply":
		return unmarshalDefaultGraph(logicKey, logicdefaults.PromotionsApplyGraph)
	case "loyalty.calculate":
		return unmarshalDefaultGraph(logicKey, logicdefaults.LoyaltyCalculateGraph)
	case "approval.route":
		return unmarshalDefaultGraph(logicKey, logicdefaults.ApprovalRouteGraph)
	case "pos.session.close":
		return unmarshalDefaultGraph(logicKey, logicdefaults.POSSessionCloseGraph)
	default:
		if raw, ok := logicdefaults.ExtendedPlatformDefaultGraph(logicKey); ok {
			return unmarshalDefaultGraph(logicKey, raw)
		}
		return nil, false
	}
}

func unmarshalDefaultGraph(logicKey string, raw []byte) (*wftypes.WorkflowGraph, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var g wftypes.WorkflowGraph
	if err := json.Unmarshal(raw, &g); err != nil {
		logging.InfraEvent(
			logging.RootContext("workflow", "logic_bundle"),
			slog.LevelWarn,
			"workflow.logic.bundle.default_graph_unmarshal_failed",
			slog.String("logic_key", logicKey),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.logic.bundle.PlatformDefaultGraph"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return nil, false
	}
	return &g, true
}
