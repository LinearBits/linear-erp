package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *EntityHandler) handleLifecyclePolicy(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	strategy := entitypolicy.DeleteStrategyFor(entity)
	canDelete := (strategy == entitypolicy.DeleteHard || strategy == entitypolicy.DeleteSoft) && !isReadOnlyEntity(entity)
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"can_delete": canDelete,
		"archivable": h.isArchivableEntity(entity),
		"voidable":   h.isVoidableEntity(entity),
	})
}

func (h *EntityHandler) isArchivableEntity(entity string) bool {
	if !entitypolicy.IsArchivable(entity) || isReadOnlyEntity(entity) {
		return false
	}
	if h.registry != nil {
		if svc := h.registry.Get(entity); svc != nil {
			type Configurable interface{ Config() crud.EntityConfig }
			if c, ok := svc.(Configurable); ok && !c.Config().Archivable {
				return false
			}
		}
	}
	return true
}

func (h *EntityHandler) isVoidableEntity(entity string) bool {
	if !entitypolicy.IsVoidable(entity) || isReadOnlyEntity(entity) {
		return false
	}
	if h.registry != nil {
		if svc := h.registry.Get(entity); svc != nil {
			type Configurable interface{ Config() crud.EntityConfig }
			if c, ok := svc.(Configurable); ok && !c.Config().Voidable {
				return false
			}
		}
	}
	return true
}

func isReadOnlyEntity(entity string) bool {
	def, ok := entityregistry.Get(entity)
	return ok && def.ReadOnly
}

func (h *EntityHandler) handleArchive(w http.ResponseWriter, r *http.Request) {
	h.runArchiveAction(w, r, true)
}

func (h *EntityHandler) handleRestore(w http.ResponseWriter, r *http.Request) {
	h.runArchiveAction(w, r, false)
}

// runArchiveAction archives (archive=true) or restores a record under its row
// lock. Archiving hides a record like a delete, so it may only take a record
// no workflow action has moved yet.
func (h *EntityHandler) runArchiveAction(w http.ResponseWriter, r *http.Request, archive bool) {
	ctx := r.Context()
	entity := chi.URLParam(r, "entityName")
	id := chi.URLParam(r, "id")
	if id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}
	if !h.isArchivableEntity(entity) {
		platformhttp.RespondError(w, r, apperr.Conflict("this entity type does not support archival"))
		return
	}
	svc := h.getService(entity)
	err := h.runInTx(ctx, func(ctx context.Context) error {
		if err := h.lockForGenericWrite(ctx, entity, []string{id}); err != nil {
			return err
		}
		data, err := svc.Get(ctx, id)
		if err != nil {
			return err
		}
		// Scope first: a record outside the caller's scope must not reveal
		// its archive state through a 409.
		if !h.access().InScopeFor(ctx, entity, data, plugincaps.ActionEdit) {
			return apperr.Forbidden("record outside data scope")
		}
		if conv.ToBool(data["archived"]) == archive {
			if archive {
				return apperr.Conflict("entity is already archived")
			}
			return apperr.Conflict("entity is not archived")
		}
		if archive {
			if err := entitypolicy.CheckGenericArchive(entity, data); err != nil {
				return err
			}
		}
		if archive {
			_, err = svc.Archive(ctx, id)
		} else {
			_, err = svc.Restore(ctx, id)
		}
		return err
	})
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if archive {
		h.writeAudit(ctx, entity, id, "archive")
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"archived": true})
		return
	}
	h.writeAudit(ctx, entity, id, "restore")
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"restored": true})
}

func (h *EntityHandler) handleVoid(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entity := chi.URLParam(r, "entityName")
	id := chi.URLParam(r, "id")
	if id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}
	if !h.isVoidableEntity(entity) {
		platformhttp.RespondError(w, r, apperr.Conflict("this entity type does not support voiding"))
		return
	}
	svc := h.getService(entity)
	err := h.runInTx(ctx, func(ctx context.Context) error {
		if err := h.lockForGenericWrite(ctx, entity, []string{id}); err != nil {
			return err
		}
		data, err := svc.Get(ctx, id)
		if err != nil {
			return err
		}
		if !h.access().InScopeFor(ctx, entity, data, plugincaps.ActionEdit) {
			return apperr.Forbidden("record outside data scope")
		}
		if strings.EqualFold(strings.TrimSpace(crud.Stringify(data["status"])), "voided") {
			return apperr.Conflict("entity is already voided")
		}
		// Voiding writes status=voided: like a delete, it may only take a
		// record no workflow action has moved yet (cancel or reverse the rest).
		if err := entitypolicy.CheckGenericDelete(entity, data); err != nil {
			return err
		}
		_, err = svc.Void(ctx, id)
		return err
	})
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	h.writeAudit(ctx, entity, id, "void")
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"voided": true})
}
