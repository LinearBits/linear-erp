package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *EntityHandler) handleGet(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	id := chi.URLParam(r, "id")

	ctx, span := observability.StartSpan(r.Context(), "entity.get")
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity), attribute.String("entity.id", id))
	r = r.WithContext(ctx)

	if strings.TrimSpace(id) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}

	item, err := h.access().Get(r.Context(), entity, id)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	etag := entityItemETag(r.Context(), entity, id, item)
	if etag != "" {
		w.Header().Set("ETag", etag)
		if clientETagMatches(r.Header.Get("If-None-Match"), etag) {
			h.respondEntityNotModified(w, etag)
			return
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, item)
}

func (h *EntityHandler) handleCreate(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)

	ctx, span := observability.StartSpan(r.Context(), "entity.create")
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity))
	r = r.WithContext(ctx)

	var data map[string]any
	if err := decodeJSONStrict(r, &data); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	item, err := h.access().Create(r.Context(), entity, data)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if loc := entityResourceLocation(r, entity, item); loc != "" {
		w.Header().Set("Location", loc)
	}
	platformhttp.RespondJSON(w, http.StatusCreated, item)
}

// checkWrittenRow refuses a create or update (action) whose resulting row falls
// outside the caller's data scope; returned inside the write transaction, it
// rolls the write back.
func (h *EntityHandler) checkWrittenRow(ctx context.Context, entity string, row map[string]any, action string) error {
	return h.access().CheckWrittenRow(ctx, entity, row, action)
}

// readable removes the fields the caller may not read from a written row.
func (h *EntityHandler) readable(ctx context.Context, entity string, row map[string]any) map[string]any {
	return h.access().Readable(ctx, entity, row)
}

func (h *EntityHandler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	id := chi.URLParam(r, "id")

	ctx, span := observability.StartSpan(r.Context(), "entity.update")
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity), attribute.String("entity.id", id))
	r = r.WithContext(ctx)

	if strings.TrimSpace(id) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}

	var data map[string]any
	if err := decodeJSONStrict(r, &data); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// If-Match (the ETag of the copy the caller edited) makes the save refuse
	// with 412 when someone else saved the record in between.
	var current func(existing map[string]any) bool
	if ifMatch := strings.TrimSpace(r.Header.Get("If-Match")); ifMatch != "" && ifMatch != "*" {
		current = func(existing map[string]any) bool {
			return clientETagMatches(ifMatch, entityItemETag(r.Context(), entity, id, h.readable(r.Context(), entity, existing)))
		}
	}
	// The web app reads lists cross-origin and cannot see ETag there: it names the
	// version it edited as the row's updated_at instead. Same check, same 412.
	expected, hasExpected, err := takeExpectedUpdatedAt(data)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if hasExpected && current == nil {
		current = func(existing map[string]any) bool {
			return updatedAtUnchanged(existing["updated_at"], expected)
		}
	}
	item, err := h.access().UpdateIf(r.Context(), entity, id, data, current)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if etag := entityItemETag(r.Context(), entity, id, item); etag != "" {
		w.Header().Set("ETag", etag)
	}
	platformhttp.RespondJSON(w, http.StatusOK, item)
}

func (h *EntityHandler) handleListRevisions(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}

	svc := h.getService(entity)
	parent, err := svc.Get(r.Context(), id)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if !h.access().InScope(r.Context(), entity, parent) {
		platformhttp.RespondError(w, r, apperr.Forbidden("record outside data scope"))
		return
	}

	revisions, total, err := svc.ListRevisions(
		r.Context(), map[string]any{"entity_id": id}, 100, 0,
	)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// A snapshot is the whole row: it gets the same field redaction as a read
	// of the record (e.g. an employee's pay and bank details).
	for i := range revisions {
		revisions[i].PreviousData = h.readableSnapshot(r.Context(), entity, revisions[i].PreviousData)
		revisions[i].NewData = h.readableSnapshot(r.Context(), entity, revisions[i].NewData)
		// Naming a hidden field as changed tells the reader that (and when)
		// it changed: the list gets the same rule as the snapshots.
		revisions[i].ChangedFields = h.readableChangedFields(r.Context(), entity, parent, revisions[i].ChangedFields)
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"items": revisions,
		"total": total,
	})
}

