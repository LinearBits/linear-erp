// Package kernel registers the mandatory platform kernel ERP modules.
package kernel

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/apikeys"
	_ "github.com/LinearBits/linear-erp/internal/modules/attachments"
	_ "github.com/LinearBits/linear-erp/internal/modules/auth"
	_ "github.com/LinearBits/linear-erp/internal/modules/billing"
	_ "github.com/LinearBits/linear-erp/internal/modules/invitations"
	_ "github.com/LinearBits/linear-erp/internal/modules/observability"
	_ "github.com/LinearBits/linear-erp/internal/modules/platformadmin"
	_ "github.com/LinearBits/linear-erp/internal/modules/system"
)
