package service

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var planTypes = map[string]bool{
	"medical": true, "dental": true, "vision": true, "retirement": true, "life": true, "wellness": true,
}

var coverageLevels = map[string]bool{
	"employee": true, "employee_spouse": true, "employee_children": true, "family": true,
}

// NormalizePlanCreate validates a new benefit plan. A plan starts as a draft
// or directly active.
func (s *Service) NormalizePlanCreate(ctx context.Context, data map[string]any) error {
	decimals, err := s.currencyDecimals(ctx)
	if err != nil {
		return err
	}
	if err := normalizePlanFields(data, false, decimals); err != nil {
		return err
	}
	status := strings.ToLower(entityplugin.Trimmed(data, "status"))
	switch status {
	case "":
		status = "draft"
	case "draft", "active":
	default:
		return apperr.Validation("a new benefit plan starts as draft or active")
	}
	data["status"] = status
	for _, field := range []string{"employee_cost", "employer_cost"} {
		if _, present := data[field]; !present {
			data[field] = 0.0
		}
	}
	port := s.deps.CRUD
	return requireUniquePlanCode(ctx, port, conv.AsString(data["plan_code"]), "")
}

// NormalizePlanUpdate validates a plan edit, including its status change.
func (s *Service) NormalizePlanUpdate(ctx context.Context, id string, data map[string]any) error {
	decimals, err := s.currencyDecimals(ctx)
	if err != nil {
		return err
	}
	if err := normalizePlanFields(data, true, decimals); err != nil {
		return err
	}
	port := s.deps.CRUD
	stored, err := entityplugin.LockRow(ctx, port, benefitstypes.EntityBenefitPlan, id)
	if err != nil {
		return err
	}
	if code, ok := data["plan_code"]; ok {
		if err := requireUniquePlanCode(ctx, port, conv.AsString(code), id); err != nil {
			return err
		}
	}
	if preTax, ok := data["pre_tax"].(bool); ok && preTax != conv.ToBool(stored["pre_tax"]) {
		used, err := port.Count(ctx, benefitstypes.EntityBenefitEnrollment, map[string]any{
			"benefit_plan_id": id, "include_archived": true,
		})
		if err != nil {
			return err
		}
		if used > 0 {
			return apperr.Conflict("create a new benefit plan for a different tax treatment; existing enrollments use this plan's treatment")
		}
	}
	raw, ok := data["status"]
	if !ok {
		return nil
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	current := strings.ToLower(conv.AsString(stored["status"]))
	if next == "" {
		return apperr.Validation("status cannot be empty")
	}
	data["status"] = next
	if next == current {
		return nil
	}
	if !slices.Contains(benefitstypes.PlanTransitions, pluginkit.StatusTransition{From: current, To: next}) {
		return apperr.Validation("a " + current + " benefit plan cannot become " + next)
	}
	if next == "retired" {
		active, err := port.Count(ctx, "BenefitEnrollment", map[string]any{"benefit_plan_id": id, "status": "active", "include_archived": true})
		if err != nil {
			return err
		}
		if active > 0 {
			return apperr.Conflict("terminate the plan's active enrollments before retiring it")
		}
	}
	return nil
}

func normalizePlanFields(data map[string]any, isUpdate bool, decimals int) error {
	if data == nil {
		return apperr.Validation("benefit plan data is required")
	}
	for _, field := range []string{"plan_code", "name"} {
		if _, ok := data[field]; !ok && isUpdate {
			continue
		}
		v := entityplugin.Trimmed(data, field)
		if v == "" {
			return apperr.Validation(field + " is required")
		}
		if utf8.RuneCountInString(v) > 200 {
			return apperr.Validation(field + " must be at most 200 characters")
		}
		data[field] = v
	}
	if _, ok := data["plan_type"]; ok || !isUpdate {
		planType := strings.ToLower(entityplugin.Trimmed(data, "plan_type"))
		if planType == "" && !isUpdate {
			planType = "medical"
		}
		if !planTypes[planType] {
			return apperr.Validation("plan_type must be one of medical, dental, vision, retirement, life, wellness")
		}
		data["plan_type"] = planType
	}
	if _, ok := data["provider_name"]; ok {
		if v := entityplugin.Trimmed(data, "provider_name"); v == "" {
			data["provider_name"] = nil
		} else {
			data["provider_name"] = v
		}
	}
	for _, field := range []string{"employee_cost", "employer_cost"} {
		if _, present, err := normalizeMoney(data, field, decimals); err != nil {
			return err
		} else if !present {
			if _, sent := data[field]; sent {
				data[field] = 0.0
			}
		}
	}
	// pre_tax: the employee contribution is deducted before income tax.
	if raw, ok := data["pre_tax"]; ok {
		if raw == nil {
			data["pre_tax"] = false
		} else if _, isBool := raw.(bool); !isBool {
			return apperr.Validation("pre_tax must be true or false")
		}
	} else if !isUpdate {
		data["pre_tax"] = false
	}
	return nil
}

func requireUniquePlanCode(ctx context.Context, port plugincaps.CRUDPort, code, selfID string) error {
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := port.List(ctx, benefitstypes.EntityBenefitPlan, map[string]any{
			"include_archived": true,
			"__fields":         []string{"id", "plan_code"},
			"__skip_total":     true,
		}, pageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) == selfID {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(conv.AsString(row["plan_code"])), code) {
				return apperr.Conflict("a benefit plan with code " + code + " already exists")
			}
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	return nil
}

// NormalizeEnrollmentCreate validates a new enrolment: the employee and the
// active plan belong to this company, the employee has no other active
// enrolment in the plan, and costs default to the plan's.
func (s *Service) NormalizeEnrollmentCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("benefit enrollment data is required")
	}
	employeeID := entityplugin.Trimmed(data, "employee_id")
	planID := entityplugin.Trimmed(data, "benefit_plan_id")
	if employeeID == "" {
		return apperr.Validation("employee_id is required")
	}
	if planID == "" {
		return apperr.Validation("benefit_plan_id is required")
	}
	data["employee_id"], data["benefit_plan_id"] = employeeID, planID
	start, err := entityplugin.ParseDateOnly(data["enrollment_date"], "enrollment_date")
	if err != nil {
		return err
	}
	data["enrollment_date"] = start.Format(entityplugin.DateOnlyLayout)
	if err := normalizeCoverage(data, true); err != nil {
		return err
	}
	delete(data, "end_date")
	delete(data, "termination_reason")
	data["status"] = "active"

	port := s.deps.CRUD
	if err := requireEmployee(ctx, port, employeeID); err != nil {
		return err
	}
	// Locking the plan orders this against a concurrent retirement.
	plan, err := entityplugin.LockRow(ctx, port, benefitstypes.EntityBenefitPlan, planID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("benefit plan " + planID + " was not found in this company")
		}
		return err
	}
	if conv.ToBool(plan["archived"]) || conv.AsString(plan["status"]) != "active" {
		return apperr.Validation("employees can only enrol in an active benefit plan")
	}
	decimals, err := s.currencyDecimals(ctx)
	if err != nil {
		return err
	}
	for _, field := range []string{"employee_cost", "employer_cost"} {
		_, present, err := normalizeMoney(data, field, decimals)
		if err != nil {
			return err
		}
		if !present {
			data[field] = roundMoney(conv.ToFloat64(plan[field]), decimals)
		}
	}
	active, err := port.Count(ctx, "BenefitEnrollment", map[string]any{
		"employee_id": employeeID, "benefit_plan_id": planID, "status": "active", "include_archived": true,
	})
	if err != nil {
		return err
	}
	if active > 0 {
		return apperr.Conflict("the employee already has an active enrollment in this plan")
	}
	return requireNoCoverageOverlap(ctx, port, employeeID, planID, start)
}

