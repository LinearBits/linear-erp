package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	campaignMail     = "campaign"
	campaignTestMail = "campaign_test"
	// campaignBatch is how many mails of one campaign are written a minute.
	campaignBatch       = 50
	maxSendingCampaigns = 500
	maxCampaignTests    = 20

	reasonStopped   = "The campaign was stopped."
	reasonNoConsent = "They no longer want marketing mail."
	reasonNoAddress = "They have no email address that works."

	// exampleLink stands for the secret of a real reader in a test mail.
	exampleLink = "example"
)

// Campaigns sends one mail to the customers of a segment who agreed to
// marketing.
type Campaigns struct {
	deps     pluginkit.ServiceDeps
	records  *entityaccess.Service
	store    *repository.PostgresRepository
	segments *Segments
	tx       dbpkg.TxManager
	authz    plugincaps.AuthorizationPort
	audit    audit.Writer
	publish  eventPublisher
}

// NewCampaigns returns the campaigns service.
func NewCampaigns(deps pluginkit.ServiceDeps, store *repository.PostgresRepository, segments *Segments, customers Service) *Campaigns {
	publish, _ := customers.(eventPublisher)
	c := &Campaigns{
		deps: deps, records: entityaccess.FromDeps(deps), store: store, segments: segments, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit, publish: publish,
	}
	deps.Mail.Handle(campaignMail, mailqueue.Handler{StillWanted: c.stillWanted, Settled: c.settled})
	return c
}

// RegisterCampaignFunctions registers what a campaign's page does.
func RegisterCampaignFunctions(registry *functions.Registry, c *Campaigns) {
	company := functions.WithWholeCompany()
	functions.RegisterTyped(registry, "previewCampaign", c.Preview,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "getCampaignProgress", c.Progress,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "listCampaignPeople", c.People,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "sendCampaignTest", c.SendTest,
		functions.WithPermission(campaignResource, plugincaps.ActionEdit), company)
	functions.RegisterTyped(registry, "startCampaign", c.Start, functions.WithPermission(campaignResource, plugincaps.ActionPublish), company)
	functions.RegisterTyped(registry, "stopCampaign", c.Stop, functions.WithPermission(campaignResource, plugincaps.ActionPublish), company)
}

type campaignRequest struct {
	CampaignID string `json:"campaign_id"`
}

type previewCampaignRequest struct {
	SegmentID string `json:"segment_id"`
}

type campaignPreview struct {
	repository.CampaignReach
	// MailReady is false until the company's own mail server works;
	// MailProblem says what is missing.
	MailReady   bool   `json:"mail_ready"`
	MailProblem string `json:"mail_problem,omitempty"`
	PerDay      int    `json:"per_day"`
}

type campaignProgress struct {
	Status     string           `json:"status"`
	WaitingFor string           `json:"waiting_for"`
	People     map[string]int64 `json:"people"`
	// Unsubscribed is how many stopped marketing mail through this one.
	Unsubscribed int64 `json:"unsubscribed"`
}

func (c *Campaigns) company(ctx context.Context) error {
	if plugincaps.SeesPartOfCompany(ctx, c.authz, "customer") {
		return apperr.Forbidden("A campaign writes to the customers of the whole company, and your role covers part of it.")
	}
	return nil
}

// ready says how many campaign mails the company's own server may send a day,
// or why it cannot send any.
func (c *Campaigns) ready(ctx context.Context) (perDay int, problem string, err error) {
	account, err := c.deps.CompanyMail.Get(ctx)
	switch {
	case err != nil:
		return 0, "", err
	case account == nil:
		return 0, "Set up your own mail server in Settings, Company email. Campaigns do not leave from the shared address.", nil
	case account.Problem != "":
		return 0, account.Problem, nil
	case c.deps.Config.WebOrigin() == "":
		return 0, "This system does not know its own web address, which the link to stop these mails needs. Ask who runs it.", nil
	}
	return account.CampaignPerDay, "", nil
}

// Preview says how many members of a segment a campaign gets to and whether
// the company can send one.
func (c *Campaigns) Preview(ctx context.Context, req previewCampaignRequest) (campaignPreview, error) {
	var out campaignPreview
	if err := c.company(ctx); err != nil {
		return out, err
	}
	var err error
	if out.PerDay, out.MailProblem, err = c.ready(ctx); err != nil {
		return out, err
	}
	out.MailReady = out.MailProblem == ""
	id := strings.TrimSpace(req.SegmentID)
	if id == "" {
		return out, nil
	}
	if _, err := c.records.Open(ctx, segmentEntity, id); err != nil {
		return out, err
	}
	out.CampaignReach, err = c.store.ReachOf(ctx, id)
	return out, err
}

