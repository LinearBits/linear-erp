package repository

import (
	"context"

	customerstypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type CustomerRepository interface {
	store.Repository[customerstypes.Customer]

	GetByPhone(ctx context.Context, tenantID, companyID, phone string) (*customerstypes.Customer, error)
	GetByEmail(ctx context.Context, tenantID, companyID, email string) (*customerstypes.Customer, error)
	SearchCustomers(
		ctx context.Context,
		tenantID, companyID, query string,
		options store.QueryOptions,
	) (store.ListResult[customerstypes.Customer], error)
	GetCustomerBalance(ctx context.Context, tenantID, companyID, customerID string) (float64, error)
	CreateTransaction(ctx context.Context, tx *customerstypes.CustomerTransaction) error
	// FindTransactionByReference returns an existing ledger row for idempotent credits/debits.
	FindTransactionByReference(
		ctx context.Context,
		tenantID, companyID, referenceType, referenceID string,
	) (*customerstypes.CustomerTransaction, error)

	// --- Interaction log ---

	// CollectionContacts lists up to perCustomer contacts about late payment of
	// each customer, newest first.
	CollectionContacts(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int) ([]customerstypes.CustomerInteraction, error)
	// ListInteractions returns interactions for the given entity, newest first.
	ListInteractions(
		ctx context.Context,
		tenantID, companyID, entityType, entityID string,
		opts store.QueryOptions,
	) (store.ListResult[customerstypes.CustomerInteraction], error)
}
