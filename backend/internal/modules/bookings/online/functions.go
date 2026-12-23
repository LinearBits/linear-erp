package online

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the booking page's settings: whoever sees the
// services sees the link, whoever changes them opens the page. It speaks for
// the whole company, so somebody held to some branches cannot change it.
func RegisterFunctions(registry *functions.Registry, s *Service) {
	const services = "bookingservice"
	functions.RegisterTyped(registry, "getBookingPage",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.PageSettings(ctx) },
		functions.WithPermission(services, plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "saveBookingPage", s.SavePage,
		functions.WithPermission(services, plugincaps.ActionEdit), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "replaceBookingPageLink",
		func(ctx context.Context, _ struct{}) (*PageSettings, error) { return s.ReplaceLink(ctx) },
		functions.WithPermission(services, plugincaps.ActionEdit), functions.WithWholeCompany())
}
