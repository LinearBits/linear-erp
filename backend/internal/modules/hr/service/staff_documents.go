package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// documentResource is the permission on employees' documents. Everyone on
// staff holds view, create and edit for their own; approve is checking
// documents and handling other people's.
const documentResource = "employeedocument"

const (
	documentTypeOther = "other"
	maxDocumentTitle  = 120
	maxDocumentNumber = 100
	maxDocumentNotes  = 2000
	maxNoticeDays     = 730
)

// documentTypes are the kinds of paper and how a sentence names them.
var documentTypes = map[string]string{
	"national_id": "identity card", "passport": "passport", "residence_permit": "residence permit", "work_permit": "work permit",
	"health_certificate": "health certificate", "driving_licence": "driving licence", "qualification": "qualification",
	"insurance": "insurance", documentTypeOther: "document",
}

var contractTypes = map[string]bool{
	"permanent": true, "fixed_term": true, "part_time": true, "seasonal": true, "internship": true, "freelance": true,
}

// StaffRecords keeps employees' documents and contracts and the dates they run
// out on.
type StaffRecords struct {
	deps      pluginkit.ServiceDeps
	documents *crud.CompositeService
	contracts *crud.CompositeService
	records   *entityaccess.Service
}

// NewStaffRecords builds the service over deps.
func NewStaffRecords(deps pluginkit.ServiceDeps) *StaffRecords {
	s := &StaffRecords{deps: deps, records: entityaccess.FromDeps(deps)}

	document := crud.EntityConfigFor(types.EntityEmployeeDocument, "hr")
	document.NormalizeCreate = s.normalizeDocumentCreate
	document.NormalizeUpdate = s.normalizeDocumentUpdate
	document.BeforeUpdate = func(_ context.Context, _ string, data map[string]any) error { return checkDocument(data) }
	// A workflow's author and a webhook are not checked for the right to it.
	document.EventPayload = func(_ context.Context, payload map[string]any) { delete(payload, "id_number") }
	s.documents = crud.NewCompositeServiceFromDeps(document, deps)

	contract := crud.EntityConfigFor(types.EntityEmploymentContract, "hr")
	contract.EnableRevision = true
	contract.BeforeCreate = func(ctx context.Context, data map[string]any) error { return s.checkContract(ctx, "", data) }
	contract.NormalizeUpdate = s.normalizeContractUpdate
	contract.BeforeUpdate = s.checkContract
	s.contracts = crud.NewCompositeServiceFromDeps(contract, deps)
	return s
}

// Documents is the CRUD service of employees' documents.
func (s *StaffRecords) Documents() crud.Service { return s.documents }

// Contracts is the CRUD service of employment contracts.
func (s *StaffRecords) Contracts() crud.Service { return s.contracts }

func (s *StaffRecords) authz() plugincaps.AuthorizationPort {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry)
}

// handlesPapers reports whether the caller handles other people's documents.
func (s *StaffRecords) handlesPapers(ctx context.Context) bool {
	return s.authz().CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), documentResource, plugincaps.ActionApprove) == nil
}

// isCaller reports whether the employee is the signed-in user in this company.
func (s *StaffRecords) isCaller(ctx context.Context, employeeID string) (bool, error) {
	scope := tenant.FromContext(ctx)
	row, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if apperr.IsNotFound(err) || (err == nil && row == nil) {
		return false, apperr.Validation("choose an employee of this company")
	}
	if err != nil {
		return false, err
	}
	if scope.CompanyID != "" && conv.AsString(row["company_id"]) != scope.CompanyID {
		return false, apperr.Validation("choose an employee of this company")
	}
	if scope.TenantID != "" && conv.AsString(row["tenant_id"]) != scope.TenantID {
		return false, apperr.Validation("choose an employee of this company")
	}
	user := strings.TrimSpace(conv.AsString(row["user_id"]))
	if user != "" && user == strings.TrimSpace(scope.UserID) {
		return true, nil
	}
	if scopedEmp := strings.TrimSpace(scope.EmployeeID); scopedEmp != "" && scopedEmp == employeeID && user == "" {
		return true, nil
	}
	return false, nil
}

func (s *StaffRecords) callerEmployeeID(ctx context.Context) (string, error) {
	scope := tenant.FromContext(ctx)
	if userID := strings.TrimSpace(scope.UserID); userID != "" {
		filter := map[string]any{"user_id": userID, "__fields": []string{"id"}}
		if scope.TenantID != "" {
			filter["tenant_id"] = scope.TenantID
		}
		if scope.CompanyID != "" {
			filter["company_id"] = scope.CompanyID
		}
		rows, _, err := s.deps.CRUD.List(ctx, "Employee", filter, 1, 0)
		if err != nil {
			return "", err
		}
		if len(rows) > 0 {
			if id := strings.TrimSpace(conv.AsString(rows[0]["id"])); id != "" {
				return id, nil
			}
		}
	}
	return strings.TrimSpace(scope.EmployeeID), nil
}

