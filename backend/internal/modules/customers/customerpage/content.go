package customerpage

import (
	"context"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

// View is what a customer sees of themselves. A part is left out when the
// company does not use its app.
type View struct {
	Company  publicpage.CompanyCard      `json:"company"`
	Customer string                      `json:"customer"`
	EndsAt   time.Time                   `json:"ends_at"`
	Papers   *plugincaps.CustomerPapers  `json:"papers"`
	Points   *plugincaps.CustomerPoints  `json:"points"`
	Tickets  []plugincaps.CustomerTicket `json:"tickets"`
	// Most is how many of each kind are listed at most.
	Most int `json:"most"`
}

// View returns the page of the customer whose visit it is.
func (s *Service) View(ctx context.Context, session string) (*View, error) {
	ctx, v, err := s.inside(ctx, session)
	if err != nil {
		return nil, err
	}
	company, _, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	out := &View{Company: company, Customer: v.customer, EndsAt: v.ends, Most: plugincaps.CustomerPageRows}
	papers, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerPapersCapability)
	if err != nil {
		return nil, err
	}
	if on {
		if out.Papers, err = papers.CustomerPapers(ctx, v.customerID); err != nil {
			return nil, err
		}
	}
	points, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerPointsCapability)
	if err != nil {
		return nil, err
	}
	if on {
		if out.Points, err = points.CustomerPoints(ctx, v.customerID); err != nil {
			return nil, err
		}
	}
	tickets, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerTicketsCapability)
	if err != nil {
		return nil, err
	}
	if on {
		out.Tickets, err = tickets.CustomerTickets(ctx, v.customerID)
	}
	return out, err
}

var errGone = apperr.NotFoundMsg("This is not available.")

// Document is one of the visitor's own documents, or its PDF.
func (s *Service) Document(ctx context.Context, session, document, id string, pdf bool) (any, error) {
	ctx, v, err := s.inside(ctx, session)
	if err != nil {
		return nil, err
	}
	papers, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerPapersCapability)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, errGone
	}
	if pdf {
		return papers.CustomerDocumentPDF(ctx, v.customerID, document, id)
	}
	return papers.CustomerDocument(ctx, v.customerID, document, id)
}

// Pay opens a payment provider's page to pay one of the visitor's invoices.
// Paid is the invoice once they are back from it.
func (s *Service) Pay(ctx context.Context, session, document, id string) (any, error) {
	return s.payment(ctx, session, document, id, true)
}

func (s *Service) Paid(ctx context.Context, session, document, id string) (any, error) {
	return s.payment(ctx, session, document, id, false)
}

func (s *Service) payment(ctx context.Context, session, document, id string, start bool) (any, error) {
	ctx, v, err := s.inside(ctx, session)
	if err != nil {
		return nil, err
	}
	papers, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerPapersCapability)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, errGone
	}
	if !start {
		return papers.CustomerDocumentPaid(ctx, v.customerID, document, id)
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	if page == nil || page.Link == "" {
		return nil, errGone
	}
	return papers.PayCustomerDocument(ctx, v.customerID, document, id, "/my/"+page.Link)
}

// Ticket is one of the visitor's own tickets with its answers.
func (s *Service) Ticket(ctx context.Context, session, id string) (*plugincaps.CustomerTicket, error) {
	ctx, v, err := s.inside(ctx, session)
	if err != nil {
		return nil, err
	}
	tickets, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CustomerTicketsCapability)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, errGone
	}
	return tickets.CustomerTicket(ctx, v.customerID, id)
}
