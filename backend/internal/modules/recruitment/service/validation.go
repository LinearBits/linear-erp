// Package service holds the recruitment plugin service layer.
package service

import (
	"context"
	"net/mail"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Job posting statuses: draft until opened (active), closed postings are inactive.
var jobPostingStatuses = []string{"draft", "active", "inactive"}

var employmentTypes = map[string]bool{
	"full_time": true,
	"part_time": true,
	"contract":  true,
	"intern":    true,
}

// applicationStatuses is the pipeline. The generic-write policy
// (entitypolicy "jobapplication") keeps hired action-only.
var applicationStatuses = []string{
	types.ApplicationApplied,
	types.ApplicationScreening,
	types.ApplicationInterview,
	types.ApplicationOffer,
	types.ApplicationHired,
	types.ApplicationRejected,
}

var jobPostingRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

var jobApplicationRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "candidate_name", Message: "candidate_name is required"},
	{Field: "candidate_email", Message: "candidate_email is required"},
	{Field: "job_posting_id", Message: "job_posting_id is required"},
}

// NormalizeJobPostingCreate validates job posting records on create.
func NormalizeJobPostingCreate(_ context.Context, data map[string]any) error {
	return normalizeJobPosting(data, false)
}

// NormalizeJobPostingUpdate validates partial job posting updates.
func NormalizeJobPostingUpdate(_ context.Context, data map[string]any) error {
	return normalizeJobPosting(data, true)
}

func normalizeJobPosting(data map[string]any, isUpdate bool) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, jobPostingRequiredStrings, isUpdate); err != nil {
		return err
	}
	entityplugin.NormalizeNullableStringCase(data, "employment_type", true)
	if et, ok := data["employment_type"].(string); ok && !employmentTypes[et] {
		return apperr.Validation("invalid employment_type")
	}
	for _, field := range []string{"salary_min", "salary_max"} {
		if s, ok := data[field].(string); ok && strings.TrimSpace(s) == "" {
			data[field] = nil
		}
		if err := entityplugin.NormalizeNonNegativeFloat(data, field); err != nil {
			return err
		}
	}
	if _, ok := data["currency"]; ok {
		if err := entityplugin.NormalizeCurrency(data, false); err != nil {
			return err
		}
	}
	for _, field := range []string{"department", "location", "posted_date", "closing_date"} {
		entityplugin.NormalizeNullableString(data, field)
	}
	if err := entityplugin.NormalizeDatePeriod(data, "posted_date", "closing_date"); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{
		Allowed: jobPostingStatuses, Default: "draft", Message: "invalid job posting status",
	}, isUpdate)
}

// checkJobPostingRanges validates the cross-field rules on the full record
// (a partial update may change only one side of a range).
func checkJobPostingRanges(data map[string]any) error {
	if err := entityplugin.NormalizeDatePeriod(data, "posted_date", "closing_date"); err != nil {
		return err
	}
	lo, loOK := conv.AsFloat64(data["salary_min"])
	hi, hiOK := conv.AsFloat64(data["salary_max"])
	if data["salary_min"] != nil && data["salary_max"] != nil && loOK && hiOK && lo > hi {
		return apperr.Validation("salary from cannot be more than salary to")
	}
	return nil
}

// NormalizeJobApplicationCreate validates a new application.
func NormalizeJobApplicationCreate(_ context.Context, data map[string]any) error {
	return normalizeJobApplication(data, false)
}

// NormalizeJobApplicationUpdate validates a partial application update.
func NormalizeJobApplicationUpdate(_ context.Context, data map[string]any) error {
	return normalizeJobApplication(data, true)
}

func normalizeJobApplication(data map[string]any, isUpdate bool) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, jobApplicationRequiredStrings, isUpdate); err != nil {
		return err
	}
	if raw, ok := data["candidate_email"]; ok {
		email := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email {
			return apperr.Validation("candidate_email must be a valid email address")
		}
		data["candidate_email"] = email
	}
	entityplugin.NormalizeNullableString(data, "resume_url")
	if raw, ok := data["resume_url"].(string); ok {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return apperr.Validation("resume_url must be an http(s) link")
		}
	}
	if err := entityplugin.NormalizeDatePeriod(data, "applied_date", "applied_date"); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "applied_date")
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{
		Allowed: applicationStatuses, Default: types.ApplicationApplied, Message: "invalid job application status",
	}, isUpdate); err != nil {
		return err
	}
	if !isUpdate && !strings.EqualFold(conv.AsString(data["status"]), types.ApplicationApplied) {
		return apperr.Validation("a job application must be created as applied")
	}
	return nil
}
