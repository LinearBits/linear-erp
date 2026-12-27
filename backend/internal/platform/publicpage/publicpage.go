// Package publicpage is what the pages a company shows people without an
// account have in common: a booking page, a document link, a customer's own
// page. A random link or token is the only thing that names the company, and a
// page answers alike for one that never existed, one that was withdrawn and one
// of a closed company, so it tells nothing to somebody who guesses.
//
// A secret token travels in the part of an address a browser sends to no
// server (after the #) and in request bodies, never in an address that is
// logged.
package publicpage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// looksPerMinute is how often one address may read a page.
	looksPerMinute = 60
	// writesPerHour is how often one address may send one page's forms.
	writesPerHour = 20
	maxBody       = 8 << 10
)

// NewToken returns a random token of size bytes, written for an address.
func NewToken(size int) string {
	raw := make([]byte, size)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// secretBytes makes a token of 43 characters.
const secretBytes = 32

// NewSecret returns a token that opens something, and its Hash, which is all
// that is stored of it.
func NewSecret() (token, hash string) {
	token = NewToken(secretBytes)
	return token, Hash(token)
}

// Hash is the form a secret token is stored and looked up in.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

// IsSecret reports whether token could be one NewSecret made, so that nothing
// else is looked up.
func IsSecret(token string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	return err == nil && len(raw) == secretBytes
}

// Address is the full address of an ERP page, "/book/manage", or "" on a server
// that does not know its own. AppBaseURL ends in /erp when ERP runs inside
// LinearBits and may not when it is set by hand; the page is below it once
// either way.
func Address(cfg config.Config, page string) string {
	base := cfg.WebOrigin()
	if base == "" {
		return ""
	}
	return base + "/erp" + page
}

// Open resolves key, a link or the hash of a secret, to the company it belongs
// to and the id of its record. query selects tenant_id::text, company_id and
// the record's id where $1 is the key. The visitor is nobody's user and no
// tenant is known yet, so this one read is made across tenants; everything
// after it runs in the scope of the returned context.
//
// It answers for a company that is open only: a suspended workspace keeps its
// rows, and its links must not work meanwhile. Anything else is notFound.
func Open(ctx context.Context, deps pluginkit.ServiceDeps, pluginID, query, key string, notFound error) (context.Context, string, error) {
	var tenantID, companyID, recordID string
	err := deps.DB.QueryRow(tenant.BypassContext(ctx), `SELECT l.tenant_id, l.company_id, l.record_id
		FROM (`+query+`) AS l (tenant_id, company_id, record_id)
		JOIN tenants t ON t.id::text = l.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
		JOIN companies c ON c.id = l.company_id AND c.tenant_id = t.id AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)`,
		key).Scan(&tenantID, &companyID, &recordID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", notFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("resolve a public link of %s: %w", pluginID, err)
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	if !deps.IsPluginEnabled(ctx, tenantID, pluginID) {
		return nil, "", notFound
	}
	return ctx, recordID, nil
}

// CompanyCard is what a page shows of its company.
type CompanyCard struct {
	Name     string `json:"name"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Address  string `json:"address,omitempty"`
	TimeZone string `json:"time_zone"`
}

// Card is the card of the scope's company, and its time zone.
func Card(ctx context.Context, deps pluginkit.ServiceDeps) (CompanyCard, *time.Location, error) {
	company, err := mailqueue.LoadCompany(ctx, deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return CompanyCard{}, nil, err
	}
	return CompanyCard{
		Name: company.Name, Phone: company.Phone, Email: company.Email, Address: company.Address, TimeZone: company.Location.String(),
	}, company.Location, nil
}

// AtLeast waits until least has passed since started: an answer that is the
// same whatever was found must also take the same time.
func AtLeast(ctx context.Context, started time.Time, least time.Duration) {
	wait := time.NewTimer(least - time.Since(started))
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-ctx.Done():
	}
}

// Looks groups routes that read a page.
func Looks(r chi.Router, routes func(chi.Router)) {
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.RateLimitMiddleware(looksPerMinute))
		routes(r)
	})
}

// Writes groups routes that change something or send a mail. page names the
// limit they share.
func Writes(r chi.Router, deps pluginkit.ServiceDeps, page string, routes func(chi.Router)) {
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.PublicFormRateLimitMiddleware(deps.Redis, page, writesPerHour, time.Hour))
		routes(r)
	})
}

// Respond writes data, or err, as an answer that nothing on the way keeps.
func Respond(w http.ResponseWriter, r *http.Request, data any, err error) {
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, data)
}

// Decode reads a small JSON body.
func Decode(w http.ResponseWriter, r *http.Request, into any) error {
	return decode(w, r, into, maxBody)
}

func decode(w http.ResponseWriter, r *http.Request, into any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := platformhttp.DecodeJSON(r, into); err != nil {
		return apperr.Validation("Reload the page and try again.")
	}
	return nil
}

// Handler answers a request whose body is a T. target names it in the request
// log.
func Handler[T any](pluginID, target string, do func(r *http.Request, body T) (any, error)) http.HandlerFunc {
	return HandlerUpTo(maxBody, pluginID, target, do)
}

// HandlerUpTo is Handler for a form that can be longer than a few fields: a
// body of up to limit bytes. What it changes comes from a visitor of the page,
// and a company's own rules can go by that.
func HandlerUpTo[T any](limit int64, pluginID, target string, do func(r *http.Request, body T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logging.SetRequestLogTarget(r.Context(), pluginID, target)
		var body T
		if err := decode(w, r, &body, limit); err != nil {
			Respond(w, r, nil, err)
			return
		}
		data, err := do(r.WithContext(rulehooks.WithVia(r.Context(), rulehooks.ViaOnline)), body)
		Respond(w, r, data, ForVisitor(err))
	}
}

// ForVisitor is err as somebody without an account may read it. What the
// company calls its rule, the role it asks for and how to mend it are for its
// staff; the words it wrote for a refusal are not.
func ForVisitor(err error) error {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return err
	}
	named, _ := app.Details.(map[string]any)
	title, _ := named[rulehooks.RefusedByTitle].(string)
	if title == "" {
		return err
	}
	told := app.WithDetails(map[string]any{rulehooks.RefusedBy: named[rulehooks.RefusedBy]})
	if strings.Contains(app.Message, strconv.Quote(title)) {
		told.Message = "This cannot be done online. Please contact us."
	}
	return told
}
