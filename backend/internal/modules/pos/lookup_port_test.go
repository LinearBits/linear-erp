package pos

import (
	"context"
	"testing"
	"time"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	postypes "github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubPOSLookupService struct {
	crud.Service
}

func (s *stubPOSLookupService) Registers() crud.Service              { return s }
func (s *stubPOSLookupService) TerminalConfigs() crud.Service        { return s }
func (s *stubPOSLookupService) CashMovements() crud.Service          { return s }
func (s *stubPOSLookupService) EndOfDaySnapshots() crud.Service      { return s }
func (s *stubPOSLookupService) CashierLedgers() crud.Service         { return s }
func (s *stubPOSLookupService) CashTransactionReasons() crud.Service { return s }
func (s *stubPOSLookupService) ModifierGroups() crud.Service         { return s }
func (s *stubPOSLookupService) ModifierOptions() crud.Service        { return s }
func (s *stubPOSLookupService) KitchenTickets() crud.Service         { return s }
func (s *stubPOSLookupService) KitchenTicketItems() crud.Service     { return s }
func (s *stubPOSLookupService) SalesPolicy() plugincaps.SalesPolicyPort {
	return nil
}

func (s *stubPOSLookupService) IncrementSessionTotals(_ context.Context, _, _, _ string, _ float64, _ int, _, _, _ float64) error {
	return nil
}
func (s *stubPOSLookupService) AuthorizeSaleSession(context.Context, string, *time.Time) (plugincaps.SaleSession, error) {
	return plugincaps.SaleSession{}, nil
}
func (s *stubPOSLookupService) AdjustSessionTotalsForVoid(context.Context, string, string, string, float64, float64, float64, float64) error {
	return nil
}

func (s *stubPOSLookupService) AddSessionRefund(context.Context, string, string, string, float64) error {
	return nil
}

func (s *stubPOSLookupService) IncrementRegisterBalance(context.Context, string, string, string, float64) error {
	return nil
}

func (s *stubPOSLookupService) GetPosInitData(context.Context, postypes.GetPosInitRequest) (*postypes.PosInitResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetProductVariants(context.Context, postypes.GetProductVariantsRequest) (*postypes.ProductVariantsResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) ResolvePosRegisterContext(context.Context, postypes.ResolveRegisterRequest) (*postypes.ResolveRegisterResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetPosUsers(context.Context, postypes.GetPosUsersRequest) (*postypes.PosUsersResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) OpenSession(context.Context, postypes.OpenSessionRequest) (*postypes.OpenSessionResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) RecordDrawerCash(context.Context, posservice.RecordDrawerCashRequest) (*postypes.AdjustCashResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) AdjustRegisterCash(context.Context, plugincaps.AdjustRegisterCashOpsRequest) (*postypes.AdjustCashResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetSessions(context.Context, postypes.GetSessionsRequest) (*postypes.GetSessionsResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) RecordPosProductClick(context.Context, postypes.RecordPosProductClickRequest) (*postypes.RecordActivityResponse, error) {
	return nil, nil
}
func (s *stubPOSLookupService) CloseSession(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) ForceCloseSessionFromPayload(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) HeartbeatSessionFromPayload(context.Context, string) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) ListOpenSessionsFromPayload(context.Context, map[string]any) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetSessionFromPayload(context.Context, string) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetSessionSummaryFromPayload(context.Context, string) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) UpdateSessionFromPayload(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (s *stubPOSLookupService) GetRegisterFromPayload(context.Context, map[string]any) (any, error) {
	return nil, nil
}

var _ posservice.Service = (*stubPOSLookupService)(nil)

func TestNewPOSLookupPort_IncrementSessionTotals(t *testing.T) {
	port := NewPOSLookupPort(&stubPOSLookupService{})
	if err := port.IncrementSessionTotals(context.Background(), "t1", "c1", "sess-1", 10, 1, 5, 5, 0); err != nil {
		t.Fatal(err)
	}
}

func TestNewPOSLookupPort_AdjustSessionTotalsForVoid(t *testing.T) {
	port := NewPOSLookupPort(&stubPOSLookupService{})
	if err := port.AdjustSessionTotalsForVoid(context.Background(), "t1", "c1", "sess-1", 20, 20, 0, 0); err != nil {
		t.Fatal(err)
	}
}
