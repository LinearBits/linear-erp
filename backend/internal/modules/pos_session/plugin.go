package possession

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var posSessionManifest = pluginkit.New("pos_session").
	Title("POS Device & Cashier Sessions").
	Description("Device pairing, cashier PIN/badge login, session tokens and tenant security for POS terminals.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	DependsOn("pos").
	Provides(pluginkit.Capability(plugincaps.CapPOSPinLocks)).
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapUserLookup),
	).
	// The employee records cashiers sign in with (PIN, badge, till role).
	Uses(pluginkit.Capability(plugincaps.CapHRTillStaff)).
	// Clocking in and out at the locked till.
	Uses(pluginkit.Capability(plugincaps.CapHRTillClock)).
	Perm("pos", "view").
	Perm("posdevice", "view", "create", "delete").
	Routes("/pos/device", "/pos/devices", "/pos/tenant-security", "/auth/device-link").
	PublicRoutes(
		"/pos/sessions/cashier-login", "/pos/sessions/cashier-logout", "/pos/sessions/cashier-refresh",
		"/pos/sessions/clock",
		"/pos/device/verify", "/pos/device/cashier-bundle", "/pos/device/me",
		"/auth/device-link/claim",
	).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return posSessionManifest }

var _ pluginkit.Plugin = (*Module)(nil)
