package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailmarkup"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type campaignMailPreview struct {
	Subject string `json:"subject"`
	// HTML is the whole mail as a reader gets it, to show in a frame that
	// runs nothing.
	HTML string `json:"html"`
	// Counted says whether the mail that goes out counts opens and clicks.
	Counted bool `json:"counted"`
}

// PreviewMail shows the campaign's mail as a customer would get it. Nothing in
// it is counted and its link to stop these mails stops nothing.
func (c *Campaigns) PreviewMail(ctx context.Context, req campaignRequest) (campaignMailPreview, error) {
	var out campaignMailPreview
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionView)
	if err != nil {
		return out, err
	}
	campaign, err := c.store.Campaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperr.NotFound("campaign", id)
	}
	if err != nil {
		return out, err
	}
	sender, err := mailqueue.LoadCompany(ctx, c.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return out, err
	}
	mail, err := c.mail(sender, campaign, mailmarkup.Parse(campaign.Message), exampleName, exampleLink, nil)
	if err != nil {
		return out, err
	}
	// The frame that shows it opens no window, so a link pressed there goes
	// nowhere instead of loading another site inside the page.
	out.Subject, out.Counted = mail.Subject, campaign.Counts
	out.HTML = strings.Replace(mail.HTML, "<head>", `<head><base target="_blank">`, 1)
	return out, nil
}

// reading is what lets a mail count that it was opened and which of its links
// were followed: the reader's secret, and the key of each address it links to.
type reading struct {
	secret string
	links  map[string]string
}

// mail is the campaign as one reader gets it. secret stops the next one. With
// read the mail carries an image that tells it was opened, and the links of its
// HTML go through this server; the text keeps the addresses as they were
// written.
func (c *Campaigns) mail(sender mailqueue.Company, campaign repository.Campaign, message mailmarkup.Document, name, secret string, read *reading) (mailqueue.Mail, error) {
	origin := c.deps.Config.WebOrigin()
	personal := func(text string) string { return strings.ReplaceAll(text, "{name}", name) }
	via := func(address string) string {
		if read == nil || read.links[address] == "" {
			return address
		}
		return origin + clickPath + read.links[address] + "/" + read.secret
	}
	words := message.Render(mailmarkup.Options{Words: personal, Href: via, LinkColor: email.ColorAccent})
	body := email.CompanyMail{
		Company: sender.Name, Heading: mailqueue.SingleLine(personal(campaign.Subject)), Message: words.Text, MessageHTML: words.HTML,
		Button: email.MailButton{Label: campaign.ButtonLabel, URL: campaign.ButtonURL},
		Footer: append(sender.Signature(), "You get this mail because you told "+sender.Name+" that you want its offers."),
		// The secret is the address's fragment, which a browser sends to no
		// server; the mail program's own button needs it in the path.
		FooterLink: email.MailButton{Label: "Stop these emails", URL: origin + "/erp/stop-emails#" + secret},
	}
	if read != nil {
		body.Pixel = origin + openPath + read.secret
		if counted := via(campaign.ButtonURL); counted != campaign.ButtonURL {
			body.ButtonVia = counted
		}
	}
	html, text, err := body.Render()
	return mailqueue.Mail{
		Kind: campaignMail, FromName: sender.Name, ReplyTo: sender.Email, Subject: body.Heading, HTML: html, Text: text,
		UnsubscribeURL: origin + "/api/v1/public/stop-emails/" + secret,
	}, err
}

// SendDue writes the next mails of every campaign that is going out, each in
// its own company. One that cannot go on says why and holds nobody else up.
func (c *Campaigns) SendDue(ctx context.Context) error {
	sending, err := repository.SendingCampaigns(tenant.BypassContext(ctx), c.deps.DB, maxSendingCampaigns)
	if err != nil {
		return fmt.Errorf("find the campaigns that are going out: %w", err)
	}
	for _, d := range sending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.TenantID, CompanyID: d.CompanyID, UserID: "system", Role: "system"})
		if !c.deps.IsPluginEnabled(scoped, d.TenantID, "customers") {
			continue
		}
		if err := c.sendNext(scoped, d.ID); err != nil {
			logging.LogInfraFailure(scoped, "customers.campaign_failed", "customers.Campaigns.SendDue", "send_next", err)
		}
	}
	return nil
}

