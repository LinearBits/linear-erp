package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Service defines the POS-module contract for session lifecycle management,
// cashier restriction enforcement, and register cash adjustments.
type Service interface {
	crud.Service
	Registers() crud.Service
	TerminalConfigs() crud.Service
	CashMovements() crud.Service
	EndOfDaySnapshots() crud.Service
	CashierLedgers() crud.Service
	CashTransactionReasons() crud.Service
	ModifierGroups() crud.Service
	ModifierOptions() crud.Service
	KitchenTickets() crud.Service
	KitchenTicketItems() crud.Service

	SalesPolicy() plugincaps.SalesPolicyPort

	GetPosInitData(ctx context.Context, req types.GetPosInitRequest) (*types.PosInitResponse, error)
	GetProductVariants(ctx context.Context, req types.GetProductVariantsRequest) (*types.ProductVariantsResponse, error)
	ResolvePosRegisterContext(ctx context.Context, req types.ResolveRegisterRequest) (*types.ResolveRegisterResponse, error)
	GetPosUsers(ctx context.Context, req types.GetPosUsersRequest) (*types.PosUsersResponse, error)
	OpenSession(ctx context.Context, req types.OpenSessionRequest) (*types.OpenSessionResponse, error)
	AdjustRegisterCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (*types.AdjustCashResponse, error)
	RecordDrawerCash(ctx context.Context, req RecordDrawerCashRequest) (*types.AdjustCashResponse, error)
	GetSessions(ctx context.Context, req types.GetSessionsRequest) (*types.GetSessionsResponse, error)
	RecordPosProductClick(ctx context.Context, req types.RecordPosProductClickRequest) (*types.RecordActivityResponse, error)

	IncrementSessionTotals(ctx context.Context, tenantID, companyID, sessionID string, total float64, count int, cashDelta, cardDelta, mobileDelta float64) error
	AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error)
	AdjustSessionTotalsForVoid(ctx context.Context, tenantID, companyID, sessionID string, saleTotal, cashDelta, cardDelta, mobileDelta float64) error
	AddSessionRefund(ctx context.Context, tenantID, companyID, sessionID string, amount float64) error
	IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error

	CloseSession(ctx context.Context, sessionID string, data map[string]any) (any, error)
	ForceCloseSessionFromPayload(ctx context.Context, sessionID string, payload map[string]any) (any, error)
	HeartbeatSessionFromPayload(ctx context.Context, sessionID string) (any, error)
	ListOpenSessionsFromPayload(ctx context.Context, payload map[string]any) (any, error)
	GetSessionFromPayload(ctx context.Context, sessionID string) (any, error)
	GetSessionSummaryFromPayload(ctx context.Context, sessionID string) (any, error)
	UpdateSessionFromPayload(ctx context.Context, sessionID string, payload map[string]any) (any, error)
	GetRegisterFromPayload(ctx context.Context, payload map[string]any) (any, error)
}
