package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	enquiryEntity   = "CustomerEnquiry"
	enquiryResource = "customerenquiry"

	enquiryNew       = "new"
	enquiryContacted = "contacted"
	enquiryQuoted    = "quoted"
	enquiryWon       = "won"
	enquiryLost      = "lost"

	maxEnquiryValue = 1e12
)

var enquirySources = map[string]bool{
	"walk_in": true, "phone": true, "website": true, "message": true, "referral": true, "event": true, "other": true,
}

// enquiryServerFields are written by the enquiry's own actions only.
var enquiryServerFields = []string{"lost_reason", "closed_at", "quotation_id", "quotation_number"}

type enquiryHooks struct {
	deps  pluginkit.ServiceDeps
	users func(context.Context) (plugincaps.UserLookupPort, bool, error)
}

func newEnquiryService(deps pluginkit.ServiceDeps) crud.Service {
	h := enquiryHooks{deps: deps, users: func(ctx context.Context) (plugincaps.UserLookupPort, bool, error) {
		return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.UserLookupCapability)
	}}
	cfg := crud.EntityConfigFor(enquiryEntity, "customers")
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if owner, given := data["owner_id"]; !given || strings.TrimSpace(conv.AsString(owner)) == "" {
			data["owner_id"] = tenant.FromContext(ctx).UserID
		}
		if err := h.prepare(ctx, data); err != nil {
			return err
		}
		return someoneAsked(data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, patch map[string]any) error {
		stored, err := h.deps.CRUD.Get(ctx, enquiryEntity, id)
		if err != nil {
			return err
		}
		if status := conv.AsString(stored["status"]); status == enquiryWon || status == enquiryLost {
			return apperr.Conflict("this enquiry is " + status + "; open it again to change it")
		}
		if err := h.prepare(ctx, patch); err != nil {
			return err
		}
		return someoneAsked(merged(stored, patch))
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

func merged(stored, patch map[string]any) map[string]any {
	out := make(map[string]any, len(stored)+len(patch))
	for _, m := range []map[string]any{stored, patch} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func someoneAsked(data map[string]any) error {
	for _, field := range []string{"person_name", "organisation", "customer_id"} {
		if strings.TrimSpace(conv.AsString(data[field])) != "" {
			return nil
		}
	}
	return apperr.Validation("say who asked: a name, a business or a customer").WithDetails(map[string]any{"field": "person_name"})
}

func (h enquiryHooks) prepare(ctx context.Context, data map[string]any) error {
	for _, field := range enquiryServerFields {
		delete(data, field)
	}
	for _, field := range []string{"title", "person_name", "organisation", "phone", "next_step"} {
		value, sent := data[field]
		if !sent {
			continue
		}
		line := mailqueue.SingleLine(conv.AsString(value))
		if len([]rune(line)) > maxContactText {
			return apperr.Validation(strings.ReplaceAll(field, "_", " ") + " is too long").WithDetails(map[string]any{"field": field})
		}
		data[field] = line
	}
	if title, sent := data["title"]; sent && title == "" {
		return apperr.Validation("say what they asked for").WithDetails(map[string]any{"field": "title"})
	}
	if email, sent := data["email"]; sent {
		address := strings.ToLower(strings.TrimSpace(conv.AsString(email)))
		if address != "" && mailqueue.ValidAddress(address) == "" {
			return apperr.Validation("enter a valid email address").WithDetails(map[string]any{"field": "email"})
		}
		data["email"] = address
	}
	if source, sent := data["source"]; sent {
		key := strings.ToLower(strings.TrimSpace(conv.AsString(source)))
		if key == "" {
			key = "other"
		}
		if !enquirySources[key] {
			return apperr.Validation("choose how they reached you").WithDetails(map[string]any{"field": "source"})
		}
		data["source"] = key
	}
	if err := h.prepareValue(data); err != nil {
		return err
	}
	if err := prepareDay(data, "next_step_on"); err != nil {
		return err
	}
	if err := h.checkCustomer(ctx, data); err != nil {
		return err
	}
	return h.checkOwner(ctx, data)
}

func (h enquiryHooks) prepareValue(data map[string]any) error {
	raw, sent := data["expected_value"]
	if !sent {
		return nil
	}
	if text, isText := raw.(string); raw == nil || (isText && strings.TrimSpace(text) == "") {
		data["expected_value"] = nil
		return nil
	}
	value, ok := conv.AsFloat64(raw)
	if !ok || value < 0 || value > maxEnquiryValue {
		return apperr.Validation("the value must be a number of zero or more").WithDetails(map[string]any{"field": "expected_value"})
	}
	return nil
}

func prepareDay(data map[string]any, field string) error {
	raw, sent := data[field]
	if !sent {
		return nil
	}
	value := strings.TrimSpace(conv.AsString(raw))
	if value == "" {
		data[field] = nil
		return nil
	}
	day, err := conv.ParseDate(value)
	if err != nil {
		return apperr.Validation(strings.ReplaceAll(field, "_", " ") + " must be a date").WithDetails(map[string]any{"field": field})
	}
	data[field] = day.Format(time.DateOnly)
	return nil
}

func (h enquiryHooks) checkCustomer(ctx context.Context, data map[string]any) error {
	raw, sent := data["customer_id"]
	if !sent {
		return nil
	}
	id := strings.TrimSpace(conv.AsString(raw))
	if id == "" {
		data["customer_id"] = nil
		return nil
	}
	row, err := h.deps.CRUD.Get(ctx, customerEntity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if row == nil || conv.AsString(row["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return apperr.Validation("choose a customer of this company").WithDetails(map[string]any{"field": "customer_id"})
	}
	data["customer_id"] = id
	return nil
}

// checkOwner makes sure the person who answers works in the company.
func (h enquiryHooks) checkOwner(ctx context.Context, data map[string]any) error {
	raw, sent := data["owner_id"]
	if !sent {
		return nil
	}
	id := strings.TrimSpace(conv.AsString(raw))
	if id == "" {
		data["owner_id"] = nil
		return nil
	}
	data["owner_id"] = id
	scope := tenant.FromContext(ctx)
	if id == scope.UserID {
		return nil
	}
	users, on, err := h.users(ctx)
	if err != nil || !on {
		return err
	}
	roles, err := users.GetRolesForCompany(ctx, id, scope.CompanyID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if len(roles) == 0 {
		return apperr.Validation("choose someone who works in this company").WithDetails(map[string]any{"field": "owner_id"})
	}
	return nil
}
