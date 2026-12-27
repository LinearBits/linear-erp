package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailmarkup"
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
	// exampleName stands for the reader's name in a test mail and a preview.
	exampleName = "Customer name"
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
}

// NewCampaigns returns the campaigns service.
func NewCampaigns(deps pluginkit.ServiceDeps, store *repository.PostgresRepository, segments *Segments) *Campaigns {
	c := &Campaigns{
		deps: deps, records: entityaccess.FromDeps(deps), store: store, segments: segments, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit,
	}
	deps.Mail.Handle(campaignMail, mailqueue.Handler{StillWanted: c.stillWanted, Settled: c.settled})
	return c
}

// RegisterCampaignFunctions registers what a campaign's page does.
func RegisterCampaignFunctions(registry *functions.Registry, c *Campaigns) {
	company := functions.WithWholeCompany()
	functions.RegisterTyped(registry, "previewCampaign", c.Preview,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "previewCampaignMail", c.PreviewMail,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "getCampaignProgress", c.Progress,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "listCampaignPeople", c.People,
		functions.WithPermission(campaignResource, plugincaps.ActionView), functions.WithReadOnly(), company)
	functions.RegisterTyped(registry, "sendCampaignTest", c.SendTest,
		functions.WithPermission(campaignResource, plugincaps.ActionEdit), company)
	functions.RegisterTyped(registry, "startCampaign", c.Start, functions.WithPermission(campaignResource, plugincaps.ActionPublish), company,
		functions.WithLifecycle(functions.Lifecycle{Entity: campaignEntity, Verb: "start", IDKey: "campaign_id"}))
	functions.RegisterTyped(registry, "stopCampaign", c.Stop, functions.WithPermission(campaignResource, plugincaps.ActionPublish), company,
		functions.WithLifecycle(functions.Lifecycle{Entity: campaignEntity, Verb: "stop", IDKey: "campaign_id"}))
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
	// Counted says whether the campaign counts opens and clicks. Opened and
	// Clicked are people, each once.
	Counted bool           `json:"counted"`
	Opened  int64          `json:"opened"`
	Clicked int64          `json:"clicked"`
	Links   []campaignLink `json:"links"`
}

// campaignLink is an address the mail links to and how often it was followed.
type campaignLink struct {
	URL    string `json:"url"`
	Label  string `json:"label,omitempty"`
	People int64  `json:"people"`
	Clicks int64  `json:"clicks"`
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
	case campaign.ButtonURL != "" && !webAddress(campaign.ButtonURL):
		return campaignField("button_url", "enter a web address that starts with https://")
	case len(campaignLinks(campaign)) > maxCampaignLinks:
		return campaignField("message", "the message links to too many web addresses; keep it under "+strconv.Itoa(maxCampaignLinks))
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
		if people, err = c.store.StartCampaign(ctx, campaign); err != nil {
			return err
		}
		if people == 0 {
			return apperr.Conflict("nobody in this segment both agreed to marketing and has an email address")
		}
		if !campaign.Counts {
			return nil
		}
		return c.store.AddCampaignLinks(ctx, id, newCampaignLinks(campaign))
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
			return c.store.StopCampaign(ctx, campaign, reasonStopped)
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
	out := campaignProgress{Links: []campaignLink{}}
	state, err := c.store.CampaignState(ctx, id)
	if err != nil {
		return out, err
	}
	out.Status, out.WaitingFor, out.Counted, out.Opened, out.Clicked = state.Status, state.WaitingFor, state.Counts, state.Opened, state.Clicked
	if out.People, out.Unsubscribed, err = c.store.PeopleByStatus(ctx, id); err != nil || !state.Counts {
		return out, err
	}
	links, err := c.store.CampaignLinks(ctx, id)
	for _, l := range links {
		out.Links = append(out.Links, campaignLink{URL: l.URL, Label: l.Label, People: l.People, Clicks: l.Clicks})
	}
	return out, err
}

type campaignPeopleRequest struct {
	CampaignID string `json:"campaign_id"`
	Status     string `json:"status"`
	// Read is opened, clicked or unopened: what the reader did with the mail.
	Read   string `json:"read"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type campaignPerson struct {
	Customer  map[string]any `json:"customer"`
	Status    string         `json:"status"`
	Reason    string         `json:"reason,omitempty"`
	SettledAt *time.Time     `json:"settled_at,omitempty"`
	OpenedAt  *time.Time     `json:"opened_at,omitempty"`
	ClickedAt *time.Time     `json:"clicked_at,omitempty"`
	Opens     int            `json:"opens"`
	Clicks    int            `json:"clicks"`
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
	if req.Read != "" && !slices.Contains([]string{repository.ReadOpened, repository.ReadClicked, repository.ReadUnopened}, req.Read) {
		return out, apperr.Validation("read is opened, clicked or unopened").WithDetails(map[string]any{"field": "read"})
	}
	people, total, err := c.store.CampaignPeople(ctx, id, req.Status, req.Read, req.Limit, req.Offset)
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
			OpenedAt: p.OpenedAt, ClickedAt: p.ClickedAt, Opens: p.Opens, Clicks: p.Clicks,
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
		// A test counts nothing: it has no image and its links go straight
		// to where they say.
		mail, err := c.mail(sender, campaign, mailmarkup.Parse(campaign.Message), exampleName, exampleLink, nil)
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
