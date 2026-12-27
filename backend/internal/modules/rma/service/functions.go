package service

import (
	"context"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type rejectRmaRequestPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires the RMA request lifecycle into the platform function
// registry. A persisted request transitions from its stored status with the
// row locked, so a concurrent approve and reject cannot both apply; the
// update emits the RMA status events through the outbox.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "submitRmaRequest", "rmaRequest",
		"rmarequest", plugincaps.ActionEdit, svc.deps, svc.SubmitRmaRequest)
	functions.RegisterMapLifecycleLocked(registry, "approveRmaRequest", "rmaRequest",
		"rmarequest", plugincaps.ActionEdit, svc.deps, svc.ApproveRmaRequest)
	functions.RegisterTyped(registry, "rejectRmaRequest",
		func(ctx context.Context, req rejectRmaRequestPayload) (map[string]any, error) {
			return persistRmaRequestAction(ctx, svc, "rejectRmaRequest", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.RejectRmaRequest(ctx, data, req.Reason)
				})
		},
		functions.WithPermission("rmarequest", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "rmaRequest", ReasonKey: "reason", ReasonRequired: true}),
	)
	edit := functions.WithPermission("rmarequest", plugincaps.ActionEdit)
	record := func(verb, reasonKey string) functions.RegistryOption {
		return functions.WithLifecycle(functions.Lifecycle{Entity: "rmaRequest", Verb: verb, ReasonKey: reasonKey, ReasonRequired: reasonKey != ""})
	}
	// The sale or invoice itself is shown to whoever may see it (the sales app
	// checks that), and settling needs the rights of the documents it makes.
	functions.RegisterTyped(registry, "getRmaSource", svc.GetRmaSource,
		functions.WithPermission("rmarequest", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "createRmaFromDocument", svc.CreateFromDocument,
		functions.WithPermission("rmarequest", plugincaps.ActionCreate), functions.WithoutRecord())
	functions.RegisterTyped(registry, "linkRmaDocument", svc.LinkDocument, edit)
	functions.RegisterTyped(registry, "receiveRmaRequest", svc.Receive, edit)
	functions.RegisterTyped(registry, "settleRmaRequest", svc.Settle, edit)
	functions.RegisterTyped(registry, "closeRmaRequest", svc.Close, edit, record("close", "reason"))
	functions.RegisterTyped(registry, "reopenRmaRequest", svc.Reopen, edit, record("reopen", "reason"))
}

func persistRmaRequestAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	// Persist through the registered entity service so NormalizeRmaRequestUpdate
	// runs on the patch. Passing the CRUD port would skip that normalizer.
	key := strings.ToLower(strings.TrimSpace(action))
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    rmatypes.EntityRmaRequest,
		DefaultAction: key,
		Actions:       map[string]crud.ActionFunc{key: fn},
	}, id, key)
}
