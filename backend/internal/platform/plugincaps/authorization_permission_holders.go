package plugincaps

import (
	"context"
	"errors"
)

// PermissionHolder is an active user of a company, with a context that carries
// their own roles there: a check made with it (PassesDataScope, for one
// record) evaluates that user.
type PermissionHolder struct {
	UserID string
	Ctx    context.Context
}

// CompanyPermissionHolders is an optional extension of AuthorizationPort: the
// users who may do req.Action on req.Resource in req's company through a role
// in effect, and whose account may still sign in. req.UserID is ignored.
type CompanyPermissionHolders interface {
	PermissionHolders(ctx context.Context, req AuthorizeRequest) ([]PermissionHolder, error)
}

// ErrPermissionHoldersUnavailable is returned when the authorization port
// cannot list who holds a permission.
var ErrPermissionHoldersUnavailable = errors.New("authorization: permission holders are unavailable")

// PermissionHolders lists the holders through port.
func PermissionHolders(ctx context.Context, port AuthorizationPort, req AuthorizeRequest) ([]PermissionHolder, error) {
	lister, ok := port.(CompanyPermissionHolders)
	if !ok || lister == nil {
		return nil, ErrPermissionHoldersUnavailable
	}
	return lister.PermissionHolders(ctx, req)
}