// requireNoCoverageOverlap rejects an active enrolment starting on start while
// a terminated enrolment in the same plan still covers the employee then (a
// termination may end in the future, and an active enrolment is open-ended).
func requireNoCoverageOverlap(ctx context.Context, port plugincaps.CRUDPort, employeeID, planID string, start time.Time) error {
	ended, _, err := port.List(ctx, benefitstypes.EntityBenefitEnrollment, map[string]any{
		"employee_id": employeeID, "benefit_plan_id": planID, "status": "terminated",
		"end_date":         map[string]any{"$gte": start.Format(entityplugin.DateOnlyLayout)},
		"include_archived": true, "__skip_total": true,
	}, 1, 0)
	if err != nil || len(ended) == 0 {
		return err
	}
	end, err := entityplugin.ParseDateOnly(ended[0]["end_date"], "end_date")
	if err != nil {
		return apperr.Internal("terminated enrollment "+conv.AsString(ended[0]["id"])+" has no valid end_date", err)
	}
	return apperr.Conflict("the employee has overlapping coverage in this plan through " +
		end.Format(entityplugin.DateOnlyLayout))
}

// NormalizeEnrollmentUpdate allows editing an active enrolment's start date,
// coverage and costs. Who and which plan are fixed; ending it is
// terminateBenefitEnrollment.
func (s *Service) NormalizeEnrollmentUpdate(ctx context.Context, id string, data map[string]any) error {
	if data == nil {
		return apperr.Validation("benefit enrollment data is required")
	}
	delete(data, "status")
	delete(data, "end_date")
	delete(data, "termination_reason")
	port := s.deps.CRUD
	// Locked so an edit cannot interleave with terminateBenefitEnrollment.
	stored, err := entityplugin.LockRow(ctx, port, benefitstypes.EntityBenefitEnrollment, id)
	if err != nil {
		return err
	}
	if conv.AsString(stored["status"]) != "active" {
		return apperr.Validation("a terminated enrollment cannot be edited")
	}
	for _, field := range []string{"employee_id", "benefit_plan_id"} {
		if raw, ok := data[field]; ok {
			if strings.TrimSpace(conv.AsString(raw)) != conv.AsString(stored[field]) {
				return apperr.Validation(field + " cannot be changed; terminate this enrollment and create a new one")
			}
			delete(data, field)
		}
	}
	if raw, ok := data["enrollment_date"]; ok {
		start, err := entityplugin.ParseDateOnly(raw, "enrollment_date")
		if err != nil {
			return err
		}
		data["enrollment_date"] = start.Format(entityplugin.DateOnlyLayout)
		if err := requireNoCoverageOverlap(ctx, port, conv.AsString(stored["employee_id"]), conv.AsString(stored["benefit_plan_id"]), start); err != nil {
			return err
		}
	}
	if err := normalizeCoverage(data, false); err != nil {
		return err
	}
	decimals, err := s.currencyDecimals(ctx)
	if err != nil {
		return err
	}
	// A cost cleared on an edit falls back to the plan's, as on enrolment.
	var plan map[string]any
	for _, field := range []string{"employee_cost", "employer_cost"} {
		_, present, err := normalizeMoney(data, field, decimals)
		if err != nil {
			return err
		}
		if _, sent := data[field]; present || !sent {
			continue
		}
		if plan == nil {
			if plan, err = port.Get(ctx, benefitstypes.EntityBenefitPlan, conv.AsString(stored["benefit_plan_id"])); err != nil {
				return err
			}
		}
		data[field] = roundMoney(conv.ToFloat64(plan[field]), decimals)
	}
	return nil
}

func normalizeCoverage(data map[string]any, isCreate bool) error {
	if _, ok := data["coverage_level"]; !ok && !isCreate {
		return nil
	}
	level := strings.ToLower(entityplugin.Trimmed(data, "coverage_level"))
	if level == "" {
		level = "employee"
	}
	if !coverageLevels[level] {
		return apperr.Validation("coverage_level must be one of employee, employee_spouse, employee_children, family")
	}
	data["coverage_level"] = level
	return nil
}
