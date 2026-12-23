package service

import "github.com/LinearBits/linear-erp/internal/platform/functions"

// RegisterFunctions registers the calls on a record's files. They are open to
// every signed-in member because the right is the record's, which the service
// checks on each call.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "listAttachments", svc.List, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "removeAttachment", svc.Remove, functions.WithAllowAll())
}
