package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A file is read with the record it is on. The right to it is the right to the
// record, asked again on every list, download and change: a stored file has no
// address that works without it.

var (
	errNoRecord = apperr.NotFoundMsg("record not found")
	errNoFile   = apperr.NotFoundMsg("file not found")
)

// Reasons shown in place of a record's files.
const (
	hiddenByRole = "Your role does not show everything on this record, so its files are not shown to you."
	atEmployee   = "Files about an employee are kept under Documents on their profile, where fewer people see them."
)

// costRecords carry what the company pays for goods: their files (a supplier's
// quote, order or bill) are not for a role that product costs are hidden from.
var costRecords = map[string]bool{
	"purchaseorder": true, "goodsreceipt": true, "vendorquotation": true, "vendorquote": true, "purchasereturn": true, "landedcost": true,
}

// recordAccess is what the caller may do with one record's files.
type recordAccess struct {
	entity string // normalized, as stored
	name   string // canonical, for the audit log
	id     string
	row    map[string]any
	// refused is why the caller gets no files of a record they may open.
	refused   string
	canEdit   bool
	canRemove bool
	keep      string
}

// open checks that the caller may see the record and works out their rights to
// its files. A record they may not see is not found.
func (s *Service) open(ctx context.Context, entityType, entityID string) (*recordAccess, error) {
	entityType, entityID = strings.TrimSpace(entityType), strings.TrimSpace(entityID)
	scope := tenant.FromContext(ctx)
	if entityType == "" || entityID == "" || scope.TenantID == "" || scope.CompanyID == "" || scope.IsCustomer() {
		return nil, errNoRecord
	}
	if entityaccess.Authorize(plugincaps.WithSilentPermissionCheck(ctx), s.authz, entityType, plugincaps.ActionView) != nil {
		return nil, errNoRecord
	}
	row, err := s.records.ServiceFor(entityType).Get(ctx, entityID)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return nil, errNoRecord
	}
	if err != nil {
		return nil, err
	}
	if company := conv.AsString(row["company_id"]); company != "" && company != scope.CompanyID {
		return nil, errNoRecord
	}
	if !s.records.InScope(ctx, entityType, row) {
		return nil, errNoRecord
	}
	a := &recordAccess{entity: normalize(entityType), name: entityType, id: entityID, row: row}
	if def, ok := entityregistry.Get(entityType); ok && def.CanonicalName != "" {
		a.name = def.CanonicalName
	}
	if a.refused = s.refusal(ctx, a); a.refused != "" {
		return a, nil
	}
	a.canEdit = entityaccess.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), s.authz, entityType, plugincaps.ActionEdit) == nil &&
		entityaccess.CheckScope(ctx, entityType, true) == nil &&
		s.records.InScopeFor(ctx, entityType, row, plugincaps.ActionEdit)
	if checkedPaper(a) && entityaccess.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), s.authz, entityType, plugincaps.ActionApprove) != nil {
		a.canEdit = false
	}
	if a.canEdit && !tenant.IsTenantAdminRole(scope.Role) && entitypolicy.CheckGenericDelete(entityType, row) != nil {
		status := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))), "_", " ")
		a.keep = "This record is " + status + ", so its files stay with it. An administrator can remove one added by mistake."
	}
	a.canRemove = a.canEdit && a.keep == ""
	return a, nil
}

// checkedPaper reports an employee's document that was checked: its scan is what
// was checked, so its owner no longer changes it.
func checkedPaper(a *recordAccess) bool {
	return a.entity == "employeedocument" && conv.AsString(a.row["status"]) == "verified"
}

func (s *Service) refusal(ctx context.Context, a *recordAccess) string {
	if a.entity == "employee" {
		return atEmployee
	}
	shown := s.records.Readable(ctx, a.name, a.row)
	for field, value := range a.row {
		if _, ok := shown[field]; !ok && value != nil && !alwaysRestricted(field) {
			return hiddenByRole
		}
	}
	bill := a.entity == "invoice" && invoicekind.Classify(conv.AsString(a.row["invoice_type"])).IsPurchase()
	if (bill || costRecords[a.entity]) && !plugincaps.SeesProductCost(ctx, s.authz) {
		return hiddenByRole
	}
	return ""
}

// alwaysRestricted are the fields kept from most roles by the platform rather
// than by a rule on the role: they say nothing about the record's files.
func alwaysRestricted(field string) bool {
	return slices.Contains(entitypolicy.VendorBankFields, field) || slices.Contains(entitypolicy.CredentialFields, field) ||
		slices.Contains(entitypolicy.EmployeeCompensationFields, field)
}

// file is a live file of the caller's company with their rights to its record.
func (s *Service) file(ctx context.Context, id string) (*types.Attachment, *recordAccess, error) {
	scope := tenant.FromContext(ctx)
	if id = strings.TrimSpace(id); id == "" || scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil, errNoFile
	}
	f, err := s.repo.Get(ctx, scope.TenantID, scope.CompanyID, id)
	if err != nil {
		return nil, nil, apperr.Internal("read attachment", err)
	}
	if f == nil {
		return nil, nil, errNoFile
	}
	a, err := s.open(ctx, f.EntityType, f.EntityID)
	if apperr.IsNotFound(err) || (err == nil && a.refused != "") {
		return nil, nil, errNoFile
	}
	return f, a, err
}

func normalize(entity string) string { return entitypolicy.NormalizeEntity(entity) }