// readableChangedFields keeps the changed-field names the caller may read on
// the revised record.
func (h *EntityHandler) readableChangedFields(ctx context.Context, entity string, record map[string]any, fields []string) []string {
	if len(fields) == 0 {
		return fields
	}
	names := make([]any, len(fields))
	for i, field := range fields {
		names[i] = field
	}
	identity := map[string]any{"id": record["id"], "user_id": record["user_id"]}
	out := make([]string, 0, len(fields))
	for _, name := range h.access().ReadableFieldNames(ctx, entity, identity, names) {
		out = append(out, name.(string))
	}
	return out
}

// readableSnapshot removes the fields the caller may not read from a revision
// snapshot. A snapshot that is not a JSON object is dropped.
func (h *EntityHandler) readableSnapshot(ctx context.Context, entity string, snapshot json.RawMessage) json.RawMessage {
	if len(snapshot) == 0 {
		return snapshot
	}
	var row map[string]any
	dec := json.NewDecoder(bytes.NewReader(snapshot))
	dec.UseNumber() // keep number literals as stored
	if err := dec.Decode(&row); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "http.entity.revision_snapshot.decode_failed",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.EntityHandler.readableSnapshot"),
			slog.String(logging.FieldFailureStep, "decode"),
		)
		return nil
	}
	if row == nil {
		return nil
	}
	out, err := json.Marshal(h.readable(ctx, entity, row))
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "http.entity.revision_snapshot.marshal_failed",
			slog.String("entity", entity),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.EntityHandler.readableSnapshot"),
			slog.String(logging.FieldFailureStep, "marshal"),
		)
		return nil
	}
	return out
}

func (h *EntityHandler) handleRollback(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	urlEntityID := strings.TrimSpace(chi.URLParam(r, "id"))
	revisionID := chi.URLParam(r, "revisionId")
	if strings.TrimSpace(revisionID) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("revision id is required"))
		return
	}

	svc := h.getService(entity)
	revisions, _, err := svc.ListRevisions(
		r.Context(), map[string]any{"id": revisionID}, 1, 0,
	)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if len(revisions) == 0 {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("revision not found"))
		return
	}
	entityID := strings.TrimSpace(revisions[0].EntityID)
	if entityID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("revision missing entity_id"))
		return
	}
	if urlEntityID != "" && urlEntityID != entityID {
		platformhttp.RespondError(w, r, apperr.BadRequest("revision does not belong to entity"))
		return
	}
	// Restoring a snapshot must obey the same status and money-field rules as
	// a generic update (e.g. an approved leave request cannot be rolled back
	// to pending and approved again).
	var target map[string]any
	if len(revisions[0].PreviousData) > 0 {
		if err := json.Unmarshal(revisions[0].PreviousData, &target); err != nil {
			platformhttp.RespondError(w, r, apperr.BadRequest("revision snapshot is unreadable"))
			return
		}
	}
	var item map[string]any
	err = h.runInTx(r.Context(), func(ctx context.Context) error {
		if err := h.lockForGenericWrite(ctx, entity, []string{entityID}); err != nil {
			return err
		}
		parent, err := svc.Get(ctx, entityID)
		if err != nil {
			return err
		}
		if !h.access().InScopeFor(ctx, entity, parent, plugincaps.ActionEdit) {
			return apperr.Forbidden("record outside data scope")
		}
		if err := entitypolicy.CheckGenericStatusChange(entity, parent, target); err != nil {
			return err
		}
		restorable := sanitizeRollbackTarget(entity, target)
		if err := entitypolicy.CheckProtectedFieldChange(entity, parent, restorable); err != nil {
			return err
		}
		if err := h.checkRestorableFields(ctx, entity, parent, restorable); err != nil {
			return err
		}
		item, err = svc.Rollback(ctx, revisionID)
		if err != nil {
			return err
		}
		return h.checkWrittenRow(ctx, entity, item, plugincaps.ActionEdit)
	})
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	h.writeAudit(r.Context(), entity, entityID, "rollback")
	platformhttp.RespondJSON(w, http.StatusOK, h.readable(r.Context(), entity, item))
}

