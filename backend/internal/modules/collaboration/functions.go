package collaboration

import (
	"github.com/LinearBits/linear-erp/internal/modules/collaboration/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions registers the member lookups. Each follows the right of
// the flow it serves, not users:view: the comment composer's @ list needs
// comment:create (as posting does), the task assignee picker task:assign (as
// assigning does). Both return the same people, so a mention or an assignee
// picked from either is someone the save accepts.
func RegisterFunctions(registry *functions.Registry, members *service.MemberDirectory) {
	functions.RegisterTyped(registry, "listMentionableMembers", members.Lookup,
		functions.WithPermission("comment", plugincaps.ActionCreate),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(registry, "listAssignableMembers", members.Lookup,
		functions.WithPermission("task", plugincaps.ActionAssign),
		functions.WithReadOnly(),
	)
}
