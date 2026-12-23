package apperr

// Numeric error codes grouped by category for machine-readable identification,
// log aggregation, and alerting. Clients can switch on ErrorCode for programmatic handling.

// Authentication 1000-1099.
const (
	ErrCodeInvalidCredentials = 1001
	ErrCodeTokenExpired       = 1002
	ErrCodeTokenInvalid       = 1003
	ErrCodeTokenMissing       = 1004
	ErrCodeWorkspaceNotFound  = 1010
	// ErrCodeWorkspaceInactive refuses sign-in to a suspended or deleted tenant.
	ErrCodeWorkspaceInactive = 1011
)

// Authorization 1100-1199.
const (
	ErrCodeForbidden                 = 1101
	ErrCodeInsufficientRole          = 1102
	ErrCodePlatformAdminWrongSurface = 1103
	// ErrCodePluginNotEnabled is returned when a request targets a plugin that
	// is disabled for the tenant. Distinct from generic Forbidden (1101) so FE
	// can show a "Please enable the X plugin" prompt instead of a generic error.
	ErrCodePluginNotEnabled = 1110
	// ErrCodeSubscriptionInactive refuses a change in a workspace whose
	// subscription has ended: it is read-only until renewed.
	ErrCodeSubscriptionInactive = 1111
	// ErrCodeSignInMethodNotAllowed and ErrCodeSignInTooOld refuse a person whose
	// sign-in the workspace does not accept: signing in again (another way, or
	// just again) lets them in.
	ErrCodeSignInMethodNotAllowed = 1120
	ErrCodeSignInTooOld           = 1121
)

// Validation 2000-2099.
const (
	ErrCodeRequiredField = 2001
	ErrCodeInvalidFormat = 2002
	ErrCodeOutOfRange    = 2003
	ErrCodeInvalidInput  = 2004
)

// Entity / CRUD 3000-3099.
const (
	ErrCodeNotFound          = 3001
	ErrCodeConflict          = 3002
	ErrCodeAlreadyExists     = 3003
	ErrCodeUnsupportedEntity = 3004
)

// Business Logic 4000-4099.
const (
	ErrCodeInsufficientStock   = 4001
	ErrCodeSessionClosed       = 4002
	ErrCodeVoidNotAllowed      = 4003
	ErrCodeBusinessRule        = 4010
	ErrCodeInsufficientBalance = 4011
)

// Database 5000-5099.
const (
	ErrCodeDBConnection   = 5001
	ErrCodeDBQueryTimeout = 5002
	ErrCodeDBConstraint   = 5003
	ErrCodeDBTransaction  = 5004
)

// External Service 6000-6099.
const (
	ErrCodeServiceUnavailable = 6001
	ErrCodeServiceTimeout     = 6002
)

// System 9000-9099.
const (
	ErrCodeInternal             = 9001
	ErrCodeRateLimited          = 9002
	ErrCodeNotImplemented       = 9003
	ErrCodeBadRequest           = 9004
	ErrCodePanic                = 9005
	ErrCodeMethodNotAllowed     = 9006
	ErrCodeUnsupportedMediaType = 9007
)
