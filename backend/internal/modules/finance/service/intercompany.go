package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Sister companies are companies of one workspace that sell to, buy from or pay
// for each other. A company says which of its customers and suppliers another
// one is; the invoice of one can then be drafted as the bill of the other, and
// the statements of several companies leave out what they owe and sold each
// other (reports).
//
// Whatever touches the other company is checked with the caller's own roles
// there. Someone without one learns that a customer or supplier is another
// company of the workspace, and nothing more: not its name, not a number, not an
// amount.

// IntercompanyService is what finance does between two companies.
type IntercompanyService interface {
	GetSisterCompanies(ctx context.Context, _ map[string]any) (*types.SisterCompanies, error)
	SetSisterCompany(ctx context.Context, req types.SetSisterCompanyRequest) (*types.SisterCompanies, error)
	GetSisterDocument(ctx context.Context, req types.SisterDocumentRequest) (*types.SisterDocument, error)
	GetSisterDocuments(ctx context.Context, _ map[string]any) (*types.SisterDocuments, error)
	DraftSisterBill(ctx context.Context, req types.DraftSisterBillRequest) (*types.DraftSisterBillResult, error)
	GetSisterPaymentChoices(ctx context.Context, req types.SisterPaymentChoicesRequest) (*types.SisterPaymentChoices, error)
	GetSisterPayments(ctx context.Context, req types.SisterPaymentsRequest) (*types.SisterPayments, error)
	RecordSisterPayment(ctx context.Context, req types.RecordSisterPaymentRequest) (*types.SisterPayment, error)
	VoidSisterPayment(ctx context.Context, req types.VoidSisterPaymentRequest) (*types.SisterPayment, error)
}

// maxSisterCompanies caps the companies of one workspace that are looked at.
const maxSisterCompanies = 100

var errUnknownSister = apperr.Forbidden("You have no role in that company.")

// companyDesk is a company the caller works in for one call, with their own
// roles there.
type companyDesk struct {
	ctx            context.Context
	id, name       string
	currency       string
	tenantID, user string
}

func (s *DefaultService) ownDesk(ctx context.Context) (companyDesk, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return companyDesk{}, err
	}
	if resolved.CompanyID == "" {
		return companyDesk{}, apperr.Validation("select a company first")
	}
	return s.desk(ctx, resolved.TenantID, resolved.CompanyID)
}

func (s *DefaultService) desk(ctx context.Context, tenantID, companyID string) (companyDesk, error) {
	row, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsNotFound(err) {
		return companyDesk{}, fmt.Errorf("load company: %w", err)
	}
	if row == nil || crud.Stringify(row["tenant_id"]) != tenantID || row["deleted_at"] != nil {
		return companyDesk{}, errUnknownSister
	}
	return companyDesk{
		ctx: ctx, id: companyID, name: crud.Stringify(row["name"]), currency: normalizeCurrencyCode(crud.Stringify(row["currency"])),
		tenantID: tenantID, user: tenant.FromContext(ctx).UserID,
	}, nil
}

// in returns the desk inside the caller's transaction.
func (d companyDesk) in(txCtx context.Context) companyDesk {
	d.ctx = tenant.WithScope(txCtx, tenant.FromContext(d.ctx))
	return d
}

// actingPort is nil when nothing answers for the caller's other companies.
func (s *DefaultService) actingPort(ctx context.Context) (plugincaps.CompanyActingPort, error) {
	acting, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CompanyActingCapability)
	if err != nil || !ok {
		return nil, err
	}
	return acting, nil
}

// sisterDesk is another company of the workspace the caller holds a role in.
func (s *DefaultService) sisterDesk(ctx context.Context, own companyDesk, companyID string) (companyDesk, error) {
	companyID = strings.TrimSpace(companyID)
	if companyID == "" {
		return companyDesk{}, apperr.Validation("company_id is required")
	}
	if companyID == own.id {
		return companyDesk{}, apperr.Validation("Choose another company than the one you work in.")
	}
	acting, err := s.actingPort(ctx)
	if err != nil {
		return companyDesk{}, err
	}
	if acting == nil {
		return companyDesk{}, errUnknownSister
	}
	there, ok := acting.ActInCompany(ctx, companyID)
	if !ok {
		return companyDesk{}, errUnknownSister
	}
	return s.desk(there, own.tenantID, companyID)
}

// may reports whether the caller's roles at the desk allow the action on the
// whole company's records.
func (s *DefaultService) may(d companyDesk, resource, action string) bool {
	if s.authz == nil {
		return false
	}
	return s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(d.ctx), resource, action) == nil &&
		!plugincaps.SeesPartOfCompany(d.ctx, s.authz, resource)
}

