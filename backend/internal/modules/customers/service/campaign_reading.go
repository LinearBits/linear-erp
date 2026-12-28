package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailmarkup"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

const (
	// A mail names its image and its links by these addresses. The reader's
	// secret is the part called token, which the request log leaves out.
	openPath  = "/api/v1/public/campaign-mail/o/"
	clickPath = "/api/v1/public/campaign-mail/l/"

	// opensPerMinute and clicksPerMinute are per address. Large mail services
	// load the image for all their readers from a few addresses of their own,
	// so the first is wide; a link is followed from the reader's own.
	opensPerMinute  = 1200
	clicksPerMinute = 300

	// linkKeyBytes makes a key of 22 characters.
	linkKeyBytes = 16
	// maxCampaignLinks is how many addresses the mail of one campaign links to.
	maxCampaignLinks = 100
	maxLinkLabel     = 200
)

// pixel is a GIF of one transparent pixel.
var pixel = []byte{
	'G', 'I', 'F', '8', '9', 'a', 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff,
	0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00, 0x00,
	0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44, 0x01, 0x00, 0x3b,
}

var errNoLink = apperr.NotFoundMsg("This link does not work any more.")

// campaignLinks are the addresses the campaign's mail links to, each once: those
// in its message, then its button.
func campaignLinks(campaign repository.Campaign) []mailmarkup.Link {
	links := mailmarkup.Parse(campaign.Message).Links()
	if campaign.ButtonURL == "" {
		return links
	}
	for _, l := range links {
		if l.URL == campaign.ButtonURL {
			return links
		}
	}
	return append(links, mailmarkup.Link{URL: campaign.ButtonURL, Text: campaign.ButtonLabel})
}

// newCampaignLinks gives each address of the campaign's mail the key its links
// carry.
func newCampaignLinks(campaign repository.Campaign) []repository.CampaignLink {
	links := campaignLinks(campaign)
	out := make([]repository.CampaignLink, 0, len(links))
	for _, l := range links {
		label := strings.TrimSpace(l.Text)
		if utf8.RuneCountInString(label) > maxLinkLabel {
			label = string([]rune(label)[:maxLinkLabel])
		}
		out = append(out, repository.CampaignLink{Key: publicpage.NewToken(linkKeyBytes), URL: l.URL, Label: label})
	}
	return out
}

func isLinkKey(key string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(key)
	return err == nil && len(raw) == linkKeyBytes
}

// MountReading registers the image and the links of a campaign's mail, below
// /api/v1/public. Neither asks for a sign-in or says whether a token is known.
func (c *Campaigns) MountReading(r chi.Router) {
	count := ratelimit.KeyRateLimit("campaign_opens", opensPerMinute, nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		c.Opened(r.Context(), chi.URLParam(r, "token"))
	}))
	r.Get("/campaign-mail/o/{token}", func(w http.ResponseWriter, r *http.Request) {
		logging.SetRequestLogTarget(r.Context(), "customers", "campaign_open")
		// The reader gets the image whatever the token is and however many
		// were asked for: past the limit nothing is counted, and what the
		// limit would answer is not sent.
		count.ServeHTTP(unheard{}, r)
		header := w.Header()
		header.Set("Content-Type", "image/gif")
		header.Set("Content-Length", strconv.Itoa(len(pixel)))
		header.Set("Cache-Control", "no-store, max-age=0")
		header.Set("Cross-Origin-Resource-Policy", "cross-origin")
		header.Set("X-Robots-Tag", "noindex")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pixel)
	})
	r.With(ratelimit.KeyRateLimit("campaign_clicks", clicksPerMinute, nil)).
		Get("/campaign-mail/l/{link}/{token}", func(w http.ResponseWriter, r *http.Request) {
			logging.SetRequestLogTarget(r.Context(), "customers", "campaign_click")
			header := w.Header()
			header.Set("Cache-Control", "no-store, max-age=0")
			header.Set("Referrer-Policy", "no-referrer")
			header.Set("X-Robots-Tag", "noindex")
			target, err := c.Clicked(r.Context(), chi.URLParam(r, "link"), chi.URLParam(r, "token"))
			if err != nil {
				// A person sees this, so it is a line of text, the same for a
				// link that never was and one that is gone.
				status, line := http.StatusNotFound, "This link does not work any more.\n"
				if !errors.Is(err, errNoLink) {
					logging.LogInfraFailure(r.Context(), "customers.campaign_click_failed", "customers.Campaigns.Clicked", "find_link", err)
					status, line = http.StatusServiceUnavailable, "Please try again in a moment.\n"
				}
				header.Set("Content-Type", "text/plain; charset=utf-8")
				header.Set("X-Content-Type-Options", "nosniff")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(line))
				return
			}
			//nolint:gosec // G710: target is resolved from stored campaign link validated by c.Clicked.
			http.Redirect(w, r, target, http.StatusFound)
		})
}

// unheard takes an answer nobody is to get.
type unheard struct{}

func (unheard) Header() http.Header         { return http.Header{} }
func (unheard) Write(b []byte) (int, error) { return len(b), nil }
func (unheard) WriteHeader(int)             {}

// Opened counts that the mail whose image carries token was opened. It counts
// nothing for a token nobody has, a reader who stopped marketing mail, or a
// campaign that does not count; and it tells its caller nothing.
func (c *Campaigns) Opened(ctx context.Context, token string) {
	if !publicpage.IsSecret(token) {
		return
	}
	scoped, personID, err := publicpage.Open(ctx, c.deps, "customers", repository.PersonByTrackingSQL, publicpage.Hash(token), errNoLink)
	if err == nil {
		err = c.store.CountOpen(scoped, personID)
	}
	if err != nil && !errors.Is(err, errNoLink) {
		logging.LogInfraFailure(ctx, "customers.campaign_open_failed", "customers.Campaigns.Opened", "count_open", err)
	}
}

// Clicked returns where the link of a campaign's mail goes, and counts that the
// reader whose secret is token followed it. The address is the one the campaign
// was started with, found by the link's key: nothing the request says is part
// of it. A link is still followed when its reader is not counted any more.
func (c *Campaigns) Clicked(ctx context.Context, key, token string) (string, error) {
	if !isLinkKey(key) {
		return "", errNoLink
	}
	scoped, linkID, err := publicpage.Open(ctx, c.deps, "customers", repository.LinkByKeySQL, key, errNoLink)
	if err != nil {
		return "", err
	}
	ctx = scoped
	link, err := c.store.CampaignLink(ctx, linkID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !mailmarkup.Address(link.URL)) {
		return "", errNoLink
	}
	if err != nil {
		return "", err
	}
	if publicpage.IsSecret(token) {
		err := dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
			return c.store.CountClick(ctx, link, publicpage.Hash(token))
		})
		if err != nil {
			logging.LogInfraFailure(ctx, "customers.campaign_click_failed", "customers.Campaigns.Clicked", "count_click", err)
		}
	}
	return link.URL, nil
}