func (s *StaffRecords) normalizeDocumentCreate(ctx context.Context, data map[string]any) error {
	employee := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employee == "" {
		var err error
		employee, err = s.callerEmployeeID(ctx)
		if err != nil {
			return err
		}
	}
	if employee == "" {
		return apperr.Validation("choose the employee the document belongs to")
	}
	own, err := s.isCaller(ctx, employee)
	if err != nil {
		return err
	}
	if !own && !s.handlesPapers(ctx) {
		return apperr.Forbidden("you can add your own documents only")
	}
	data["employee_id"] = employee
	data["status"] = types.DocumentPending
	for _, field := range []string{"verified_by_id", "verified_at", "rejection_reason"} {
		delete(data, field)
	}
	if err := trimDocument(data); err != nil {
		return err
	}
	return checkDocument(data)
}

// documentFacts are what a document says: a change to one of them undoes the
// check that was made of it.
var documentFacts = []string{"doc_type", "title", "id_number", "issued_on", "expires_on"}

type documentDecisionKey struct{}

func (s *StaffRecords) normalizeDocumentUpdate(ctx context.Context, id string, data map[string]any) error {
	if ctx.Value(documentDecisionKey{}) != nil {
		return nil
	}
	stored, err := s.documents.Get(ctx, id)
	if err != nil {
		return err
	}
	if v, ok := data["employee_id"]; ok && conv.AsString(v) != conv.AsString(stored["employee_id"]) {
		return apperr.Validation("a document stays with its employee; add it to the other person instead")
	}
	for _, field := range []string{"status", "verified_by_id", "verified_at", "rejection_reason"} {
		delete(data, field)
	}
	if err := trimDocument(data); err != nil {
		return err
	}
	if !documentChanged(stored, data) {
		return nil
	}
	status := conv.AsString(stored["status"])
	if status == types.DocumentVerified && !s.handlesPapers(ctx) {
		return apperr.Conflict("this document was checked, so it is no longer yours to change; add the new one beside it")
	}
	if status != types.DocumentPending {
		data["status"] = types.DocumentPending
		data["verified_by_id"], data["verified_at"], data["rejection_reason"] = nil, nil, nil
	}
	return nil
}

func documentChanged(stored, data map[string]any) bool {
	for _, field := range documentFacts {
		v, ok := data[field]
		if !ok {
			continue
		}
		if field == "issued_on" || field == "expires_on" {
			before, _ := mapDate(stored, field)
			after, _ := mapDate(data, field)
			if !before.Equal(after) {
				return true
			}
		} else if conv.AsString(v) != conv.AsString(stored[field]) {
			return true
		}
	}
	return false
}

func trimDocument(data map[string]any) error {
	for field, limit := range map[string]int{"title": maxDocumentTitle, "id_number": maxDocumentNumber, "notes": maxDocumentNotes} {
		if err := trimField(data, field, limit); err != nil {
			return err
		}
	}
	for _, field := range []string{"issued_on", "expires_on"} {
		if err := normalizeDay(data, field); err != nil {
			return err
		}
	}
	return nil
}

func trimField(data map[string]any, field string, limit int) error {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	text := strings.TrimSpace(conv.AsString(raw))
	if utf8.RuneCountInString(text) > limit {
		return apperr.Validation(fmt.Sprintf("%s may have %d characters at most", strings.ReplaceAll(field, "_", " "), limit))
	}
	data[field] = nullIfEmpty(text)
	return nil
}

func normalizeDay(data map[string]any, field string) error {
	raw, ok := data[field]
	if !ok {
		return nil
	}
	if raw == nil || strings.TrimSpace(mapString(data, field)) == "" {
		data[field] = nil
		return nil
	}
	day, ok := mapDate(data, field)
	if !ok {
		return apperr.Validation(field + " must be a YYYY-MM-DD date")
	}
	data[field] = day.Format(time.DateOnly)
	return nil
}

// checkDocument checks a whole document.
func checkDocument(data map[string]any) error {
	docType := strings.ToLower(strings.TrimSpace(conv.AsString(data["doc_type"])))
	if _, known := documentTypes[docType]; !known {
		return apperr.Validation("choose what kind of document it is")
	}
	data["doc_type"] = docType
	if docType == documentTypeOther && strings.TrimSpace(conv.AsString(data["title"])) == "" {
		return apperr.Validation("name the document")
	}
	issued, hasIssued := mapDate(data, "issued_on")
	if expires, ok := mapDate(data, "expires_on"); ok && hasIssued && expires.Before(issued) {
		return apperr.Validation("the document expires before it was issued")
	}
	return nil
}

// VerifyEmployeeDocument records that the document was checked against the paper.
func (s *StaffRecords) VerifyEmployeeDocument(ctx context.Context, req types.DecideEmployeeDocumentRequest) (*types.EmployeeDocumentDecision, error) {
	return s.decideDocument(ctx, req, map[string]any{
		"status": types.DocumentVerified, "verified_by_id": tenant.FromContext(ctx).UserID, "verified_at": s.deps.Now(ctx), "rejection_reason": nil,
	})
}

