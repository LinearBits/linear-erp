package capabilities

import (
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func userWriteInfoFromUser(u *authtypes.User) *plugincaps.UserWriteInfo {
	if u == nil {
		return nil
	}
	return &plugincaps.UserWriteInfo{
		ID:               u.ID,
		TenantID:         u.TenantID,
		Email:            u.Email,
		FullName:         u.FullName,
		Status:           u.Status,
		IsVerified:       u.IsVerified,
		DefaultCompanyID: u.DefaultCompanyID,
		RoleType:         u.RoleType,
	}
}

func userCompanyAccessFromWrite(access plugincaps.UserCompanyAccessWrite) *authtypes.UserCompanyAccess {
	return &authtypes.UserCompanyAccess{
		ID:           access.ID,
		UserID:       access.UserID,
		CompanyID:    access.CompanyID,
		RoleType:     access.RoleType,
		RoleID:       access.RoleID,
		WarehouseIDs: access.WarehouseIDs,
	}
}
