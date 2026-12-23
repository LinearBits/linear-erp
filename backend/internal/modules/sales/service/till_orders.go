package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The sales orders and accepted quotations a till takes money for. A cashier
// sees these few facts of them and no other part of the sales documents.

const tillOrdersPage = 25

func (s *DefaultService) tillOrdersPort(ctx context.Context) (plugincaps.OrderDepositsPort, error) {
	if s.layaways == nil {
		return nil, apperr.Internal("orders at the till need the database", nil)
	}
	return s.depositsNeedFinance(ctx)
}

// FindTillOrders lists the orders that match, goods set aside first.
func (s *DefaultService) FindTillOrders(ctx context.Context, req types.FindTillOrdersRequest) (*types.FindTillOrdersResponse, error) {
	if strings.TrimSpace(req.RegisterID) == "" {
		return nil, apperr.Validation("register_id is required")
	}
	port, err := s.tillOrdersPort(ctx)
	if err != nil {
		return nil, err
	}
	companyID := tenant.FromContext(ctx).CompanyID
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, err
	}
	filter := repository.TillOrdersFilter{
		Query: strings.TrimSpace(req.Query), CustomerID: strings.TrimSpace(req.CustomerID), Layaways: req.Layaways, Limit: tillOrdersPage + 1,
	}
	filter.Branches, filter.Limited = authcore.BranchLimit(ctx, "pos", plugincaps.ActionAccess)
	if filter.Query != "" {
		customers, err := s.customerLookup.SearchCustomers(ctx, filter.Query, tillOrdersPage)
		if err != nil {
			return nil, err
		}
		for _, customer := range customers {
			filter.CustomerIDs = append(filter.CustomerIDs, customer.CustomerID)
		}
	}
	rows, err := s.layaways.FindTillOrders(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := &types.FindTillOrdersResponse{LayawayOn: settings.Layaway, HasMore: len(rows) > tillOrdersPage}
	out.Items = rows[:min(len(rows), tillOrdersPage)]
	ids := map[string][]string{}
	for _, row := range out.Items {
		ids[row.Document] = append(ids[row.Document], row.ID)
	}
	paid := map[string]plugincaps.DocumentMoney{}
	for document, docType := range map[string]string{"order": plugincaps.DepositForSalesOrder, "quotation": plugincaps.DepositForQuotation} {
		found, err := port.DocumentsMoney(ctx, docType, ids[document])
		if err != nil {
			return nil, err
		}
		for id, m := range found {
			paid[id] = m
		}
	}
	pricing, err := s.companySalePricing(ctx, tenant.FromContext(ctx).TenantID, companyID)
	if err != nil {
		return nil, err
	}
	today := s.companyToday(ctx).Format(time.DateOnly)
	for i := range out.Items {
		row := &out.Items[i]
		if row.Currency == "" {
			row.Currency = pricing.Currency
		}
		d := money.Decimals(row.Currency)
		row.Total = money.Round(row.Total, d)
		row.Paid = money.Round(paid[row.ID].Held+paid[row.ID].Settled, d)
		row.LeftToPay = money.Round(math.Max(row.Total-row.Paid, 0), d)
		row.Late = row.CollectBy != "" && row.CollectBy < today
	}
	return out, nil
}

// GetTillOrder opens a sales order or a quotation at a till.
func (s *DefaultService) GetTillOrder(ctx context.Context, req types.TillOrderRequest) (*types.TillOrder, error) {
	if strings.TrimSpace(req.RegisterID) == "" {
		return nil, apperr.Validation("register_id is required")
	}
	port, err := s.depositsNeedFinance(ctx)
	if err != nil {
		return nil, err
	}
	opened, err := s.openDepositDocument(ctx, req.SalesOrderID, req.QuotationID, false)
	if err != nil {
		return nil, err
	}
	return s.tillOrder(ctx, port, opened)
}

// layawayOf is what the order was agreed on when its goods were set aside, nil
// for an ordinary order.
func (s *DefaultService) layawayOf(ctx context.Context, d *depositDocument) (*types.Layaway, error) {
	if d.doc.entity != entitySalesOrder || s.layaways == nil {
		return nil, nil
	}
	layaway, err := s.layaways.OfOrder(ctx, d.owner.ID)
	if err != nil || layaway == nil {
		return nil, err
	}
	switch d.status {
	case salesOrderInvoiced:
		layaway.State = types.LayawayCollected
	case salesOrderCancelled:
		layaway.State = types.LayawayCancelled
	default:
		layaway.State = types.LayawayOpen
	}
	layaway.Late = layaway.State == types.LayawayOpen && layaway.CollectBy < s.companyToday(ctx).Format(time.DateOnly)
	return layaway, nil
}

func (s *DefaultService) companyToday(ctx context.Context) time.Time {
	return companyday.Today(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID, s.deps.Now(ctx))
}

func (s *DefaultService) tillOrder(ctx context.Context, port plugincaps.OrderDepositsPort, d *depositDocument) (*types.TillOrder, error) {
	order, err := s.orderDeposits(ctx, port, d)
	if err != nil {
		return nil, err
	}
	lines, err := s.tillOrderLines(ctx, d.row, money.Decimals(d.currency))
	if err != nil {
		return nil, err
	}
	return &types.TillOrder{Order: order, Lines: lines, WarehouseID: conv.AsString(d.row["warehouse_id"])}, nil
}

// lockLayaway opens a layaway for a step at a till, its order locked.
func (s *DefaultService) lockLayaway(ctx context.Context, orderID string) (*depositDocument, *types.Layaway, error) {
	opened, err := s.openDepositDocument(ctx, orderID, "", true)
	if err != nil {
		return nil, nil, err
	}
	layaway, err := s.layawayOf(ctx, opened)
	if err != nil {
		return nil, nil, err
	}
	if layaway == nil {
		return nil, nil, apperr.Conflict("The goods of " + conv.AsString(opened.row["order_number"]) + " were not set aside at a till.")
	}
	return opened, layaway, nil
}
