package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyMailResponse struct {
	// Account is the company's own mail server; null while it sends from the
	// installation's shared address.
	Account *companymail.Account `json:"account"`
	// SharedMail is false when this installation has no mail of its own either.
	SharedMail bool `json:"shared_mail"`
}

// RegisterCompanyMailFunctions registers the settings of the company's own mail
// server.
func RegisterCompanyMailFunctions(registry *functions.Registry, deps pluginkit.ServiceDeps) {
	mail := deps.CompanyMail
	answer := func(account *companymail.Account, err error) (companyMailResponse, error) {
		return companyMailResponse{Account: account, SharedMail: deps.EmailSvc != nil && deps.EmailSvc.Available()}, err
	}
	company := functions.WithWholeCompany()

	functions.RegisterTyped(registry, "getCompanyMail",
		func(ctx context.Context, _ struct{}) (companyMailResponse, error) {
			return answer(mail.Get(ctx))
		}, functions.WithPermission("settings", plugincaps.ActionConfigure), functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "saveCompanyMail",
		func(ctx context.Context, req companymail.Change) (companyMailResponse, error) {
			row, err := deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
			if err != nil {
				return companyMailResponse{}, err
			}
			name := conv.AsString(row["name"])
			if name == "" {
				return companyMailResponse{}, apperr.Validation("Give the company a name first: its email is signed with it.")
			}
			return answer(mail.Save(ctx, name, req))
		}, functions.WithPermission("settings", plugincaps.ActionConfigure), company)

	functions.RegisterTyped(registry, "removeCompanyMail",
		func(ctx context.Context, _ struct{}) (companyMailResponse, error) {
			return answer(nil, mail.Remove(ctx))
		}, functions.WithPermission("settings", plugincaps.ActionConfigure), company)
}
