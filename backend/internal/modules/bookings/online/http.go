package online

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Requests one address may make: enough to look through a few weeks and book,
// too few to walk every page or fill a calendar.
const (
	looksPerMinute = 60
	writesPerHour  = 20
	maxBody        = 8 << 10
)

// Mount registers the page's routes, below /api/v1/public. A customer's own
// link travels in the body, never in an address that is logged.
func (s *Service) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.RateLimitMiddleware(looksPerMinute))
		r.Get("/booking-pages/{link}", s.handleShow)
		r.Get("/booking-pages/{link}/times", s.handleTimes)
		r.Post("/booking-visits/view", s.visitHandler(func(r *http.Request, v visitRequest) (any, error) { return s.Visit(r.Context(), v.Token) }))
		r.Post("/booking-visits/times", s.visitHandler(func(r *http.Request, v visitRequest) (any, error) {
			return s.MoveTimes(r.Context(), v.Token, v.From, v.Days)
		}))
	})
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.PublicFormRateLimitMiddleware(s.deps.Redis, "booking_page", writesPerHour, time.Hour))
		r.Post("/booking-pages/{link}", s.handleBook)
		r.Post("/booking-visits/move", s.visitHandler(func(r *http.Request, v visitRequest) (any, error) { return s.Move(r.Context(), v.Token, v.Start) }))
		r.Post("/booking-visits/cancel", s.visitHandler(func(r *http.Request, v visitRequest) (any, error) { return s.Cancel(r.Context(), v.Token) }))
	})
}

type visitRequest struct {
	Token string `json:"token"`
	Start string `json:"start"`
	From  string `json:"from"`
	Days  int    `json:"days"`
}

func respond(w http.ResponseWriter, r *http.Request, data any, err error) {
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, data)
}

func decode(w http.ResponseWriter, r *http.Request, into any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := platformhttp.DecodeJSON(r, into); err != nil {
		return apperr.Validation("Reload the page and try again.")
	}
	return nil
}

func (s *Service) visitHandler(do func(*http.Request, visitRequest) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logging.SetRequestLogTarget(r.Context(), pluginID, "booking_visit")
		var v visitRequest
		if err := decode(w, r, &v); err != nil {
			respond(w, r, nil, err)
			return
		}
		data, err := do(r, v)
		respond(w, r, data, err)
	}
}

func (s *Service) handleShow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "booking_page")
	page, err := s.Show(r.Context(), chi.URLParam(r, "link"))
	respond(w, r, page, err)
}

func (s *Service) handleTimes(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "booking_page_times")
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	times, err := s.Times(r.Context(), chi.URLParam(r, "link"), q.Get("service_id"), q.Get("from"), days)
	respond(w, r, times, err)
}

func (s *Service) handleBook(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), pluginID, "booking_page_book")
	var req Request
	if err := decode(w, r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	booked, err := s.Book(r.Context(), chi.URLParam(r, "link"), req)
	respond(w, r, booked, err)
}