// checkRestorableFields refuses a rollback that would change a field the
// caller may not edit: restoring a snapshot is an edit of every field it
// changes.
func (h *EntityHandler) checkRestorableFields(ctx context.Context, entity string, current, target map[string]any) error {
	changed := make(map[string]any)
	for k, v := range target {
		if reflect.DeepEqual(current[k], v) {
			continue
		}
		if k == customfields.Column {
			maps.Copy(changed, customfields.Changed(current[k], v))
			continue
		}
		changed[k] = v
	}
	if len(changed) == 0 {
		return nil
	}
	permitted := h.auth.StripUnpermittedFields(ctx, entity, maps.Clone(changed), plugincaps.ActionEdit)
	for k := range changed {
		if _, ok := permitted[k]; !ok {
			return apperr.Forbidden(fmt.Sprintf("restoring this revision would change %s, which you may not edit", k))
		}
	}
	return nil
}

func (h *EntityHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	entity := h.resolveEntity(r)
	id := chi.URLParam(r, "id")

	ctx, span := observability.StartSpan(r.Context(), "entity.delete")
	defer span.End()
	span.SetAttributes(attribute.String("entity", entity), attribute.String("entity.id", id))
	r = r.WithContext(ctx)

	if strings.TrimSpace(id) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("id is required"))
		return
	}

	if err := h.access().Delete(r.Context(), entity, id); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"id": id, "deleted": true})
}

func (h *EntityHandler) handleSchema(w http.ResponseWriter, r *http.Request) {
	if !schemaEndpointAllowed(r) {
		platformhttp.RespondError(w, r, apperr.Forbidden("entity schema is restricted to platform administrators"))
		return
	}
	entity := h.resolveEntity(r)

	schema := map[string]any{
		"entity": entity,
		"fields": map[string]string{"id": "string", "name": "string"},
	}
	if def, ok := entityregistry.Get(entity); ok {
		schema = entityregistry.SchemaPayload(def)
		if schema["entity"] == "" || schema["entity"] == nil {
			schema["entity"] = entity
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, schema)
}

func schemaEndpointAllowed(r *http.Request) bool {
	scope := tenant.FromContext(r.Context())
	return tenant.IsPlatformAdminRole(scope.Role) || scope.IsSetupAdmin()
}

func entityResourceLocation(r *http.Request, entity string, item map[string]any) string {
	if item == nil {
		return ""
	}
	id := strings.TrimSpace(fmt.Sprint(item["id"]))
	if id == "" || id == "<nil>" {
		return ""
	}
	base := strings.TrimSuffix(r.URL.Path, "/")
	return base + "/" + id
}

// sanitizeRollbackTarget builds the same field subset that CRUDService.Rollback
// restores so protected-field and column-edit checks never reject system or
// restricted snapshot attributes that Rollback strips before writing.
func sanitizeRollbackTarget(entity string, target map[string]any) map[string]any {
	payload := make(map[string]any, len(target))
	for k, v := range target {
		switch k {
		case "id", "tenant_id", "company_id", "created_at", "updated_at", "deleted_at", "version":
			continue
		default:
			payload[k] = v
		}
	}
	entitypolicy.StripRestrictedPayloadFields(entity, payload)
	if values, ok := payload[customfields.Column].(map[string]any); ok {
		payload[customfields.Column] = customfields.Snapshot(values)
	}
	return payload
}