func (c *Campaigns) sendNext(ctx context.Context, id string) error {
	perDay, waitingFor, err := c.ready(ctx)
	if err != nil {
		return err
	}
	sender, err := mailqueue.LoadCompany(ctx, c.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return err
	}
	return dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		campaign, err := c.hold(ctx, id)
		if err != nil || campaign.Status != campaignSending {
			return err
		}
		if waitingFor != "" {
			return c.finishOrNote(ctx, campaign, waitingFor)
		}
		written, err := c.store.QueuedSince(ctx, c.deps.Now(ctx).Add(-24*time.Hour))
		if err != nil {
			return err
		}
		left := perDay - written
		people, err := c.store.NextPeople(ctx, id, max(1, min(campaignBatch, left)))
		if err != nil {
			return err
		}
		note := ""
		if left < 1 && len(people) > 0 {
			people, note = nil, "The number of mails you allow in a day is reached. The rest follows within a day."
		}
		letter := campaignLetter{sender: sender, campaign: campaign, message: mailmarkup.Parse(campaign.Message)}
		if campaign.Counts && len(people) > 0 {
			links, err := c.store.CampaignLinks(ctx, id)
			if err != nil {
				return err
			}
			letter.links = make(map[string]string, len(links))
			for _, l := range links {
				letter.links[l.URL] = l.Key
			}
		}
		for _, p := range people {
			if err := c.write(ctx, letter, p); err != nil {
				return err
			}
		}
		return c.finishOrNote(ctx, campaign, note)
	})
}

// finishOrNote ends a campaign nobody waits for any more, or says on it what it
// waits for.
func (c *Campaigns) finishOrNote(ctx context.Context, campaign repository.Campaign, waitingFor string) error {
	if finished, err := c.store.FinishCampaign(ctx, campaign); err != nil || finished {
		return err
	}
	return c.store.NoteCampaign(ctx, campaign, waitingFor)
}

// campaignLetter is what every mail of one batch of a campaign has in common.
// links is nil for a campaign that counts nothing.
type campaignLetter struct {
	sender   mailqueue.Company
	campaign repository.Campaign
	message  mailmarkup.Document
	links    map[string]string
}

// write queues one person's mail in the transaction that takes them off the
// list, so each is written to once.
func (c *Campaigns) write(ctx context.Context, letter campaignLetter, p repository.CampaignPerson) error {
	switch {
	case !p.Agreed:
		return c.store.SettlePerson(ctx, p.ID, repository.PersonSkipped, reasonNoConsent)
	case mailqueue.ValidAddress(p.Email) == "":
		return c.store.SettlePerson(ctx, p.ID, repository.PersonSkipped, reasonNoAddress)
	}
	secret, err := newSecret()
	if err != nil {
		return err
	}
	var (
		read         *reading
		trackingHash string
	)
	if letter.links != nil {
		// A secret of its own: the image and link addresses are loaded by mail
		// programs and kept in more places than the link that stops the mail.
		read = &reading{links: letter.links}
		read.secret, trackingHash = publicpage.NewSecret()
	}
	if err := c.store.QueuePerson(ctx, p.ID, secretHash(secret), trackingHash); err != nil {
		return err
	}
	mail, err := c.mail(letter.sender, letter.campaign, letter.message, p.Name, secret, read)
	if err != nil {
		return err
	}
	mail.DedupeKey, mail.To = campaignMail+":"+p.ID, p.Email
	mail.EntityType, mail.EntityID = customerEntity, p.CustomerID
	_, err = c.deps.Mail.Enqueue(ctx, mail)
	return err
}

func newSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("make the secret of a link: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func secretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func personOf(m mailqueue.Stored) string { return strings.TrimPrefix(m.DedupeKey, campaignMail+":") }

// stillWanted is asked just before the mail leaves: the campaign may have been
// stopped, or the reader may have said no, since it was written.
func (c *Campaigns) stillWanted(ctx context.Context, m mailqueue.Stored) (bool, error) {
	p, status, err := c.store.PersonAsked(ctx, personOf(m))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && p.Agreed && p.Status == repository.PersonQueued && status == campaignSending, err
}

func (c *Campaigns) settled(ctx context.Context, m mailqueue.Stored, outcome mailqueue.Outcome) error {
	switch outcome.Status {
	case mailqueue.StatusSent:
		return c.store.SettlePerson(ctx, personOf(m), repository.PersonSent, "")
	case mailqueue.StatusFailed:
		return c.store.SettlePerson(ctx, personOf(m), repository.PersonFailed, outcome.Reason)
	}
	reason := reasonNoConsent
	_, status, err := c.store.PersonAsked(ctx, personOf(m))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != campaignSending {
		reason = reasonStopped
	}
	return c.store.SettlePerson(ctx, personOf(m), repository.PersonSkipped, reason)
}
