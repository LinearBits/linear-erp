package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/signedlink"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const documentStatement = "statement"

var errShareLinksOff = apperr.Conflict("Links to documents are switched off. Switch them on in Settings > Sales & CRM.")

// DocumentLinkRequest names a quotation, a sales order, an invoice or credit
// note ("invoice"), or a customer's statement ("statement", ID the customer,
// over PeriodFrom..PeriodTo).
type DocumentLinkRequest struct {
	Document   string `json:"document"`
	ID         string `json:"id"`
	PeriodFrom string `json:"period_from,omitempty"`
	PeriodTo   string `json:"period_to,omitempty"`
}

// CreatedDocumentLink is a new link and its address, which is shown this once:
// what is stored cannot be turned back into it.
type CreatedDocumentLink struct {
	types.ShareLink
	URL string `json:"url"`
}

// DocumentLinks are a document's links. Enabled is whether the company has
// them switched on.
type DocumentLinks struct {
	Enabled bool               `json:"enabled"`
	Links   []*types.ShareLink `json:"links"`
}

// CreateDocumentLink makes a link the caller can send to the customer
// themselves. It opens the whole document, so a caller whose role hides some of
// it does not get one.
func (s *DefaultService) CreateDocumentLink(ctx context.Context, req DocumentLinkRequest) (*CreatedDocumentLink, error) {
	if s.shareLinks == nil {
		return nil, apperr.NotImplemented("document links need a database")
	}
	settings, err := salessettings.Load(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	if !settings.ShareLinks {
		return nil, errShareLinksOff
	}
	if publicpage.Address(s.deps.Config, "") == "" {
		return nil, apperr.NotImplemented("This server does not know its own web address (APP_BASE_URL), so it cannot make links.")
	}
	link, entity, err := s.linkFor(ctx, req)
	if err != nil {
		return nil, err
	}
	link.CreatedBy = tenant.FromContext(ctx).UserID
	token, hash := publicpage.NewSecret()
	out := &CreatedDocumentLink{URL: s.shareURL(token)}
	err = s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		made, err := s.shareLinks.Create(ctx, *link, hash)
		if err != nil {
			return err
		}
		out.ShareLink = *made
		return s.auditLink(ctx, entity, made, "share_link_created")
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// linkFor checks that the caller may give out the document and describes a link
// to it, with the entity whose history it goes to.
func (s *DefaultService) linkFor(ctx context.Context, req DocumentLinkRequest) (*types.ShareLink, string, error) {
	document, id := strings.TrimSpace(req.Document), strings.TrimSpace(req.ID)
	if document == documentStatement {
		if err := s.auth.CheckPermission(ctx, "invoice", plugincaps.ActionEdit); err != nil {
			return nil, "", err
		}
		st, err := s.customerStatement(ctx, CustomerStatementRequest{CustomerID: id, From: req.PeriodFrom, To: req.PeriodTo})
		if err != nil {
			return nil, "", err
		}
		if err := s.checkShowsCustomer(ctx, st.CustomerID); err != nil {
			return nil, "", err
		}
		link, err := s.statementLink(ctx, st)
		return link, "Customer", err
	}
	doc, ok := paperKinds[document]
	if !ok {
		return nil, "", apperr.Validation("document must be quotation, sales_order, invoice or statement")
	}
	row, err := s.openToEdit(ctx, doc, id)
	if err != nil {
		return nil, "", err
	}
	if err := s.checkReadsPaper(ctx, doc, row); err != nil {
		return nil, "", err
	}
	switch status := strings.ToLower(conv.AsString(row["status"])); {
	case checkSalesDocument(doc, row) != nil:
		return nil, "", checkSalesDocument(doc, row)
	case status == "draft" && doc.entity == entityQuotation:
		return nil, "", apperr.Conflict("Mark the quotation as sent first. A customer can only answer a quotation that was sent.")
	case status == "draft":
		return nil, "", apperr.Conflict("Issue the invoice before you share it.")
	case status == "cancelled" || status == "voided":
		return nil, "", apperr.Conflict("A " + status + " document is not shared.")
	}
	link, err := s.documentLink(ctx, document, row)
	return link, doc.entity, err
}

// openToEdit opens a document for a caller who may act on it, as emailing it
// asks for.
func (s *DefaultService) openToEdit(ctx context.Context, doc paperKind, id string) (map[string]any, error) {
	if err := s.auth.CheckPermission(ctx, doc.permission, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	row, err := s.records.Open(ctx, doc.entity, id)
	if err != nil {
		return nil, err
	}
	if !s.records.InScopeFor(ctx, doc.entity, row, plugincaps.ActionEdit) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	return row, nil
}

func (s *DefaultService) checkShowsCustomer(ctx context.Context, customerID string) error {
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil {
		return err
	}
	if !s.records.ShowsFields(ctx, "Customer", customer, documents.CustomerFields) {
		return apperr.Forbidden("Your role does not show everything on this statement, so you cannot share it.")
	}
	return nil
}

func (s *DefaultService) documentLink(ctx context.Context, document string, row map[string]any) (*types.ShareLink, error) {
	expires, err := s.shareLinkEnd(ctx, conv.ToTime(row[paperKinds[document].dueField]))
	if err != nil {
		return nil, err
	}
	return &types.ShareLink{
		Document: document, EntityID: conv.AsString(row["id"]), CustomerID: conv.AsString(row["customer_id"]), ExpiresAt: expires,
	}, nil
}

func (s *DefaultService) statementLink(ctx context.Context, st *plugincaps.FinanceCustomerStatement) (*types.ShareLink, error) {
	expires, err := s.shareLinkEnd(ctx, time.Time{})
	if err != nil {
		return nil, err
	}
	return &types.ShareLink{
		Document: documentStatement, EntityID: st.CustomerID, CustomerID: st.CustomerID, PeriodFrom: st.From, PeriodTo: st.To, ExpiresAt: expires,
	}, nil
}

// shareLinkEnd is when a link made now ends: after the company's number of
// days, and never before the document's own day is over.
func (s *DefaultService) shareLinkEnd(ctx context.Context, due time.Time) (time.Time, error) {
	companyID := tenant.FromContext(ctx).CompanyID
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil {
		return time.Time{}, err
	}
	end := s.deps.Now(ctx).AddDate(0, 0, settings.ShareLinkDays)
	if !due.IsZero() {
		loc := companyday.Location(ctx, s.Repo(), companyID)
		day := companyday.OfDocument(due, loc)
		if over := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc); over.After(end) {
			end = over
		}
	}
	return end, nil
}

func (s *DefaultService) shareURL(token string) string {
	return publicpage.Address(s.deps.Config, "/shared#"+token)
}

func (s *DefaultService) auditLink(ctx context.Context, entity string, l *types.ShareLink, action string) error {
	scope := tenant.FromContext(ctx)
	return audit.Insert(ctx, db.Querier(ctx, s.deps.DB), audit.Entry{
		EntityType: entity, EntityID: l.EntityID, Action: action, TenantID: scope.TenantID, CompanyID: scope.CompanyID, UserID: scope.UserID,
		PluginID: "sales", Metadata: map[string]any{"link_id": l.ID, "expires_at": l.ExpiresAt.UTC().Format(time.RFC3339)}, Timestamp: time.Now(),
	})
}

// ListDocumentLinks lists a document's links with who opened them, for whoever
// may see the document. Where somebody's address is hidden from a role, so are
// the addresses the links went to and were opened from.
func (s *DefaultService) ListDocumentLinks(ctx context.Context, req DocumentLinkRequest) (*DocumentLinks, error) {
	document, id := strings.TrimSpace(req.Document), strings.TrimSpace(req.ID)
	if document == documentStatement {
		if err := s.auth.CheckPermission(ctx, "invoice", plugincaps.ActionView); err != nil {
			return nil, err
		}
		if _, err := s.records.Open(ctx, "Customer", id); err != nil {
			return nil, err
		}
	} else {
		doc, ok := paperKinds[document]
		if !ok {
			return nil, apperr.Validation("document must be quotation, sales_order, invoice or statement")
		}
		if _, err := s.records.Open(ctx, doc.entity, id); err != nil {
			return nil, err
		}
	}
	settings, err := salessettings.Load(ctx, s.Repo(), tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	out := &DocumentLinks{Enabled: settings.ShareLinks, Links: []*types.ShareLink{}}
	if s.shareLinks == nil {
		return out, nil
	}
	links, err := s.shareLinks.Of(ctx, document, id)
	if err != nil {
		return nil, err
	}
	const probe = "a@example.com"
	if hidden := plugincaps.ShownCustomerEmail(ctx, s.auth, probe) != probe; hidden {
		for _, l := range links {
			l.SentTo, l.DecidedIP = plugincaps.ShownCustomerEmail(ctx, s.auth, l.SentTo), ""
			for i := range l.Opens {
				l.Opens[i].IPAddress = ""
			}
		}
	}
	out.Links = append(out.Links, links...)
	return out, nil
}

// RevokeDocumentLinkRequest names the link to end.
type RevokeDocumentLinkRequest struct {
	LinkID string `json:"link_id"`
}

// RevokeDocumentLinkResponse says that the link no longer opens anything.
type RevokeDocumentLinkResponse struct {
	Revoked bool `json:"revoked"`
}

// RevokeDocumentLink ends a link at once. Ending one that has ended is no
// mistake.
func (s *DefaultService) RevokeDocumentLink(ctx context.Context, req RevokeDocumentLinkRequest) (*RevokeDocumentLinkResponse, error) {
	missing := apperr.NotFoundMsg("link not found")
	if s.shareLinks == nil {
		return nil, missing
	}
	link, err := s.shareLinks.Find(ctx, strings.TrimSpace(req.LinkID), false)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, missing
	}
	entity := "Customer"
	if link.Document == documentStatement {
		if err := s.auth.CheckPermission(ctx, "invoice", plugincaps.ActionEdit); err != nil {
			return nil, err
		}
		if _, err := s.records.Open(ctx, entity, link.EntityID); err != nil {
			if !apperr.IsClientStatus(err) {
				return nil, err
			}
			return nil, missing
		}
	} else {
		doc := paperKinds[link.Document]
		entity = doc.entity
		if _, err := s.openToEdit(ctx, doc, link.EntityID); err != nil {
			return nil, err
		}
	}
	err = s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		ended, err := s.shareLinks.Revoke(ctx, link.ID)
		if err != nil || !ended {
			return err
		}
		return s.auditLink(ctx, entity, link, "share_link_revoked")
	})
	if err != nil {
		return nil, err
	}
	return &RevokeDocumentLinkResponse{Revoked: true}, nil
}

