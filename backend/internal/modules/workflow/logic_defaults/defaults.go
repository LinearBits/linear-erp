package logicdefaults

import (
	_ "embed"
	"encoding/json"
)

//go:embed pricing_qty_breaks.jdm.json
var PricingQtyBreaksJDM []byte

//go:embed pricing_resolve.graph.json
var PricingResolveGraph []byte

//go:embed promotions_stack_policy.jdm.json
var PromotionsStackPolicyJDM []byte

//go:embed loyalty_calculate.jdm.json
var LoyaltyCalculateJDM []byte

//go:embed loyalty_calculate.graph.json
var LoyaltyCalculateGraph []byte

//go:embed loyalty_validate_redemption.jdm.json
var LoyaltyValidateRedemptionJDM []byte

//go:embed sales_credit_check.jdm.json
var SalesCreditCheckJDM []byte

//go:embed promotions_apply.jdm.json
var PromotionsApplyJDM []byte

//go:embed promotions_apply.graph.json
var PromotionsApplyGraph []byte

//go:embed pos_checkout_validate.jdm.json
var POSCheckoutValidateJDM []byte

//go:embed pos_return_policy.jdm.json
var POSReturnPolicyJDM []byte

//go:embed approval_route.jdm.json
var ApprovalRouteJDM []byte

//go:embed pos_session_open.jdm.json
var POSSessionOpenJDM []byte

//go:embed pos_session_close.jdm.json
var POSSessionCloseJDM []byte

//go:embed pos_overring_policy.jdm.json
var POSOverringPolicyJDM []byte

//go:embed sales_discount_approval.jdm.json
var SalesDiscountApprovalJDM []byte

//go:embed pos_session_close.graph.json
var POSSessionCloseGraph []byte

//go:embed approval_route.graph.json
var ApprovalRouteGraph []byte

// PlatformDefaultTableJDM returns embedded platform JDM for table-only logic keys.
func PlatformDefaultTableJDM(logicKey string) ([]byte, bool) {
	switch logicKey {
	case "pricing.resolve":
		return PricingQtyBreaksJDM, len(PricingQtyBreaksJDM) > 0
	case "promotions.stack_policy":
		return PromotionsStackPolicyJDM, len(PromotionsStackPolicyJDM) > 0
	case "loyalty.calculate":
		return LoyaltyCalculateJDM, len(LoyaltyCalculateJDM) > 0
	case "loyalty.validate_redemption":
		return LoyaltyValidateRedemptionJDM, len(LoyaltyValidateRedemptionJDM) > 0
	case "sales.credit_check":
		return SalesCreditCheckJDM, len(SalesCreditCheckJDM) > 0
	case "promotions.apply":
		return PromotionsApplyJDM, len(PromotionsApplyJDM) > 0
	case "pos.checkout.validate":
		return POSCheckoutValidateJDM, len(POSCheckoutValidateJDM) > 0
	case "pos.return.policy":
		return POSReturnPolicyJDM, len(POSReturnPolicyJDM) > 0
	case "approval.route":
		return ApprovalRouteJDM, len(ApprovalRouteJDM) > 0
	case "pos.session.open":
		return POSSessionOpenJDM, len(POSSessionOpenJDM) > 0
	case "pos.session.close":
		return POSSessionCloseJDM, len(POSSessionCloseJDM) > 0
	case "pos.overring.policy":
		return POSOverringPolicyJDM, len(POSOverringPolicyJDM) > 0
	case "sales.discount_approval":
		return SalesDiscountApprovalJDM, len(SalesDiscountApprovalJDM) > 0
	default:
		if jdm, ok := ExtendedPlatformDefaultTableJDM(logicKey); ok {
			return jdm, len(jdm) > 0
		}
		return nil, false
	}
}

// ApplyDefaultContent substitutes a platform starter JDM when the client sends an empty graph.
func ApplyDefaultContent(logicKey string, content []byte) []byte {
	if !isEmptyGraph(content) {
		return content
	}
	if jdm, ok := PlatformDefaultTableJDM(logicKey); ok {
		return jdm
	}
	return content
}

func isEmptyGraph(content []byte) bool {
	var graph struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(content, &graph); err != nil {
		return false
	}
	return len(graph.Nodes) == 0
}
