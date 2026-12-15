package core

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// VerifyTenant ensures the tenant path segment matches the authenticated tenant.
func VerifyTenant(r *http.Request) error {
	tenantID := chi.URLParam(r, "tenantId")
	scope := tenant.FromContext(r.Context())
	if tenantID != "" && scope.TenantID != "" && tenantID != scope.TenantID {
		return apperr.Forbidden("tenant does not match authenticated tenant")
	}
	return nil
}

// ScopeTriggerRequest makes the {tenantId} path segment of a public webhook trigger
// authoritative for tenant scope when the host/JWT did not already pin it.
//
// The segment is caller input. A value that is not a tenant id names no
// tenant, so it is refused here as workflow_not_found, exactly like an unknown
// tenant, before it can reach a query: PostgreSQL rejects a malformed value
// for a uuid column as a statement error, not as "no rows".
func ScopeTriggerRequest(r *http.Request) (*http.Request, error) {
	tenantID := chi.URLParam(r, "tenantId")
	if tenantID == "" {
		return r, apperr.BadRequest("missing tenantId")
	}
	if !isTenantID(tenantID) {
		return r, errWorkflowNotFound()
	}
	scope := tenant.FromContext(r.Context())
	if scope.TenantID != "" && scope.TenantID != tenantID {
		return r, apperr.Forbidden("tenant does not match resolved tenant")
	}
	scope.TenantID = tenantID
	return r.WithContext(tenant.WithScope(r.Context(), scope)), nil
}

// isTenantID reports whether s is a tenant id as the platform writes it: a
// lower-case hyphenated UUID. The other spellings uuid.Parse accepts (upper
// case, urn:uuid:, braces, no hyphens) are not tenant ids: PostgreSQL does not
// read all of them, and each would be one more key for the same workflow in
// the per-workflow rate limit.
func isTenantID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s
}

// ScopeTriggerRequestCompany pins a public trigger request to the company that
// owns the workflow. Call it after ScopeTriggerRequest and before any
// company-scoped read.
//
// HTTP webhook URLs carry only a tenant id and a workflow id,
// while workflows, their secrets and every table a run touches are row-level
// secured on company_id as well, so the company is resolved from the
// workflow's own row. Whatever identity reached the public router is dropped,
// every field of it: a caller that proved knowledge of a webhook secret is not
// a user of the ERP. The run then starts like a scheduled or event run, acting
// as the workflow owner (see the run service's actAs): the signed secret proves
// who called, the owner is who the run acts for. An unknown (or other-tenant)
// workflow id is workflow_not_found.
func ScopeTriggerRequestCompany(r *http.Request, svc Service, workflowID string) (*http.Request, error) {
	caller := tenant.FromContext(r.Context())
	scope := tenant.Scope{TenantID: caller.TenantID, CompanyID: caller.CompanyID}
	if scope.CompanyID == "" {
		companyID, err := svc.ResolveWorkflowCompanyID(r.Context(), workflowID)
		if err != nil {
			return r, err
		}
		if companyID == "" {
			return r, errWorkflowNotFound()
		}
		scope.CompanyID = companyID
	}
	return r.WithContext(tenant.WithScope(r.Context(), scope)), nil
}
