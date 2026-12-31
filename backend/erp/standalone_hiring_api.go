package erp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-bits/shared/hiringcontract"
	"github.com/LinearBits/linear-bits/shared/httputil"
)

func mountStandaloneHiringAPI(mux *http.ServeMux, rt *Runtime) {
	if mux == nil || rt == nil {
		return
	}
	mux.HandleFunc("GET /api/internal/v1/hiring/status", handleInternalHiringStatus(rt))
	mux.HandleFunc("POST /api/internal/v1/hiring/companies", handleInternalHiringCompanies(rt))
	mux.HandleFunc("POST /api/internal/v1/hiring/postings", handleInternalHiringPostings(rt))
	mux.HandleFunc("POST /api/internal/v1/hiring/applications", handleInternalHiringApplications(rt))
	mux.HandleFunc("POST /api/internal/v1/hiring/hired", handleInternalHiringHired(rt))
	mux.HandleFunc("POST /api/internal/v1/hiring/event-application", handleInternalHiringEventApplication(rt))
}

func handleInternalHiringStatus(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if rt == nil || rt.app == nil || rt.app.ModuleServices() == nil {
			httputil.WriteErrForRequest(w, r, http.StatusServiceUnavailable, "erp_unavailable", "erp hiring unavailable")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, map[string]bool{"available": true})
	}
}

func handleInternalHiringCompanies(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			VerifiedEmail string `json:"verified_email"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		companies, err := rt.AdministeredCompanies(r.Context(), req.VerifiedEmail)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "hiring companies lookup failed")
			return
		}
		out := make([]hiringcontract.CompanyChoice, 0, len(companies))
		for _, c := range companies {
			out = append(out, hiringcontract.CompanyChoice{
				TenantID:           c.TenantID,
				TenantName:         c.TenantName,
				CompanyID:          c.CompanyID,
				CompanyName:        c.CompanyName,
				Role:               c.Role,
				RecruitmentEnabled: c.RecruitmentEnabled,
			})
		}
		httputil.WriteJSON(w, http.StatusOK, out)
	}
}

func handleInternalHiringPostings(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req hiringcontract.PostingMirror
		if !decodeInternalJSON(w, r, 256<<10, &req) {
			return
		}
		if _, err := rt.UpsertJobsPosting(r.Context(), req); err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "hiring posting mirror failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleInternalHiringApplications(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req hiringcontract.ApplicationMirror
		if !decodeInternalJSON(w, r, 256<<10, &req) {
			return
		}
		res, err := rt.UpsertJobsApplication(r.Context(), req)
		if errors.Is(err, ErrJobsPostingNotMirrored) {
			httputil.WriteErrForRequest(w, r, http.StatusConflict, "posting_not_mirrored", "mirrored job posting not found")
			return
		}
		if err != nil || res == nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "hiring application mirror failed")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, *res)
	}
}

func handleInternalHiringHired(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TenantID      string   `json:"tenant_id"`
			CompanyID     string   `json:"company_id"`
			SubmissionIDs []string `json:"submission_ids"`
		}
		if !decodeInternalJSON(w, r, 64<<10, &req) {
			return
		}
		var (
			hired []string
			err   error
		)
		if strings.TrimSpace(req.CompanyID) != "" {
			hired, err = rt.HiredJobsApplicationsForCompany(r.Context(), req.TenantID, req.CompanyID, req.SubmissionIDs)
		} else {
			hired, err = rt.HiredJobsApplications(r.Context(), req.TenantID, req.SubmissionIDs)
		}
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "hiring status lookup failed")
			return
		}
		if hired == nil {
			hired = []string{}
		}
		httputil.WriteJSON(w, http.StatusOK, hired)
	}
}

func handleInternalHiringEventApplication(rt *Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TenantID string `json:"tenant_id"`
			EntityID string `json:"entity_id"`
		}
		if !decodeInternalJSON(w, r, 16<<10, &req) {
			return
		}
		subID, hired, err := rt.JobsApplicationForEvent(r.Context(), req.TenantID, req.EntityID)
		if err != nil {
			httputil.LogAndWriteErrForRequest(w, r, err, http.StatusInternalServerError, "hiring event lookup failed")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, hiringcontract.EventApplicationLookup{
			SubmissionID: subID,
			Hired:        hired,
		})
	}
}