func (s *DefaultService) requireAt(d companyDesk, action string, resources ...string) error {
	for _, resource := range resources {
		if !s.may(d, resource, action) {
			return apperr.Forbidden(fmt.Sprintf("Your role in %s does not allow this.", d.name))
		}
	}
	return nil
}

// sisterLinkTo is how the company at the desk knows the other one.
func (s *DefaultService) sisterLinkTo(d companyDesk, partnerID string) (types.SisterLink, error) {
	links, err := s.financeRepo.SisterLinks(d.ctx, d.tenantID, d.id)
	if err != nil {
		return types.SisterLink{}, err
	}
	for _, link := range links {
		if link.PartnerCompanyID == partnerID {
			return link, nil
		}
	}
	return types.SisterLink{CompanyID: d.id, PartnerCompanyID: partnerID}, nil
}

// GetSisterCompanies lists the other companies of the workspace the caller has
// a role in, with the customer and supplier each one is here and what is owed
// between them, and the customers and suppliers that are a company they have
// none in.
func (s *DefaultService) GetSisterCompanies(ctx context.Context, _ map[string]any) (*types.SisterCompanies, error) {
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	links, err := s.financeRepo.SisterLinks(ctx, own.tenantID, own.id)
	if err != nil {
		return nil, err
	}
	ids, err := s.otherCompanyIDs(ctx, own)
	if err != nil {
		return nil, err
	}
	readsBooks := s.may(own, "journalentry", plugincaps.ActionView)
	out := &types.SisterCompanies{Companies: []types.SisterCompany{}}
	for _, id := range ids {
		at := slices.IndexFunc(links, func(l types.SisterLink) bool { return l.PartnerCompanyID == id })
		sister := types.SisterCompany{OwedToUs: []types.SisterBalance{}, OwedByUs: []types.SisterBalance{}}
		if at >= 0 {
			sister.CustomerID, sister.SupplierID = links[at].CustomerID, links[at].SupplierID
			if sister.CustomerName, err = s.partyName(ctx, own, "Customer", "full_name", sister.CustomerID); err != nil {
				return nil, err
			}
			if sister.SupplierName, err = s.partyName(ctx, own, "Vendor", "name", sister.SupplierID); err != nil {
				return nil, err
			}
		}
		there, err := s.sisterDesk(ctx, own, id)
		switch {
		case apperr.IsForbidden(err):
			if at >= 0 {
				out.Companies = append(out.Companies, sister)
			}
			continue
		case err != nil:
			return nil, err
		}
		sister.Known, sister.CompanyID, sister.Name, sister.Currency = true, there.id, there.name, there.currency
		back, err := s.sisterLinkTo(there, own.id)
		if err != nil {
			return nil, err
		}
		sister.CustomerThere, sister.SupplierThere = back.CustomerID != "", back.SupplierID != ""
		sister.CanPay = s.may(there, "journalentry", plugincaps.ActionCreate)
		if readsBooks {
			if sister.OwedToUs, err = s.owedBetween(ctx, own.tenantID, own.id, id); err != nil {
				return nil, err
			}
			if sister.OwedByUs, err = s.owedBetween(ctx, own.tenantID, id, own.id); err != nil {
				return nil, err
			}
		}
		out.Companies = append(out.Companies, sister)
	}
	sort.SliceStable(out.Companies, func(i, j int) bool {
		a, b := out.Companies[i], out.Companies[j]
		if a.Known != b.Known {
			return a.Known
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

func (s *DefaultService) otherCompanyIDs(ctx context.Context, own companyDesk) ([]string, error) {
	rows, _, err := s.Repo().List(ctx, "Company", map[string]any{"tenant_id": own.tenantID, "deleted_at": nil, "__skip_total": true}, maxSisterCompanies, 0)
	if err != nil {
		return nil, fmt.Errorf("list companies: %w", err)
	}
	var ids []string
	for _, row := range rows {
		id := crud.Stringify(row["id"])
		if active, set := row["is_active"].(bool); id == "" || id == own.id || crud.Stringify(row["tenant_id"]) != own.tenantID || (set && !active) {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *DefaultService) owedBetween(ctx context.Context, tenantID, creditorID, debtorID string) ([]types.SisterBalance, error) {
	owed, err := s.financeRepo.IntercompanyOwed(ctx, tenantID, creditorID, debtorID)
	if err != nil {
		return nil, err
	}
	out := make([]types.SisterBalance, 0, len(owed))
	for _, o := range owed {
		out = append(out, types.SisterBalance{Currency: o.Currency, Amount: o.Amount})
	}
	return out, nil
}

func (s *DefaultService) partyName(ctx context.Context, d companyDesk, entity, field, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	row, err := s.partyOf(ctx, d, entity, id)
	if err != nil || row == nil {
		return "", err
	}
	return crud.Stringify(row[field]), nil
}

func (s *DefaultService) partyOf(ctx context.Context, d companyDesk, entity, id string) (map[string]any, error) {
	row, err := s.Repo().Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("load %s: %w", strings.ToLower(entity), err)
	}
	if row == nil || !rowInScope(row, d.tenantID, d.id) {
		return nil, nil
	}
	return row, nil
}

// SetSisterCompany says which customer and which supplier of the company at
// work another company is, or that it no longer is any.
func (s *DefaultService) SetSisterCompany(ctx context.Context, req types.SetSisterCompanyRequest) (*types.SisterCompanies, error) {
	ctx = s.ContextWithOp(ctx, "SetSisterCompany")
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	there, err := s.sisterDesk(ctx, own, req.CompanyID)
	if err != nil {
		return nil, err
	}
	link := types.SisterLink{CompanyID: own.id, PartnerCompanyID: there.id, CustomerID: strings.TrimSpace(req.CustomerID), SupplierID: strings.TrimSpace(req.SupplierID)}
	for entity, id := range map[string]string{"Customer": link.CustomerID, "Vendor": link.SupplierID} {
		if id == "" {
			continue
		}
		row, err := s.partyOf(ctx, own, entity, id)
		if err != nil {
			return nil, err
		}
		if row == nil {
			return nil, apperr.NotFound(entity, id)
		}
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.financeRepo.LockIntercompany(txCtx, own.tenantID); err != nil {
			return err
		}
		links, err := s.financeRepo.SisterLinks(txCtx, own.tenantID, own.id)
		if err != nil {
			return err
		}
		for _, other := range links {
			if other.PartnerCompanyID == there.id {
				continue
			}
			if link.CustomerID != "" && other.CustomerID == link.CustomerID {
				return apperr.Conflict("That customer is already marked as another company of the workspace.")
			}
			if link.SupplierID != "" && other.SupplierID == link.SupplierID {
				return apperr.Conflict("That supplier is already marked as another company of the workspace.")
			}
		}
		if err := s.financeRepo.SetSisterLink(txCtx, own.tenantID, link, own.user); err != nil {
			return fmt.Errorf("save sister company: %w", err)
		}
		// The audit log is read by people without a role in the other company.
		return s.recordAudit(txCtx, own.tenantID, own.id, "Company", own.id, "set_sister_company", map[string]any{
			"customer_id": link.CustomerID, "supplier_id": link.SupplierID,
		})
	})
	if err != nil {
		return nil, err
	}
	logging.LogAuditTrail(ctx, "finance.sister_company.set", "Company", own.id, "set_sister_company",
		slog.String("customer_id", link.CustomerID), slog.String("supplier_id", link.SupplierID))
	return s.GetSisterCompanies(ctx, nil)
}

// IntercompanyLedger is what a company's books hold about its sister companies,
// by account. A bill that went to an account of the balance sheet (goods
// received, an asset) is answered for by the cost of goods sold: the sale it
// mirrors is taken out of the group's revenue, and nothing there says how much
// of the goods is still in stock.
func IntercompanyLedger(ctx context.Context, repo repository.FinanceRepository, entities accountReader, tenantID, companyID, dateFrom, dateTo string) ([]types.IntercompanyLedgerRow, error) {
	rows, err := repo.IntercompanyLedger(ctx, tenantID, companyID, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	var cost map[string]any
	for i := range rows {
		if rows[i].Class != plugincaps.IntercompanyPurchases || (rows[i].AccountType != "asset" && rows[i].AccountType != "liability") {
			continue
		}
		if cost == nil {
			accounts, err := repo.ActivePostingAccounts(ctx, tenantID, companyID, []string{"cost_of_goods_sold"})
			if err != nil {
				return nil, fmt.Errorf("cost of goods sold account: %w", err)
			}
			id := accounts["cost_of_goods_sold"]
			if id == "" {
				return nil, apperr.Validation(`set the "Cost of goods sold" posting account (Settings, Finance, Default accounts)`)
			}
			if cost, err = entities.Get(ctx, "Account", id); err != nil {
				return nil, fmt.Errorf("load cost of goods sold account: %w", err)
			}
		}
		rows[i].AccountID, rows[i].AccountCode, rows[i].AccountName = crud.Stringify(cost["id"]), crud.Stringify(cost["account_code"]), crud.Stringify(cost["account_name"])
		rows[i].AccountType, rows[i].AccountSubtype = "expense", accountSubtype(cost)
	}
	return rows, nil
}
