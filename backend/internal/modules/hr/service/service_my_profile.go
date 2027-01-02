package service

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/defaultimage"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxProfilePhoneLen = 32
	maxProfileNameLen  = 200
	maxProfilePhotoLen = 2048
)

// myProfileFields are the employee columns of the self-service profile. An
// Employee list carries only its lean columns unless asked: without these the
// profile's phone, job title, emergency contact and photo always read empty.
var myProfileFields = []string{
	"id", "user_id", "company_id", "full_name", "email", "phone", "badge_id", "employee_number",
	"job_title", "emergency_contact_name", "emergency_contact_phone", "photo_url",
}

// ownEmployee is the caller's employee row in the current company (its
// profile columns), resolved from the signed-in user's id (never from the
// request); nil when the user is not linked to an employee there.
func (s *DefaultService) ownEmployee(ctx context.Context) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || scope.CompanyID == "" {
		return nil, apperr.Forbidden("this requires a signed-in user in a company")
	}
	rows, _, err := s.employees.List(ctx, map[string]any{
		"user_id": scope.UserID, "company_id": scope.CompanyID, "tenant_id": scope.TenantID,
		"__fields": myProfileFields,
	}, 2, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if conv.AsString(row["user_id"]) == scope.UserID && conv.AsString(row["company_id"]) == scope.CompanyID {
			return row, nil
		}
	}
	scopedID := strings.TrimSpace(scope.EmployeeID)
	if scopedID == "" {
		return nil, nil
	}
	row, err := s.employees.Get(ctx, scopedID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if row == nil || conv.ToBool(row["archived"]) ||
		conv.AsString(row["company_id"]) != scope.CompanyID ||
		conv.AsString(row["tenant_id"]) != scope.TenantID {
		return nil, nil
	}
	if linkedUser := strings.TrimSpace(conv.AsString(row["user_id"])); linkedUser != "" && linkedUser != scope.UserID {
		return nil, nil
	}
	return row, nil
}

func toMyEmployeeProfile(row map[string]any) *types.MyEmployeeProfile {
	return &types.MyEmployeeProfile{
		ID:                    conv.AsString(row["id"]),
		FullName:              conv.AsString(row["full_name"]),
		Email:                 conv.AsString(row["email"]),
		Phone:                 conv.AsString(row["phone"]),
		BadgeID:               conv.AsString(row["badge_id"]),
		EmployeeNumber:        conv.AsString(row["employee_number"]),
		JobTitle:              conv.AsString(row["job_title"]),
		EmergencyContactName:  conv.AsString(row["emergency_contact_name"]),
		EmergencyContactPhone: conv.AsString(row["emergency_contact_phone"]),
		PhotoURL:              conv.AsString(row["photo_url"]),
	}
}

// GetMyEmployeeProfile returns the caller's own employee record in the current
// company, or a null employee when the user has none there.
func (s *DefaultService) GetMyEmployeeProfile(ctx context.Context, _ types.GetMyEmployeeProfileRequest) (*types.MyEmployeeProfileResponse, error) {
	row, err := s.ownEmployee(ctx)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return &types.MyEmployeeProfileResponse{}, nil
	}
	return &types.MyEmployeeProfileResponse{Employee: toMyEmployeeProfile(row)}, nil
}

// UpdateMyEmployeeProfile writes the caller's self-service contact fields on
// their own employee record; everything else on it is HR's to change.
func (s *DefaultService) UpdateMyEmployeeProfile(ctx context.Context, req types.UpdateMyEmployeeProfileRequest) (*types.MyEmployeeProfile, error) {
	patch, err := myProfilePatch(req)
	if err != nil {
		return nil, err
	}
	row, err := s.ownEmployee(ctx)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.Validation("your user is not linked to an employee record in this company")
	}
	updated, err := s.employees.Update(ctx, conv.AsString(row["id"]), patch)
	if err != nil {
		return nil, err
	}
	return toMyEmployeeProfile(updated), nil
}

// myProfilePatch validates the request into the column patch; an empty value
// clears the column.
func myProfilePatch(req types.UpdateMyEmployeeProfileRequest) (map[string]any, error) {
	patch := map[string]any{}
	set := func(column string, raw *string, check func(string) error) error {
		if raw == nil {
			return nil
		}
		value := strings.TrimSpace(*raw)
		if value == "" {
			patch[column] = ""
			return nil
		}
		if err := check(value); err != nil {
			return err
		}
		patch[column] = value
		return nil
	}
	if err := set("phone", req.Phone, phoneCheck("phone", "Phone")); err != nil {
		return nil, err
	}
	if err := set("emergency_contact_name", req.EmergencyContactName, func(v string) error {
		if utf8.RuneCountInString(v) > maxProfileNameLen {
			return apperr.Validation("Emergency contact name must be at most 200 characters").
				WithDetails(map[string]any{"field": "emergency_contact_name", "reason": "too_long"})
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := set("emergency_contact_phone", req.EmergencyContactPhone, phoneCheck("emergency_contact_phone", "Emergency contact phone")); err != nil {
		return nil, err
	}
	if err := set("photo_url", req.PhotoURL, checkPhotoURL); err != nil {
		return nil, err
	}
	if len(patch) == 0 {
		return nil, apperr.Validation("nothing to update: send phone, emergency_contact_name, emergency_contact_phone or photo_url")
	}
	return patch, nil
}

// phoneCheck validates a phone the person typed. The message names the field
// as the form labels it (not the column), and the details carry the field so
// the form can show it under the right input.
func phoneCheck(field, label string) func(string) error {
	refuse := func(problem, reason string) error {
		return apperr.Validation(label + " " + problem).WithDetails(map[string]any{"field": field, "reason": reason})
	}
	return func(v string) error {
		if len(v) > maxProfilePhoneLen {
			return refuse("must be at most 32 characters", "too_long")
		}
		digits := 0
		for _, r := range v {
			switch {
			case r >= '0' && r <= '9':
				digits++
			case r == '+' || r == '-' || r == '(' || r == ')' || r == '.' || r == ' ':
			default:
				return refuse("may contain only digits, spaces and + - ( ) .", "invalid_phone")
			}
		}
		if digits < 3 {
			return refuse("must contain at least 3 digits", "invalid_phone")
		}
		return nil
	}
}

// checkPhotoURL accepts an uploaded file URL (absolute http(s) or a
// same-origin path), a picker icon ("icon:<name>") or a built-in image
// ("default:avatar/person-03").
func checkPhotoURL(v string) error {
	if len(v) > maxProfilePhotoLen {
		return apperr.Validation("photo_url must be at most 2048 characters")
	}
	for _, r := range v {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return apperr.Validation("photo_url must not contain spaces")
		}
	}
	lower := strings.ToLower(v)
	switch {
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		return nil
	case strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//"):
		return nil
	case strings.HasPrefix(v, "icon:") && len(v) > len("icon:") && len(v) <= 64:
		return nil
	case defaultimage.Valid(v):
		return nil
	}
	return apperr.Validation("photo_url must be an uploaded image URL")
}
