package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Industry starter packs (industrypacks): GET /plugins/packs lists them with
// whether each app is on for the caller, and POST /plugins/packs/{id}/apply
// turns a pack's apps on for the caller's company and creates its bundles
// through the modules that install their kinds (industrypacks.Installer).

type packApp struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Enabled bool   `json:"enabled"`
}

type packBundle struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type packListing struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Industries  []string     `json:"industries"`
	Apps        []packApp    `json:"apps"`
	Bundles     []packBundle `json:"bundles"`
}

// packItemResult is what applying a pack did to one app or bundle.
type packItemResult struct {
	ID     string `json:"id"`
	Kind   string `json:"kind,omitempty"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type packApplyResult struct {
	Pack    string           `json:"pack"`
	Version string           `json:"version"`
	Apps    []packItemResult `json:"apps"`
	Bundles []packItemResult `json:"bundles"`
}

func (h *pluginsHandler) handleListPacks(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.host == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("plugin service is not fully wired"))
		return
	}
	ctx := r.Context()
	if err := h.authz.CheckPermission(ctx, "plugins", plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	tenantID := tenant.FromContext(ctx).TenantID
	catalog := industrypacks.All()
	packs := make([]packListing, 0, len(catalog.Packs))
	for _, p := range catalog.Packs {
		listing := packListing{ID: p.ID, Name: p.Name, Description: p.Description, Industries: p.Industries,
			Apps: []packApp{}, Bundles: []packBundle{}}
		for _, id := range p.RequiredModules {
			app := packApp{ID: id, Title: id}
			if m, ok := h.host.Get(id); ok {
				app.Title = m.Title
				on, err := h.host.IsModuleEnabled(ctx, h.enabled, tenantID, id)
				if err != nil {
					platformhttp.RespondError(w, r, err)
					return
				}
				app.Enabled = on
			}
			listing.Apps = append(listing.Apps, app)
		}
		for _, id := range p.BundleIDs {
			if b, ok := catalog.Bundle(id); ok {
				listing.Bundles = append(listing.Bundles, packBundle{ID: b.ID, Kind: b.Kind, Name: b.Name, Description: b.Description})
			}
		}
		packs = append(packs, listing)
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"version": catalog.Version, "packs": packs})
}

// handleApplyPack applies a pack to the caller's company: each app it names is
// turned on (as the toggle does), then each bundle is created by the module
// that installs its kind. Applying again creates only what is missing; an app
// or bundle that cannot be applied is skipped with the reason, one whose apply
// fails is reported failed, and the rest still apply. Body: optional
// {"language": "ar"} for texts bundles install.
func (h *pluginsHandler) handleApplyPack(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.host == nil || h.pool == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("plugin service is not fully wired"))
		return
	}
	ctx := r.Context()
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("missing tenant context"))
		return
	}
	if err := h.authz.CheckPermission(ctx, "platform", plugincaps.ActionManage); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if scope.CompanyID == "" {
		platformhttp.RespondError(w, r, apperr.Validation("select a company to apply the pack to"))
		return
	}
	catalog := industrypacks.All()
	pack, ok := catalog.Pack(chi.URLParam(r, "id"))
	if !ok {
		platformhttp.RespondError(w, r, apperr.NotFound("IndustryPack", chi.URLParam(r, "id")))
		return
	}
	var body struct {
		Language string `json:"language"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			platformhttp.RespondError(w, r, apperr.BadRequest("invalid JSON body"))
			return
		}
	}
	result, err := h.applyPack(ctx, catalog, pack, strings.TrimSpace(body.Language))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	logging.DomainEvent(ctx, "industry_pack.applied",
		slog.String(logging.FieldModule, "plugin"),
		slog.String(logging.FieldOperation, "apply_pack"),
		slog.String("pack_id", pack.ID),
		slog.String("pack_version", catalog.Version),
	)
	platformhttp.RespondJSON(w, http.StatusOK, result)
}

func (h *pluginsHandler) applyPack(ctx context.Context, catalog *industrypacks.Catalog, pack industrypacks.Pack, language string) (*packApplyResult, error) {
	scope := tenant.FromContext(ctx)
	// Applies to a company run one at a time, so a double submit finds what
	// the first created instead of creating it again. The lock is held by a
	// transaction of its own; each app and bundle is applied in transactions
	// begun after it is granted, which therefore see what the apply before
	// committed (under REPEATABLE READ, a lock taken inside them would be
	// granted after their snapshot was taken).
	lock, err := h.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("lock the company's pack applies: %w", err)
	}
	defer func() { _ = lock.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('industry-pack:' || $1::text || ':' || $2::text, 0))",
		scope.TenantID, scope.CompanyID); err != nil {
		return nil, fmt.Errorf("lock the company's pack applies: %w", err)
	}
	out := &packApplyResult{Pack: pack.ID, Version: catalog.Version, Apps: []packItemResult{}, Bundles: []packItemResult{}}
	for _, id := range pack.RequiredModules {
		res, err := h.applyPackApp(ctx, scope.TenantID, id)
		out.Apps = append(out.Apps, packItemOutcome(ctx, res, err))
	}
	for _, id := range pack.BundleIDs {
		b, ok := catalog.Bundle(id)
		if !ok {
			missing := fmt.Errorf("pack %s names missing bundle %s", pack.ID, id)
			out.Bundles = append(out.Bundles, packItemOutcome(ctx, packItemResult{ID: id, Name: id}, missing))
			continue
		}
		res, err := h.applyPackBundle(ctx, scope.TenantID, b, language)
		out.Bundles = append(out.Bundles, packItemOutcome(ctx, res, err))
	}
	return out, nil
}