// RejectEmployeeDocument sends the document back with what is wrong with it.
func (s *StaffRecords) RejectEmployeeDocument(ctx context.Context, req types.DecideEmployeeDocumentRequest) (*types.EmployeeDocumentDecision, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxDocumentNotes {
		return nil, apperr.Validation("say what is wrong with the document")
	}
	return s.decideDocument(ctx, req, map[string]any{
		"status": types.DocumentRejected, "verified_by_id": nil, "verified_at": nil, "rejection_reason": reason,
	})
}

func (s *StaffRecords) decideDocument(ctx context.Context, req types.DecideEmployeeDocumentRequest, patch map[string]any) (*types.EmployeeDocumentDecision, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	if strings.TrimSpace(tenant.FromContext(ctx).UserID) == "" {
		return nil, apperr.Forbidden("a document is checked by a signed-in person")
	}
	status := conv.AsString(patch["status"])
	out := &types.EmployeeDocumentDecision{ID: id, Status: status, RejectionReason: conv.AsString(patch["rejection_reason"])}
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		row, err := s.documents.Get(ctx, id)
		if err != nil {
			return err
		}
		if !s.records.InScopeFor(ctx, types.EntityEmployeeDocument, row, plugincaps.ActionApprove) {
			return apperr.NotFoundMsg("document not found")
		}
		own, err := s.isCaller(ctx, conv.AsString(row["employee_id"]))
		if err != nil {
			return err
		}
		if own {
			return apperr.Forbidden("somebody else checks your documents")
		}
		if conv.AsString(row["status"]) == status {
			return nil
		}
		if req.Version > 0 && int64(conv.ToFloat64(row["version"])) != req.Version {
			return apperr.Conflict("the document was changed after you opened it; look at it again")
		}
		decision := maps.Clone(patch)
		decision["version"] = row["version"]
		_, err = s.documents.Update(context.WithValue(ctx, documentDecisionKey{}, true), id, decision)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *StaffRecords) normalizeContractUpdate(ctx context.Context, id string, data map[string]any) error {
	if v, ok := data["employee_id"]; ok {
		stored, err := s.contracts.Get(ctx, id)
		if err != nil {
			return err
		}
		if conv.AsString(v) != conv.AsString(stored["employee_id"]) {
			return apperr.Validation("a contract stays with its employee; add it to the other person instead")
		}
	}
	return trimContract(data)
}

func trimContract(data map[string]any) error {
	for field, limit := range map[string]int{"reference": maxDocumentTitle, "notes": maxDocumentNotes} {
		if err := trimField(data, field, limit); err != nil {
			return err
		}
	}
	for _, field := range []string{"starts_on", "ends_on"} {
		if err := normalizeDay(data, field); err != nil {
			return err
		}
	}
	if raw, ok := data["notice_days"]; ok && (raw == nil || strings.TrimSpace(mapString(data, "notice_days")) == "") {
		data["notice_days"] = nil
	}
	return nil
}

// checkContract checks a whole contract. An employee has one contract at a
// time, so two of theirs never overlap.
func (s *StaffRecords) checkContract(ctx context.Context, id string, data map[string]any) error {
	if err := trimContract(data); err != nil {
		return err
	}
	employee := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employee == "" {
		return apperr.Validation("choose the employee the contract is with")
	}
	own, err := s.isCaller(ctx, employee)
	if err != nil {
		return err
	}
	if own && !tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role) {
		return apperr.Forbidden("somebody else keeps your contract")
	}
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(data["contract_type"])))
	if kind == "" && id == "" {
		kind = "permanent"
	}
	if !contractTypes[kind] {
		return apperr.Validation("choose what kind of contract it is")
	}
	data["contract_type"] = kind
	starts, ok := mapDate(data, "starts_on")
	if !ok {
		return apperr.Validation("a contract needs the day it starts")
	}
	ends, hasEnd := mapDate(data, "ends_on")
	if hasEnd && ends.Before(starts) {
		return apperr.Validation("the contract ends before it starts")
	}
	if kind == "fixed_term" && !hasEnd {
		return apperr.Validation("a fixed-term contract needs the day it ends")
	}
	if data["notice_days"] != nil {
		if days := conv.ToFloat64(data["notice_days"]); days < 0 || days > maxNoticeDays || days != float64(int(days)) {
			return apperr.Validation(fmt.Sprintf("the notice is a whole number of days, up to %d", maxNoticeDays))
		}
	}
	if err := lockEmployeeWrites(ctx, "employment_contract:"+employee, employee); err != nil {
		return err
	}
	others, _, err := s.contracts.List(ctx, map[string]any{"employee_id": employee}, 200, 0)
	if err != nil {
		return err
	}
	for _, other := range others {
		if conv.AsString(other["id"]) == id {
			continue
		}
		otherStarts, _ := mapDate(other, "starts_on")
		otherEnds, otherHasEnd := mapDate(other, "ends_on")
		if (!hasEnd || !otherStarts.After(ends)) && (!otherHasEnd || !starts.After(otherEnds)) {
			until := "with no end date"
			if otherHasEnd {
				until = "until " + otherEnds.Format(time.DateOnly)
			}
			return apperr.Conflict(fmt.Sprintf("they already have a contract from %s %s; give it an end date before this one starts",
				otherStarts.Format(time.DateOnly), until))
		}
	}
	return nil
}
