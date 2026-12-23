package online

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

// Mount registers the page's routes, below /api/v1/public.
func (s *Service) Mount(r chi.Router) {
	visit := func(do func(*http.Request, visitRequest) (any, error)) http.HandlerFunc {
		return publicpage.Handler(pluginID, "booking_visit", do)
	}
	publicpage.Looks(r, func(r chi.Router) {
		r.Get("/booking-pages/{link}", s.handleShow)
		r.Get("/booking-pages/{link}/times", s.handleTimes)
		r.Post("/booking-visits/view", visit(func(r *http.Request, v visitRequest) (any, error) { return s.Visit(r.Context(), v.Token) }))
		r.Post("/booking-visits/times", visit(func(r *http.Request, v visitRequest) (any, error) {
			return s.MoveTimes(r.Context(), v.Token, v.From, v.Days)
		}))
	})
	publicpage.Writes(r, s.deps, "booking_page", func(r chi.Router) {
		r.Post("/booking-pages/{link}", publicpage.Handler(pluginID, "booking_page_book", func(r *http.Request, req Request) (any, error) {
			return s.Book(r.Context(), chi.URLParam(r, "link"), req)
		}))
		r.Post("/booking-visits/move", visit(func(r *http.Request, v visitRequest) (any, error) { return s.Move(r.Context(), v.Token, v.Start) }))
		r.Post("/booking-visits/cancel", visit(func(r *http.Request, v visitRequest) (any, error) { return s.Cancel(r.Context(), v.Token) }))
	})
}

type visitRequest struct {
	Token string `json:"token"`
	Start string `json:"start"`
	From  string `json:"from"`
	Days  int    `json:"days"`
}

func (s *Service) handleShow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "booking_page")
	page, err := s.Show(r.Context(), chi.URLParam(r, "link"))
	publicpage.Respond(w, r, page, err)
}

func (s *Service) handleTimes(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "booking_page_times")
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	times, err := s.Times(r.Context(), chi.URLParam(r, "link"), q.Get("service_id"), q.Get("from"), days)
	publicpage.Respond(w, r, times, err)
}
