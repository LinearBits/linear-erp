package commands

import (
	"context"
	"encoding/json"

	"github.com/shopspring/decimal"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// The sales checkout commands carry the function's JSON payload through to the
// sales module (plugincaps.SalesCheckoutPort), which decodes it into its own
// request type. The few fields decoded here only drive Validate.

// ProcessSaleTransactionCmd wraps the processSaleTransaction function. The
// sale's tenant and company come from the caller's scope (the sales module
// resolves them), not from the payload.
type ProcessSaleTransactionCmd struct {
	Items   []json.RawMessage `json:"items"`
	Payload json.RawMessage   `json:"-"`
}

func (ProcessSaleTransactionCmd) Name() string { return "processSaleTransaction" }

func (c ProcessSaleTransactionCmd) Validate(_ context.Context) error {
	if len(c.Items) == 0 {
		return apperr.Validation("items are required")
	}
	return nil
}

// ProcessSaleTransactionFromJSON builds a command from a raw function payload.
func ProcessSaleTransactionFromJSON(payload json.RawMessage) (ProcessSaleTransactionCmd, error) {
	var cmd ProcessSaleTransactionCmd
	err := decodeCheckoutPayload(payload, &cmd)
	cmd.Payload = payload
	return cmd, err
}

// ProcessVoidTransactionCmd wraps the processVoidTransaction function.
type ProcessVoidTransactionCmd struct {
	SaleID  string          `json:"sale_id"`
	Payload json.RawMessage `json:"-"`
}

func (ProcessVoidTransactionCmd) Name() string { return "processVoidTransaction" }

func (c ProcessVoidTransactionCmd) Validate(_ context.Context) error {
	if c.SaleID == "" {
		return apperr.Validation("sale_id is required")
	}
	return nil
}

// ProcessVoidTransactionFromJSON builds a command from a raw function payload.
func ProcessVoidTransactionFromJSON(payload json.RawMessage) (ProcessVoidTransactionCmd, error) {
	var cmd ProcessVoidTransactionCmd
	err := decodeCheckoutPayload(payload, &cmd)
	cmd.Payload = payload
	return cmd, err
}

// SettleCustomerDueCmd wraps the settleCustomerDue function.
type SettleCustomerDueCmd struct {
	CustomerID string          `json:"customer_id"`
	Amount     decimal.Decimal `json:"amount"`
	Payload    json.RawMessage `json:"-"`
}

func (SettleCustomerDueCmd) Name() string { return "settleCustomerDue" }

func (c SettleCustomerDueCmd) Validate(_ context.Context) error {
	if c.CustomerID == "" {
		return apperr.Validation("customer_id is required")
	}
	if !c.Amount.IsPositive() {
		return apperr.Validation("amount must be positive")
	}
	return nil
}

// SettleCustomerDueFromJSON builds a command from a raw function payload.
func SettleCustomerDueFromJSON(payload json.RawMessage) (SettleCustomerDueCmd, error) {
	var cmd SettleCustomerDueCmd
	err := decodeCheckoutPayload(payload, &cmd)
	cmd.Payload = payload
	return cmd, err
}

func decodeCheckoutPayload(payload json.RawMessage, into any) error {
	if len(payload) == 0 {
		return apperr.BadRequest("invalid payload: empty body")
	}
	if err := json.Unmarshal(payload, into); err != nil {
		return apperr.BadRequest("invalid payload: " + err.Error())
	}
	return nil
}
