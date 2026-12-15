package workflow

import templatesvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/templates"

func (s *Service) templateResolverSvc() *templatesvc.Service {
	s.templateSvcOnce.Do(func() {
		s.templateSvcCache = templatesvc.NewService(s.repo, s.revs, s.templates, s.templateResolverHooks(), errNotFound)
	})
	return s.templateSvcCache
}
