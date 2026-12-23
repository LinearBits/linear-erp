package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// stopsPerMinute is per address. The mail programs of many readers press the
// button for them from a few addresses of their own.
const stopsPerMinute = 120

var errNoStopLink = apperr.NotFoundMsg("This link is not valid any more.")

// stopEmailsPage is what the reader of a campaign mail sees behind its link:
// whose mail it stops, and nothing about them.
type stopEmailsPage struct {
	Company string `json:"company"`
	Stopped bool   `json:"stopped"`
}

// MountStopEmails registers the way out of marketing mail, below
// /api/v1/public. It asks for no sign-in: the secret in the mail is the check.
func (c *Campaigns) MountStopEmails(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.RateLimitMiddleware(stopsPerMinute))
		r.Post("/stop-emails/view", c.stopHandler(false))
		r.Post("/stop-emails", c.stopHandler(true))
		// The button of a mail program posts here on its own; a person who
		// opens the address is shown the page, since a program that only looks
		// at links must not unsubscribe anybody.
		r.Post("/stop-emails/{secret}", func(w http.ResponseWriter, r *http.Request) {
			logging.SetRequestLogTarget(r.Context(), "customers", "stop_emails_button")
			page, err := c.StopEmails(r.Context(), chi.URLParam(r, "secret"), true)
			answerStop(w, r, page, err)
		})
		r.Get("/stop-emails/{secret}", func(w http.ResponseWriter, r *http.Request) {
			logging.SetRequestLogTarget(r.Context(), "customers", "stop_emails_link")
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, c.deps.Config.WebOrigin()+"/erp/stop-emails#"+url.PathEscape(chi.URLParam(r, "secret")), http.StatusSeeOther)
		})
	})
}

func answerStop(w http.ResponseWriter, r *http.Request, page stopEmailsPage, err error) {
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, page)
}

func (c *Campaigns) stopHandler(stop bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logging.SetRequestLogTarget(r.Context(), "customers", "stop_emails")
		var req struct {
			Token string `json:"token"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := platformhttp.DecodeJSON(r, &req); err != nil {
			answerStop(w, r, stopEmailsPage{}, errNoStopLink)
			return
		}
		page, err := c.StopEmails(r.Context(), req.Token, stop)
		answerStop(w, r, page, err)
	}
}

// StopEmails shows the page of a link and, with stop, records that its reader
// wants no more marketing mail from the company: on every card with their
// address. Asked again it changes nothing.
func (c *Campaigns) StopEmails(ctx context.Context, secret string, stop bool) (stopEmailsPage, error) {
	var out stopEmailsPage
	secret = strings.TrimSpace(secret)
	if len(secret) < 40 || len(secret) > 64 {
		return out, errNoStopLink
	}
	// The reader is nobody's user and no tenant is known yet, so this one read,
	// by a random secret, is made across tenants.
	person, err := repository.PersonOfLink(tenant.BypassContext(ctx), c.deps.DB, secretHash(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, errNoStopLink
	}
	if err != nil {
		return out, fmt.Errorf("resolve an unsubscribe link: %w", err)
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: person.TenantID, CompanyID: person.CompanyID})
	company, err := mailqueue.LoadCompany(ctx, c.deps.CRUD, person.CompanyID)
	if err != nil {
		return out, err
	}
	out.Company = company.Name
	var (
		cards      []string
		campaignID string
	)
	err = dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		cards = nil
		asked, _, err := c.store.PersonAsked(ctx, person.ID)
		if err != nil {
			return err
		}
		// The cards are locked before the person, as joining two cards does.
		var found []string
		if stop {
			mailed, err := c.deps.Mail.AddressOf(ctx, campaignMail+":"+person.ID)
			if err != nil {
				return err
			}
			if found, err = c.store.CardsOfAddress(ctx, asked.CustomerID, mailed); err != nil {
				return err
			}
		}
		var customerID string
		if customerID, campaignID, out.Stopped, err = c.store.HoldStopped(ctx, person.ID); err != nil || out.Stopped || !stop {
			return err
		}
		if !slices.Contains(found, customerID) {
			return apperr.Conflict("Please try again.")
		}
		if err := c.store.StopMarketing(ctx, person.ID, found); err != nil {
			return err
		}
		cards, out.Stopped = found, true
		return c.announce(ctx, found)
	})
	if err != nil {
		return stopEmailsPage{}, err
	}
	for _, id := range cards {
		c.audit.Write(ctx, customerEntity, id, "marketing_stopped", map[string]any{"by": "the link in an email", "campaign_id": campaignID})
	}
	return out, nil
}

func (c *Campaigns) announce(ctx context.Context, customerIDs []string) error {
	if c.publish == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	for _, id := range customerIDs {
		if err := c.publish.PublishEventTx(ctx, events.CustomerUpdated, scope.TenantID, scope.CompanyID, id, map[string]any{"id": id}); err != nil {
			return err
		}
	}
	return nil
}