// packItemOutcome is what applying one app or bundle did: res, or, when it
// failed with an error other than a refusal, res reported failed. What the
// apply did before stays done, so the report goes on to the rest.
func packItemOutcome(ctx context.Context, res packItemResult, err error) packItemResult {
	if err == nil {
		return res
	}
	logging.LogInfraFailure(ctx, "industry_pack.item_failed", "app.pluginsHandler.applyPack", "apply "+res.ID, err)
	res.Status, res.Reason = industrypacks.StatusFailed, "could not be applied; apply the pack again to retry"
	return res
}

func (h *pluginsHandler) applyPackApp(ctx context.Context, tenantID, id string) (packItemResult, error) {
	res := packItemResult{ID: id, Name: id}
	m, ok := h.host.Get(id)
	if !ok {
		res.Status, res.Reason = industrypacks.StatusSkipped, "this ERP build has no such app"
		return res, nil
	}
	res.Name = m.Title
	on, err := h.host.IsModuleEnabled(ctx, h.enabled, tenantID, id)
	if err != nil {
		return res, err
	}
	if on {
		res.Status = industrypacks.StatusAlreadyPresent
		return res, nil
	}
	enable := true
	target, err := h.toggleTarget(ctx, id)
	if err == nil {
		_, err = h.setPluginState(ctx, tenantID, id, target, &enable)
	}
	if err != nil {
		if reason, refused := refusalReason(err); refused {
			res.Status, res.Reason = industrypacks.StatusSkipped, reason
			return res, nil
		}
		return res, err
	}
	res.Status = industrypacks.StatusApplied
	return res, nil
}

func (h *pluginsHandler) applyPackBundle(ctx context.Context, tenantID string, b industrypacks.Bundle, language string) (packItemResult, error) {
	res := packItemResult{ID: b.ID, Kind: b.Kind, Name: b.Name}
	installer, owner := h.packInstaller(b.Kind)
	if installer == nil {
		res.Status, res.Reason = industrypacks.StatusSkipped, "no app in this ERP build installs "+b.Kind+" bundles"
		return res, nil
	}
	// The app a bundle works for must be on too: workflow, always on,
	// installs a promotions rule that does nothing while promotions is off.
	apps := []string{owner.ID}
	if app := installer.PackBundleApp(b); app != "" && app != owner.ID {
		apps = append(apps, app)
	}
	for _, app := range apps {
		reason, err := h.packAppOff(ctx, tenantID, app)
		if err != nil {
			return res, err
		}
		if reason != "" {
			res.Status, res.Reason = industrypacks.StatusSkipped, reason
			return res, nil
		}
	}
	outcome, err := installer.InstallPackBundle(ctx, b, language)
	if err != nil {
		if reason, refused := refusalReason(err); refused {
			res.Status, res.Reason = industrypacks.StatusSkipped, reason
			return res, nil
		}
		return res, fmt.Errorf("install %s: %w", b.ID, err)
	}
	res.Status, res.Reason = outcome.Status, outcome.Reason
	return res, nil
}

// packAppOff is why app id keeps a bundle from applying, "" when it is on:
// it is off for the company, or this ERP build has no such app.
func (h *pluginsHandler) packAppOff(ctx context.Context, tenantID, id string) (string, error) {
	m, ok := h.host.Get(id)
	if !ok {
		return "this ERP build has no " + id + " app", nil
	}
	on, err := h.host.IsModuleEnabled(ctx, h.enabled, tenantID, id)
	if err != nil {
		return "", err
	}
	if !on {
		return "the " + m.Title + " app is off", nil
	}
	return "", nil
}

// packInstaller is the wired module that installs bundles of kind, and its
// manifest.
func (h *pluginsHandler) packInstaller(kind string) (industrypacks.Installer, pluginkit.Manifest) {
	for _, mod := range h.modules {
		installer, ok := mod.(industrypacks.Installer)
		if !ok {
			continue
		}
		p, isPlugin := mod.(pluginkit.Plugin)
		if !isPlugin {
			continue
		}
		for _, k := range installer.PackBundleKinds() {
			if k == kind {
				return installer, p.Manifest()
			}
		}
	}
	return nil, pluginkit.Manifest{}
}

// refusalReason is the message of an error that refuses one app or bundle
// (not allowed, not found, conflicting, invalid), as opposed to a failure.
func refusalReason(err error) (string, bool) {
	var appErr *apperr.AppError
	if !apperr.IsClientStatus(err) || !errors.As(err, &appErr) {
		return "", false
	}
	return appErr.Message, true
}
