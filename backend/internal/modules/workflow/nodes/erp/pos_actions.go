package erp

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// pos-print-receipt emails a sale's receipt through the sales module's own
// receipt function. Email is its only delivery: no till prints at a
// workflow's request and the ERP cannot text a receipt.

// --- pos-print-receipt ---

type PrintReceiptNode struct{}

var printReceiptType = nodes.NodeType{
	ID: "pos-print-receipt", Name: "Email Receipt", Type: "pos-print-receipt",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Email a sale's receipt. The ERP numbers and records it like a receipt sent from the till.",
	Icon:        "mail", Tags: []string{"POS", "Action", "Receipt", "Email"},
	Inputs: []nodes.Parameter{
		{Name: "saleId", Type: "string", Description: "Target sale ID", Required: true},
		{Name: "recipient", Type: "string", Description: "Email address the receipt is sent to", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "saleId", Type: "string", Description: "Echo of the input saleId"},
		{Name: "recipient", Type: "string", Description: "Address the receipt was sent to"},
		{Name: "receiptType", Type: "string", Description: "original for the sale's first emailed receipt, copy for a later one"},
		{Name: "copyNumber", Type: "number", Description: "Number of the copy (0 for the original)"},
	},
}

func (PrintReceiptNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	saleID := nodes.CoerceString(nc.Inputs["saleId"])
	if saleID == "" {
		return nodes.NodeResult{Error: "saleId is required"}, nil
	}
	recipient := strings.TrimSpace(nodes.CoerceString(nc.Inputs["recipient"]))
	if recipient == "" {
		return nodes.NodeResult{Error: "recipient is required: the email address the receipt goes to"}, nil
	}
	env, _ := nc.Env.(nodes.Env)
	if env.Functions == nil {
		return nodes.NodeResult{Error: "ERP actions are not configured"}, nil
	}
	result, err := env.Functions.Call(nc.Ctx, fnEmailSaleReceipt, map[string]any{"sale_id": saleID, "to": recipient})
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	sent, _ := result.(map[string]any)
	return nodes.NodeResult{Outputs: map[string]any{
		"saleId":      saleID,
		"recipient":   nodes.CoerceString(sent["to"]),
		"receiptType": nodes.CoerceString(sent["receipt_type"]),
		"copyNumber":  nodes.CoerceFloat64(sent["copy_number"]),
	}}, nil
}

func init() {
	nodes.Register[PrintReceiptNode](printReceiptType)
}
