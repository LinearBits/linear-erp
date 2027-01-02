package approval

import "strings"

// actionNames says what each till approval is about, for the people who read
// it in the approvals inbox and their notifications.
var actionNames = map[string]string{
	ActionVoidSale:             "Void sale",
	ActionOpenSession:          "Open session",
	ActionCloseSession:         "Close session with a cash difference",
	ActionForceCloseSession:    "Force close session",
	ActionReturnWindowOverride: "Late return",
	ActionProcessReturn:        "Refund",
	ActionResetGiftCardPIN:     "Gift card PIN reset",
	ActionResolveOfflineReturn: "Offline return",
	ActionDiscardOfflineSale:   "Discarding an offline sale",
	ActionCashRefund:           "Cash refund",
	ActionRefundDeposit:        "Deposit refund",
	ActionApplyDiscount:        "Discount",
	ActionPettyCash:            "Petty cash",
	ActionCashOut:              "Cash out",
	ActionTaxExemptOverride:    "Tax-exempt override",
}

// ActionName is an approval action as people read it ("Discount").
func ActionName(action string) string {
	action = strings.ToLower(strings.TrimSpace(action))
	if name := actionNames[action]; name != "" {
		return name
	}
	words := strings.TrimSpace(strings.ReplaceAll(action, "_", " "))
	if words == "" {
		return "Till request"
	}
	return strings.ToUpper(words[:1]) + words[1:]
}
