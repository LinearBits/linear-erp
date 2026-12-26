package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyTextResponse struct {
	// Account is the company's own Twilio account; null while it sends no text
	// messages.
	Account *companytext.Account `json:"account"`
}

// RegisterCompanyTextFunctions registers the settings of the company's text
// message account.
func RegisterCompanyTextFunctions(registry *functions.Registry, deps pluginkit.ServiceDeps) {
	texts := deps.CompanyText
	answer := func(account *companytext.Account, err error) (companyTextResponse, error) {
		return companyTextResponse{Account: account}, err
	}
	configure, company := functions.WithPermission("settings", plugincaps.ActionConfigure), functions.WithWholeCompany()

	functions.RegisterTyped(registry, "getCompanyText",
		func(ctx context.Context, _ struct{}) (companyTextResponse, error) {
			return answer(texts.Get(ctx))
		}, configure, functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "saveCompanyText",
		func(ctx context.Context, req companytext.Change) (companyTextResponse, error) {
			row, err := deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
			if err != nil {
				return companyTextResponse{}, err
			}
			name := conv.AsString(row["name"])
			if name == "" {
				return companyTextResponse{}, apperr.Validation("Give the company a name first: its texts start with it.")
			}
			return answer(texts.Save(ctx, name, conv.AsString(row["country"]), req))
		}, configure, company)

	functions.RegisterTyped(registry, "removeCompanyText",
		func(ctx context.Context, _ struct{}) (companyTextResponse, error) {
			return answer(nil, texts.Remove(ctx))
		}, configure, company)
}

const (
	// repliesPerMinute is per address, and Twilio posts from few addresses.
	repliesPerMinute = 600
	maxReplyBody     = 64 << 10
	// twilioAnswer tells Twilio to send nothing back to the customer.
	twilioAnswer = `<?xml version="1.0" encoding="UTF-8"?><Response></Response>`
)

var errNotTwilio = apperr.Forbidden("This request is not signed by the company's Twilio account.")

// MountTextReplies registers where Twilio posts what customers answer to a
// company's texts, below /api/v1/public. The key in the address names the
// company and proves nothing: every request must carry Twilio's signature made
// with that company's auth token, and an unknown key is answered like a
// request that is not signed.
func MountTextReplies(r chi.Router, deps pluginkit.ServiceDeps) {
	r.Group(func(r chi.Router) {
		r.Use(ratelimit.RateLimitMiddleware(repliesPerMinute))
		r.Post(companytext.RepliesPath+"{key}", func(w http.ResponseWriter, req *http.Request) {
			logging.SetRequestLogTarget(req.Context(), "system", "text_reply")
			w.Header().Set("Cache-Control", "no-store")
			req.Body = http.MaxBytesReader(w, req.Body, maxReplyBody)
			if err := req.ParseForm(); err != nil {
				platformhttp.RespondError(w, req, apperr.BadRequest("the reply could not be read"))
				return
			}
			ctx, _, err := publicpage.Open(req.Context(), deps, "system", companytext.AccountOfReplies, chi.URLParam(req, "key"), errNotTwilio)
			if err == nil {
				_, err = deps.CompanyText.Reply(ctx, req.PostForm, req.Header.Get("X-Twilio-Signature"))
			}
			switch {
			case errors.Is(err, companytext.ErrNotTwilio):
				platformhttp.RespondError(w, req, errNotTwilio)
			case err != nil:
				platformhttp.RespondError(w, req, err)
			default:
				w.Header().Set("Content-Type", "text/xml; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(twilioAnswer))
			}
		})
	})
}
