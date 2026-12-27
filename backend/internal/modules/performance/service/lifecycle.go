package service

import (
	"context"
	"maps"
	"strings"

	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const reviewResource = "performancereview"

// RegisterFunctions wires the performance review lifecycle functions.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	// byID is a function that takes a review and nothing else.
	byID := func(move func(context.Context, map[string]any) (any, error)) func(context.Context, functions.LifecycleRequest) (any, error) {
		return func(ctx context.Context, req functions.LifecycleRequest) (any, error) {
			return move(ctx, map[string]any{"id": req.ID})
		}
	}
	functions.RegisterTyped(registry, performancetypes.FnSubmitPerformanceReview, byID(svc.SubmitReview),
		functions.WithPermission(reviewResource, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "performanceReview"}))
	functions.RegisterTyped(registry, performancetypes.FnApprovePerformanceReview, byID(svc.ApproveReview),
		functions.WithPermission(reviewResource, plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "performanceReview"}))
	functions.RegisterTyped(registry, performancetypes.FnRejectPerformanceReview, svc.RejectReview,
		functions.WithPermission(reviewResource, plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "performanceReview", ReasonKey: "reason", ReasonRequired: true}))
	// Self-service: the reviewee reads and acknowledges their own reviews,
	// which needs no review permission (AcknowledgeReview checks the caller
	// is the reviewee; GetMyReviews lists only the caller's).
	functions.RegisterTyped(registry, performancetypes.FnAcknowledgePerformanceReview, byID(svc.AcknowledgeReview),
		functions.WithAllowAll(), functions.WithRecord(performancetypes.EntityPerformanceReview, "id"))
	functions.RegisterMapFunc(registry, performancetypes.FnGetMyReviews, svc.GetMyReviews,
		functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterMapFunc(registry, performancetypes.FnGetPerformanceReviewActor, svc.GetReviewActor,
		functions.WithPermission(reviewResource, plugincaps.ActionView), functions.WithReadOnly())
}

// SubmitReview sends a draft review for approval. Only its reviewer (or an
// approver) submits it, never the reviewee, and it must carry a score.
// Payload: {id}.
func (s *Service) SubmitReview(ctx context.Context, payload map[string]any) (any, error) {
	return s.transition(ctx, payload, func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		if conv.AsString(row["status"]) != "draft" {
			return nil, apperr.Validation("only a draft review can be submitted")
		}
		if err := s.requireReviewWriter(ctx, port, row, "submit"); err != nil {
			return nil, err
		}
		if row["overall_score"] == nil {
			return nil, apperr.Validation("rate the review (overall_score 1 to 5) before submitting it")
		}
		now := s.deps.Now(ctx).UTC()
		patch := map[string]any{"status": "submitted", "submitted_at": now, "rejection_reason": nil}
		if row["review_date"] == nil {
			// The company's day, not the server's (UTC).
			patch["review_date"] = companyday.TodayString(ctx, port, tenant.FromContext(ctx).CompanyID, now)
		}
		return patch, nil
	})
}

// ApproveReview approves a submitted review; neither the reviewee nor the
// reviewer who wrote it may approve it. Payload: {id}.
func (s *Service) ApproveReview(ctx context.Context, payload map[string]any) (any, error) {
	return s.transition(ctx, payload, func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		if conv.AsString(row["status"]) != "submitted" {
			return nil, apperr.Validation("only a submitted review can be approved")
		}
		caller, err := reviewActor(ctx, port, row, "approve")
		if err != nil {
			return nil, err
		}
		if caller != "" && caller == conv.AsString(row["reviewer_id"]) {
			return nil, apperr.Forbidden("the reviewer cannot approve their own review; another approver must")
		}
		return map[string]any{
			"status":         "approved",
			"approved_at":    s.deps.Now(ctx).UTC(),
			"approved_by_id": tenant.FromContext(ctx).UserID,
		}, nil
	})
}

// RejectReview sends a submitted review back to draft with the approver's
// reason. Payload: {id, reason}.
func (s *Service) RejectReview(ctx context.Context, req entityplugin.RejectionRequest) (any, error) {
	id, reason, err := req.Parse()
	if err != nil {
		return nil, err
	}
	return s.transition(ctx, map[string]any{"id": id}, func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		if conv.AsString(row["status"]) != "submitted" {
			return nil, apperr.Validation("only a submitted review can be sent back")
		}
		if _, err := reviewActor(ctx, port, row, "send back"); err != nil {
			return nil, err
		}
		return map[string]any{"status": "draft", "submitted_at": nil, "rejection_reason": reason}, nil
	})
}

// AcknowledgeReview records that the reviewee has read their approved
// review. Anyone may call it, so the caller is checked first: nobody else
// learns anything of the review. Payload: {id}.
func (s *Service) AcknowledgeReview(ctx context.Context, payload map[string]any) (any, error) {
	return s.transition(ctx, payload, func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error) {
		caller, err := callerEmployeeID(ctx, port)
		if err != nil {
			return nil, err
		}
		if caller == "" || caller != conv.AsString(row["employee_id"]) {
			return nil, apperr.Forbidden("only the reviewed employee can acknowledge this review")
		}
		if conv.AsString(row["status"]) != "approved" {
			return nil, apperr.Validation("only an approved review can be acknowledged")
		}
		return map[string]any{"status": "acknowledged", "acknowledged_at": s.deps.Now(ctx).UTC()}, nil
	})
}

func (s *Service) transition(
	ctx context.Context,
	payload map[string]any,
	next func(ctx context.Context, port plugincaps.CRUDPort, row map[string]any) (map[string]any, error),
) (any, error) {
	id := strings.TrimSpace(conv.AsString(payload["id"]))
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	var out map[string]any
	err := entityplugin.WithLockedRow(ctx, s.deps, performancetypes.EntityPerformanceReview, id, func(ctx context.Context, row map[string]any) error {
		port := s.deps.CRUD
		patch, err := next(ctx, port, row)
		if err != nil {
			return err
		}
		before := maps.Clone(row)
		out, err = port.Update(ctx, performancetypes.EntityPerformanceReview, id, patch)
		if err != nil {
			return err
		}
		// The raw port publishes nothing: the status move is the record change
		// (entity.status_changed) a workflow starts on.
		return crud.PublishStatusChange(ctx, performancetypes.EntityPerformanceReview, id, before, statusWritten(out, patch))
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// statusWritten is the row as written: what the port handed back, or the
// patch when it handed back nothing.
func statusWritten(written, patch map[string]any) map[string]any {
	if written != nil {
		return written
	}
	return patch
}
