package pluginkit

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Typed references for the ports that replace cross-suite table reads and
// writes (employee identities, company provisioning defaults, payslip
// recipients, workflow owners, customer records, catalog stock facts).
var (
	HRAccountsCapability            = CapabilityRef[plugincaps.HRAccountsPort](plugincaps.CapHRAccounts)
	HRTillStaffCapability           = CapabilityRef[plugincaps.HRTillStaffPort](plugincaps.CapHRTillStaff)
	HRTillClockCapability           = CapabilityRef[plugincaps.HRTillClockPort](plugincaps.CapHRTillClock)
	POSPinLocksCapability           = CapabilityRef[plugincaps.POSPinLocksPort](plugincaps.CapPOSPinLocks)
	InventoryProvisioningCapability = CapabilityRef[plugincaps.WarehouseProvisioningPort](plugincaps.CapInventoryProvisioning)
	POSProvisioningCapability       = CapabilityRef[plugincaps.RegisterProvisioningPort](plugincaps.CapPOSProvisioning)
	FinanceProvisioningCapability   = CapabilityRef[plugincaps.FinanceProvisioningPort](plugincaps.CapFinanceProvisioning)
	TaxProvisioningCapability       = CapabilityRef[plugincaps.TaxProvisioningPort](plugincaps.CapTaxProvisioning)
	PayrollPayslipsCapability       = CapabilityRef[plugincaps.PayrollPayslipsPort](plugincaps.CapPayrollPayslips)
	WorkflowOwnerCapability         = CapabilityRef[plugincaps.WorkflowOwnerPort](plugincaps.CapWorkflowOwner)
	CustomerSignupCapability        = CapabilityRef[plugincaps.CustomerSignupPort](plugincaps.CapCustomerSignup)
	CustomerLoyaltyMirrorCapability = CapabilityRef[plugincaps.CustomerLoyaltyMirrorPort](plugincaps.CapCustomerLoyaltyMirror)
	CompanyActingCapability         = CapabilityRef[plugincaps.CompanyActingPort](plugincaps.CapCompanyActing)
	CollectionContactsCapability    = CapabilityRef[plugincaps.CollectionContactsPort](plugincaps.CapCollectionContacts)
	InvoiceContactsCapability       = CapabilityRef[plugincaps.InvoiceContactsPort](plugincaps.CapInvoiceContacts)
	CustomerSegmentsCapability      = CapabilityRef[plugincaps.CustomerSegmentsPort](plugincaps.CapCustomerSegments)
	QuotationDraftsCapability       = CapabilityRef[plugincaps.QuotationDraftPort](plugincaps.CapQuotationDrafts)
	CatalogStockFactsCapability     = CapabilityRef[plugincaps.CatalogStockFactsPort](plugincaps.CapCatalogStockFacts)
	AttachmentsCapability           = CapabilityRef[plugincaps.AttachmentsPort](plugincaps.CapAttachments)
	InvoiceEmailCapability          = CapabilityRef[plugincaps.InvoiceEmailPort](plugincaps.CapInvoiceEmails)
	CustomerPapersCapability        = CapabilityRef[plugincaps.CustomerPapersPort](plugincaps.CapCustomerPapers)
	CustomerPointsCapability        = CapabilityRef[plugincaps.CustomerPointsPort](plugincaps.CapCustomerPoints)
	CustomerTicketsCapability       = CapabilityRef[plugincaps.CustomerTicketsPort](plugincaps.CapCustomerTickets)
	EInvoiceCapability              = CapabilityRef[plugincaps.EInvoicePort](plugincaps.CapEInvoices)
)

// ResolveOptional resolves an optional (manifest Uses) capability for one
// call. ok is false, with no error, when the provider is unavailable to the
// tenant in ctx: not built into this binary, or disabled for the tenant. Any
// other resolve failure is returned.
func ResolveOptional[T any](ctx context.Context, reg ServiceRegistry, capability CapabilityRef[T]) (port T, ok bool, err error) {
	port, err = ResolveCapability(ctx, reg, capability)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		var zero T
		return zero, false, nil
	}
	if err != nil {
		var zero T
		return zero, false, err
	}
	return port, true, nil
}

// InvoiceAddresses is where a customer's invoices, statements and payment
// reminders go: to the people chosen for them, else to own, the customer's own
// address.
func InvoiceAddresses(ctx context.Context, reg ServiceRegistry, customerID, own string) ([]string, error) {
	var addresses []string
	port, ok, err := ResolveOptional(ctx, reg, InvoiceContactsCapability)
	if err != nil {
		return nil, err
	}
	if ok {
		if addresses, err = port.InvoiceContacts(ctx, customerID); err != nil {
			return nil, err
		}
	}
	if own = strings.TrimSpace(own); len(addresses) == 0 && own != "" {
		addresses = []string{own}
	}
	return addresses, nil
}
