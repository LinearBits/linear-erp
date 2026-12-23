package service

import (
	"context"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// rmaRequestFrozenFields say whose return was decided and why. They cannot
// change once the request is approved or rejected.
var rmaRequestFrozenFields = []string{"customer_id", "customer_name", "reason"}

// refuseOwnRmaDecision: the person who raised a request does not approve or
// reject it, unless they are the only one who could.
func (s *Service) refuseOwnRmaDecision(ctx context.Context, data map[string]any, verb string) error {
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	creator := strings.TrimSpace(conv.AsString(data["created_by_id"]))
	if userID != "" && userID == creator {
		alone, err := entityplugin.SoleReviewer(ctx, entityplugin.Reviewers{Authz: s.authz, Resource: "rmarequest", Action: plugincaps.ActionEdit})
		if err != nil || alone {
			return err
		}
		return apperr.Forbidden("you raised this RMA request, so someone else must " + verb + " it")
	}
	return nil
}

// guardDecidedRequestHeader refuses an edit of what a decided request
// returns: its customer and reason are what was approved or rejected.
func (s *Service) guardDecidedRequestHeader(ctx context.Context, id string, data map[string]any) error {
	touched := false
	for _, f := range rmaRequestFrozenFields {
		if _, ok := data[f]; ok {
			touched = true
			break
		}
	}
	if !touched || strings.TrimSpace(id) == "" {
		return nil
	}
	stored, err := s.deps.CRUD.Get(ctx, rmatypes.EntityRmaRequest, id)
	if err != nil || stored == nil {
		return err
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	if !decidedRmaStatuses[status] {
		return nil
	}
	for _, f := range rmaRequestFrozenFields {
		patched, ok := data[f]
		if !ok {
			continue
		}
		if strings.TrimSpace(conv.AsString(patched)) != strings.TrimSpace(conv.AsString(stored[f])) {
			return apperr.Conflict(strings.ReplaceAll(f, "_", " ") + " of an RMA request cannot change once it is " + status)
		}
	}
	return nil
}
