// Package service holds the training plugin service layer.
package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service validates courses and enrolments and runs the enrolment lifecycle.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the training service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

// today is the calendar date in the company's timezone (UTC when it has
// none), as a UTC midnight: the day an enrolment is started or completed on
// is the company's, not the server's.
func (s *Service) today(ctx context.Context) time.Time {
	return calendarDay(s.deps.Now(ctx), s.companyLocation(ctx))
}

// companyLocation is the company's timezone, UTC when it has none.
func (s *Service) companyLocation(ctx context.Context) *time.Location {
	if company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID); err == nil && company != nil {
		return validitywindow.Location(conv.AsString(company["timezone"]))
	}
	return time.UTC
}

// calendarDay is the date at instant in loc, as a UTC midnight.
func calendarDay(instant time.Time, loc *time.Location) time.Time {
	local := instant.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// requireEmployee checks that the employee exists and is not archived in the caller's company.
func requireEmployee(ctx context.Context, port plugincaps.CRUDPort, id, field string) error {
	emp, err := port.Get(ctx, "Employee", id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation(field + " " + id + " is not an employee of this company")
		}
		return err
	}
	if conv.ToBool(emp["archived"]) {
		return apperr.Validation(field + " " + id + " is archived")
	}
	return nil
}

// requireActiveEmployee additionally requires the employee has not left the company.
func requireActiveEmployee(ctx context.Context, port plugincaps.CRUDPort, id, field string) error {
	emp, err := port.Get(ctx, "Employee", id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation(field + " " + id + " is not an employee of this company")
		}
		return err
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(emp["employment_status"])))
	if conv.ToBool(emp["archived"]) || status == "terminated" || status == "resigned" {
		return apperr.Validation(field + " " + id + " is no longer employed")
	}
	return nil
}