func (c *Campaigns) open(ctx context.Context, id, action string) (string, error) {
	if err := c.company(ctx); err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", apperr.Validation("campaign_id is required")
	}
	row, err := c.records.Open(ctx, campaignEntity, id)
	if err != nil {
		return "", err
	}
	if !c.records.InScopeFor(ctx, campaignEntity, row, action) {
		return "", apperr.Forbidden("record outside data scope")
	}
	return id, nil
}

func (c *Campaigns) hold(ctx context.Context, id string) (repository.Campaign, error) {
	campaign, err := c.store.HoldCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign, apperr.NotFound("campaign", id)
	}
	return campaign, err
}

func complete(campaign repository.Campaign) error {
	switch {
	case campaign.Subject == "":
		return campaignField("subject", "write the subject of the mail")
	case campaign.Message == "":
		return campaignField("message", "write the message")
	case (campaign.ButtonLabel == "") != (campaign.ButtonURL == ""):
		return campaignField("button_url", "a button needs both its text and its web address")
	}
	return nil
}

// Start works the segment out again and puts everybody in it who agreed to
// marketing, and has an address, on the campaign's list, each address once.
func (c *Campaigns) Start(ctx context.Context, req campaignRequest) (campaignProgress, error) {
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionPublish)
	if err != nil {
		return campaignProgress{}, err
	}
	if _, problem, err := c.ready(ctx); err != nil || problem != "" {
		if err == nil {
			err = apperr.Conflict(problem)
		}
		return campaignProgress{}, err
	}
	var (
		campaign repository.Campaign
		people   int64
	)
	err = dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		var err error
		if campaign, err = c.hold(ctx, id); err != nil {
			return err
		}
		if campaign.Status != campaignDraft {
			return apperr.Conflict("this campaign has already been started")
		}
		if err := complete(campaign); err != nil {
			return err
		}
		if campaign.SegmentID == "" {
			return campaignField("segment_id", "choose who gets it")
		}
		if _, err := c.segments.workOut(ctx, campaign.SegmentID); err != nil {
			return err
		}
		if people, err = c.store.StartCampaign(ctx, id, campaign.SegmentID); err != nil {
			return err
		}
		if people == 0 {
			return apperr.Conflict("nobody in this segment both agreed to marketing and has an email address")
		}
		return nil
	})
	if err != nil {
		return campaignProgress{}, err
	}
	c.audit.Write(ctx, campaignEntity, id, "started", map[string]any{"name": campaign.Name, "segment_id": campaign.SegmentID, "people": people})
	return c.progress(ctx, id)
}

// Stop ends a campaign. Mail that already left stays sent; nobody else is
// written to.
func (c *Campaigns) Stop(ctx context.Context, req campaignRequest) (campaignProgress, error) {
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionPublish)
	if err != nil {
		return campaignProgress{}, err
	}
	stopped := false
	err = dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		campaign, err := c.hold(ctx, id)
		if err != nil {
			return err
		}
		switch campaign.Status {
		case "stopped":
			return nil
		case campaignSending:
			stopped = true
			return c.store.StopCampaign(ctx, id, reasonStopped)
		}
		return apperr.Conflict("this campaign is not going out")
	})
	if err != nil {
		return campaignProgress{}, err
	}
	if stopped {
		c.audit.Write(ctx, campaignEntity, id, "stopped", nil)
	}
	return c.progress(ctx, id)
}

// Progress says how far a campaign got.
func (c *Campaigns) Progress(ctx context.Context, req campaignRequest) (campaignProgress, error) {
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionView)
	if err != nil {
		return campaignProgress{}, err
	}
	return c.progress(ctx, id)
}

func (c *Campaigns) progress(ctx context.Context, id string) (campaignProgress, error) {
	var out campaignProgress
	status, waitingFor, err := c.store.CampaignState(ctx, id)
	if err != nil {
		return out, err
	}
	out.Status, out.WaitingFor = status, waitingFor
	out.People, out.Unsubscribed, err = c.store.PeopleByStatus(ctx, id)
	return out, err
}

