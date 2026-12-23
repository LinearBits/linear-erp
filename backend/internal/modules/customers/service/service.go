package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Service defines the customer-module contract.
type Service interface {
	crud.Service
	// IssueStoreCredit and RedeemStoreCredit are the store-credit ledger
	// (plugincaps.CustomerCreditPort).
	plugincaps.CustomerCreditPort
	// Contacts about late payment, logged and read by finance.
	plugincaps.CollectionContactsPort
	ListCustomersTyped(ctx context.Context, req types.ListCustomersRequest) (*types.ListCustomersResponse, error)
	GetCustomerTyped(ctx context.Context, req types.GetCustomerRequest) (*types.CustomerResponse, error)
	// GetCustomerVisible is GetCustomerTyped for an API caller: fields the
	// caller's role may not read are left out (lookups by other modules keep
	// using GetCustomerTyped, which credit checks need whole).
	GetCustomerVisible(ctx context.Context, req types.GetCustomerRequest) (*types.VisibleCustomerResponse, error)

	Interactions() crud.Service
	Segments() crud.Service
	Groups() crud.Service
	Transactions() crud.Service
	Enquiries() crud.Service
	Campaigns() crud.Service

	// CRM Interactions
	LogInteraction(ctx context.Context, req types.LogInteractionRequest) (*types.InteractionResponse, error)
	ListInteractions(ctx context.Context, req types.ListInteractionsRequest) (*types.ListInteractionsResponse, error)
	IssueGoodwillStoreCredit(ctx context.Context, req types.IssueGoodwillStoreCreditRequest) (*types.IssueGoodwillStoreCreditResponse, error)
}
