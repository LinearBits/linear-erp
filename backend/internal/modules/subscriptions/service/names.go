package service

import (
	"context"
	"strings"

	subscriptionstypes "github.com/LinearBits/linear-erp/internal/modules/subscriptions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// NormalizeCreate validates a new subscription and names its customer and plan.
func (s *Service) NormalizeCreate(ctx context.Context, data map[string]any) error {
	if err := NormalizeCustomerSubscriptionCreate(ctx, data); err != nil {
		return err
	}
	return s.fillNames(ctx, data, nil)
}

// NormalizeUpdate validates a subscription patch and renames a customer or
// plan the patch changes.
func (s *Service) NormalizeUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := NormalizeCustomerSubscriptionUpdate(ctx, data); err != nil {
		return err
	}
	if _, customer := data["customer_id"]; !customer {
		if _, plan := data["plan_id"]; !plan {
			return nil
		}
	}
	stored, err := s.deps.CRUD.Get(ctx, subscriptionstypes.EntityCustomerSubscription, id)
	if err != nil {
		return err
	}
	return s.fillNames(ctx, data, stored)
}

// subscriptionRefNames are the names a subscription keeps of the records it
// picks: the list and the overview read customer_name and plan_name, the
// renewal invoice plan_name, and the form only picks the customer and the plan.
var subscriptionRefNames = []struct {
	idField, nameField, entity string
	name                       func(map[string]any) string
}{
	{"customer_id", "customer_name", "Customer", func(r map[string]any) string {
		if name := strings.TrimSpace(conv.AsString(r["full_name"])); name != "" {
			return name
		}
		return strings.TrimSpace(conv.AsString(r["first_name"]) + " " + conv.AsString(r["last_name"]))
	}},
	{"plan_id", "plan_name", subscriptionstypes.EntitySubscriptionPlan, func(r map[string]any) string {
		return strings.TrimSpace(conv.AsString(r["name"]))
	}},
}

// fillNames gives data the name of a customer or plan it picks, unless it
// types its own. stored is the subscription before an update (nil on create):
// a pick that did not change keeps the name it has, and a changed pick whose
// name the form sent back unchanged takes the new record's name.
func (s *Service) fillNames(ctx context.Context, data, stored map[string]any) error {
	for _, ref := range subscriptionRefNames {
		raw, picked := data[ref.idField]
		id := strings.TrimSpace(conv.AsString(raw))
		if !picked || id == "" {
			continue
		}
		typed := strings.TrimSpace(conv.AsString(data[ref.nameField]))
		storedName := strings.TrimSpace(conv.AsString(stored[ref.nameField]))
		if stored != nil && strings.TrimSpace(conv.AsString(stored[ref.idField])) == id {
			if typed != "" || storedName != "" {
				continue
			}
		} else if typed != "" && typed != storedName {
			continue
		}
		record, err := s.deps.CRUD.Get(ctx, ref.entity, id)
		if apperr.IsNotFound(err) {
			// The reference checks refuse a record of another company.
			continue
		}
		if err != nil {
			return err
		}
		if name := ref.name(record); name != "" {
			data[ref.nameField] = name
		}
	}
	return nil
}