// mailLink is the link in the email of a document.
type mailLink struct {
	id string
	// again: the email may be sent more than once with this link in it.
	again bool
	email documents.Email
}

// linkForMail makes the link the email of link's document to address carries,
// or none while the company has links switched off. mail, when set, names an
// email that is tried again until it goes: its link is the same each time.
func (s *DefaultService) linkForMail(ctx context.Context, link *types.ShareLink, to, mail string) (*mailLink, error) {
	if s.shareLinks == nil || publicpage.Address(s.deps.Config, "") == "" {
		return nil, nil
	}
	companyID := tenant.FromContext(ctx).CompanyID
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil || !settings.ShareLinks {
		return nil, err
	}
	token, hash := publicpage.NewSecret()
	signer := signedlink.New(s.deps.Config, "document-share-link")
	again := mail != "" && signer.Ready()
	if again {
		token = signer.Token(mail)
		hash = publicpage.Hash(token)
	}
	link.SentTo, link.CreatedBy = to, tenant.FromContext(ctx).UserID
	made, err := s.shareLinks.Create(ctx, *link, hash)
	if err != nil {
		return nil, err
	}
	out := &mailLink{id: made.ID, again: again}
	out.email.Button.URL, out.email.Button.Label = s.shareURL(token), "View online"
	if link.Document == "quotation" {
		out.email.Button.Label = "View and answer online"
	}
	last := made.ExpiresAt.Add(-time.Second).In(companyday.Location(ctx, s.Repo(), companyID))
	out.email.Until = "This link works until " + last.Format("2 Jan 2006") + ". Anyone who has it can open this document."
	return out, nil
}

// dropMailLink takes back the link of an email that did not go out.
func (s *DefaultService) dropMailLink(ctx context.Context, link *mailLink) {
	if link == nil || link.again {
		return
	}
	if err := s.shareLinks.Drop(context.WithoutCancel(ctx), link.id); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document_link.drop_failed", slog.String("link_id", link.id), logging.ErrorAttr(err))
	}
}