type campaignPeopleRequest struct {
	CampaignID string `json:"campaign_id"`
	Status     string `json:"status"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
}

type campaignPerson struct {
	Customer  map[string]any `json:"customer"`
	Status    string         `json:"status"`
	Reason    string         `json:"reason,omitempty"`
	SettledAt *time.Time     `json:"settled_at,omitempty"`
}

type campaignPeopleResponse struct {
	People []campaignPerson `json:"people"`
	Total  int64            `json:"total"`
}

// People lists who a campaign goes to and what became of their mail.
func (c *Campaigns) People(ctx context.Context, req campaignPeopleRequest) (campaignPeopleResponse, error) {
	out := campaignPeopleResponse{People: []campaignPerson{}}
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionView)
	if err != nil {
		return out, err
	}
	if err := entityaccess.CheckPermission(ctx, c.authz, customerEntity, plugincaps.ActionView); err != nil {
		return out, err
	}
	if req.Limit == 0 {
		req.Limit = 25
	}
	if req.Limit < 1 || req.Limit > maxSegmentMembers || req.Offset < 0 {
		return out, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxSegmentMembers)).WithDetails(map[string]any{"field": "limit"})
	}
	if req.Status != "" && !slices.Contains([]string{repository.PersonWaiting, repository.PersonQueued, repository.PersonSent, repository.PersonFailed, repository.PersonSkipped}, req.Status) {
		return out, apperr.Validation("status is waiting, queued, sent, failed or skipped").WithDetails(map[string]any{"field": "status"})
	}
	people, total, err := c.store.CampaignPeople(ctx, id, req.Status, req.Limit, req.Offset)
	if err != nil {
		return out, err
	}
	out.Total = total
	for _, p := range people {
		row, err := c.records.Open(ctx, customerEntity, p.CustomerID)
		if apperr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		out.People = append(out.People, campaignPerson{
			Customer: card(c.records.Readable(ctx, customerEntity, row)), Status: p.Status, Reason: p.Reason, SettledAt: p.SettledAt,
		})
	}
	return out, nil
}

type campaignTestResponse struct {
	To string `json:"to"`
}

// SendTest mails the campaign to the signed-in user as a customer would get it.
func (c *Campaigns) SendTest(ctx context.Context, req campaignRequest) (campaignTestResponse, error) {
	var out campaignTestResponse
	id, err := c.open(ctx, req.CampaignID, plugincaps.ActionEdit)
	if err != nil {
		return out, err
	}
	if _, problem, err := c.ready(ctx); err != nil || problem != "" {
		if err == nil {
			err = apperr.Conflict(problem)
		}
		return out, err
	}
	if out.To, err = c.store.UserEmail(ctx, tenant.FromContext(ctx).UserID); err != nil {
		return out, err
	}
	if mailqueue.ValidAddress(out.To) == "" {
		return out, apperr.Conflict("the test mail goes to your own email address, and your account has none")
	}
	recent, err := c.deps.Mail.CountTo(ctx, out.To, c.deps.Now(ctx).Add(-time.Hour), campaignTestMail)
	if err != nil {
		return out, err
	}
	if recent >= maxCampaignTests {
		return out, apperr.Conflict("you sent yourself many test mails in the last hour; try again later")
	}
	err = dbpkg.WithReadCommittedTx(ctx, c.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		campaign, err := c.hold(ctx, id)
		if err != nil {
			return err
		}
		if err := complete(campaign); err != nil {
			return err
		}
		sender, err := mailqueue.LoadCompany(ctx, c.deps.CRUD, tenant.FromContext(ctx).CompanyID)
		if err != nil {
			return err
		}
		mail, err := c.mail(sender, campaign, "Customer name", exampleLink)
		if err != nil {
			return err
		}
		mail.Kind, mail.DedupeKey, mail.To = campaignTestMail, campaignTestMail+":"+uuid.NewString(), out.To
		mail.Subject = "Test: " + mail.Subject
		_, err = c.deps.Mail.Enqueue(ctx, mail)
		return err
	})
	return out, err
}

// mail is the campaign as one reader gets it. secret stops the next one.
func (c *Campaigns) mail(sender mailqueue.Company, campaign repository.Campaign, name, secret string) (mailqueue.Mail, error) {
	origin := c.deps.Config.WebOrigin()
	personal := func(text string) string { return strings.ReplaceAll(text, "{name}", name) }
	body := email.CompanyMail{
		Company: sender.Name, Heading: mailqueue.SingleLine(personal(campaign.Subject)), Message: personal(campaign.Message),
		Button: email.MailButton{Label: campaign.ButtonLabel, URL: campaign.ButtonURL},
		Footer: append(sender.Signature(), "You get this mail because you told "+sender.Name+" that you want its offers."),
		// The secret is the address's fragment, which a browser sends to no
		// server; the mail program's own button needs it in the path.
		FooterLink: email.MailButton{Label: "Stop these emails", URL: origin + "/erp/stop-emails#" + secret},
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
	if waitingFor != "" {
		if err := c.store.NoteCampaign(ctx, id, waitingFor); err != nil {
			return err
		}
		return c.store.FinishCampaign(ctx, id)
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
		for _, p := range people {
			if err := c.write(ctx, sender, campaign, p); err != nil {
				return err
			}
		}
		if err := c.store.NoteCampaign(ctx, id, note); err != nil {
			return err
		}
		return c.store.FinishCampaign(ctx, id)
	})
}

// write queues one person's mail in the transaction that takes them off the
// list, so each is written to once.
func (c *Campaigns) write(ctx context.Context, sender mailqueue.Company, campaign repository.Campaign, p repository.CampaignPerson) error {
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
	if err := c.store.QueuePerson(ctx, p.ID, secretHash(secret)); err != nil {
		return err
	}
	mail, err := c.mail(sender, campaign, p.Name, secret)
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
