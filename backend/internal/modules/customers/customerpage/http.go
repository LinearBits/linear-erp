package customerpage

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

// PublicRoutes are the page's route prefixes below /api/v1/public.
var PublicRoutes = []string{"/customer-pages", "/customer-visits"}

type askRequest struct {
	Email string `json:"email"`
}

type linkRequest struct {
	Token string `json:"token"`
}

type visitRequest struct {
	Session  string `json:"session"`
	Document string `json:"document"`
	ID       string `json:"id"`
}

// Mount registers the page's routes, below /api/v1/public.
func (s *Service) Mount(r chi.Router) {
	inside := func(target string, do func(context.Context, visitRequest) (any, error)) http.HandlerFunc {
		return publicpage.Handler(pluginID, target, func(r *http.Request, v visitRequest) (any, error) { return do(r.Context(), v) })
	}
	publicpage.Looks(r, func(r chi.Router) {
		r.Get("/customer-pages/{link}", s.handleShow)
		r.Post("/customer-visits/open", publicpage.Handler(pluginID, "customer_page_open", func(r *http.Request, l linkRequest) (any, error) {
			return s.Open(r.Context(), l.Token, platformhttp.ClientIP(r), publicpage.Device(r.UserAgent()))
		}))
		r.Post("/customer-visits/view", inside("customer_page_view", func(ctx context.Context, v visitRequest) (any, error) {
			return s.View(ctx, v.Session)
		}))
		r.Post("/customer-visits/document", inside("customer_page_document", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Document(ctx, v.Session, v.Document, v.ID, false)
		}))
		r.Post("/customer-visits/ticket", inside("customer_page_ticket", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Ticket(ctx, v.Session, v.ID)
		}))
		r.Post("/customer-visits/leave", inside("customer_page_leave", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Leave(ctx, v.Session)
		}))
	})
	publicpage.Writes(r, s.deps, "customer_page_pdf", func(r chi.Router) {
		r.Post("/customer-visits/pdf", inside("customer_page_pdf", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Document(ctx, v.Session, v.Document, v.ID, true)
		}))
	})
	publicpage.Writes(r, s.deps, "customer_page_pay", func(r chi.Router) {
		r.Post("/customer-visits/pay", inside("customer_page_pay", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Pay(ctx, v.Session, v.Document, v.ID)
		}))
	})
	publicpage.Writes(r, s.deps, "customer_page_paid", func(r chi.Router) {
		r.Post("/customer-visits/paid", inside("customer_page_paid", func(ctx context.Context, v visitRequest) (any, error) {
			return s.Paid(ctx, v.Session, v.Document, v.ID)
		}))
	})
	publicpage.Writes(r, s.deps, "customer_page_ask", func(r chi.Router) {
		r.Post("/customer-pages/{link}/send", publicpage.Handler(pluginID, "customer_page_ask", func(r *http.Request, a askRequest) (any, error) {
			return s.Ask(r.Context(), chi.URLParam(r, "link"), a.Email)
		}))
	})
}

func (s *Service) handleShow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "customer_page")
	page, err := s.Show(r.Context(), chi.URLParam(r, "link"))
	publicpage.Respond(w, r, page, err)
}

// RegisterFunctions wires the staff side: whoever sees customers sees whether
// the page is open and its address, the company's administrators open it, and
// whoever may change a customer sends them their link and ends their visit.
func (s *Service) RegisterFunctions(registry *functions.Registry) {
	const customers = "customer"
	functions.RegisterTyped(registry, "getCustomerPage",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.PageSettings(ctx) },
		functions.WithPermission(customers, plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveCustomerPage", s.SavePage,
		functions.WithPermission(customers, plugincaps.ActionConfigure), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "replaceCustomerPageLink",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.ReplaceLink(ctx) },
		functions.WithPermission(customers, plugincaps.ActionConfigure), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "sendCustomerPageLink", s.Send, functions.WithPermission(customers, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: customers, Verb: "send_page_link", IDKey: "customer_id"}))
	functions.RegisterTyped(registry, "listCustomerPageVisits", s.List,
		functions.WithPermission(customers, plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "endCustomerPageVisits", s.End, functions.WithPermission(customers, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: customers, Verb: "end_page_visits", IDKey: "customer_id"}))
}
