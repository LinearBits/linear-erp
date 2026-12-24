package plugincaps

// RBAC action string constants. Values match platformauth.Action* so callers can
// pass these through AuthorizationPort.CheckPermission without importing
// platform/auth.
const (
	ActionView      = "view"
	ActionCreate    = "create"
	ActionEdit      = "edit"
	ActionDelete    = "delete"
	ActionExport    = "export"
	ActionImport    = "import"
	ActionAdmin     = "admin"
	ActionArchive   = "archive"
	ActionRestore   = "restore"
	ActionVoid      = "void"
	ActionApprove   = "approve"
	ActionConfigure = "configure"
	ActionManage    = "manage"
	ActionAssign    = "assign"
	ActionAccess    = "access"
	ActionPublish   = "publish"
	ActionReceive   = "receive"
	ActionPlatform  = "platform"
)
