// Package errors re-exports the canonical application error types, codes, and
// constructors from internal/pkg/apperr so platform and domain packages share
// one concrete *AppError representation while keeping internal/pkg dependency-free.
package errors

import "github.com/LinearBits/linear-erp/internal/pkg/apperr"

type Code = apperr.Code
type AppError = apperr.AppError
type DomainError = apperr.DomainError

const (
	CodeNotFound              = apperr.CodeNotFound
	CodeConflict              = apperr.CodeConflict
	CodeValidation            = apperr.CodeValidation
	CodeUnauthorized          = apperr.CodeUnauthorized
	CodeForbidden             = apperr.CodeForbidden
	CodeInternal              = apperr.CodeInternal
	CodeBadRequest            = apperr.CodeBadRequest
	CodeRateLimited           = apperr.CodeRateLimited
	CodeNotImplemented        = apperr.CodeNotImplemented
	CodeServiceUnavailable    = apperr.CodeServiceUnavailable
	CodeMethodNotAllowed      = apperr.CodeMethodNotAllowed
	CodeUnsupportedMediaType  = apperr.CodeUnsupportedMediaType
	CodeCompanyScopeMismatch  = apperr.CodeCompanyScopeMismatch
	CodeIdempotencyInProgress = apperr.CodeIdempotencyInProgress
	CodeIdempotencyKeyReused  = apperr.CodeIdempotencyKeyReused
)

const (
	ErrCodeInvalidCredentials        = apperr.ErrCodeInvalidCredentials
	ErrCodeTokenExpired              = apperr.ErrCodeTokenExpired
	ErrCodeTokenInvalid              = apperr.ErrCodeTokenInvalid
	ErrCodeTokenMissing              = apperr.ErrCodeTokenMissing
	ErrCodeWorkspaceNotFound         = apperr.ErrCodeWorkspaceNotFound
	ErrCodeWorkspaceInactive         = apperr.ErrCodeWorkspaceInactive
	ErrCodeForbidden                 = apperr.ErrCodeForbidden
	ErrCodeInsufficientRole          = apperr.ErrCodeInsufficientRole
	ErrCodePlatformAdminWrongSurface = apperr.ErrCodePlatformAdminWrongSurface
	ErrCodePluginNotEnabled          = apperr.ErrCodePluginNotEnabled
	ErrCodeSubscriptionInactive      = apperr.ErrCodeSubscriptionInactive
	ErrCodeSignInMethodNotAllowed    = apperr.ErrCodeSignInMethodNotAllowed
	ErrCodeSignInTooOld              = apperr.ErrCodeSignInTooOld
	ErrCodeCompanyScopeMismatch      = apperr.ErrCodeCompanyScopeMismatch
	ErrCodeRequiredField             = apperr.ErrCodeRequiredField
	ErrCodeInvalidFormat             = apperr.ErrCodeInvalidFormat
	ErrCodeOutOfRange                = apperr.ErrCodeOutOfRange
	ErrCodeInvalidInput              = apperr.ErrCodeInvalidInput
	ErrCodeIdempotencyKeyReused      = apperr.ErrCodeIdempotencyKeyReused
	ErrCodeNotFound                  = apperr.ErrCodeNotFound
	ErrCodeConflict                  = apperr.ErrCodeConflict
	ErrCodeAlreadyExists             = apperr.ErrCodeAlreadyExists
	ErrCodeUnsupportedEntity         = apperr.ErrCodeUnsupportedEntity
	ErrCodeIdempotencyInProgress     = apperr.ErrCodeIdempotencyInProgress
	ErrCodeInsufficientStock         = apperr.ErrCodeInsufficientStock
	ErrCodeSessionClosed             = apperr.ErrCodeSessionClosed
	ErrCodeVoidNotAllowed            = apperr.ErrCodeVoidNotAllowed
	ErrCodeBusinessRule              = apperr.ErrCodeBusinessRule
	ErrCodeInsufficientBalance       = apperr.ErrCodeInsufficientBalance
	ErrCodeDBConnection              = apperr.ErrCodeDBConnection
	ErrCodeDBQueryTimeout            = apperr.ErrCodeDBQueryTimeout
	ErrCodeDBConstraint              = apperr.ErrCodeDBConstraint
	ErrCodeDBTransaction             = apperr.ErrCodeDBTransaction
	ErrCodeServiceUnavailable        = apperr.ErrCodeServiceUnavailable
	ErrCodeServiceTimeout            = apperr.ErrCodeServiceTimeout
	ErrCodeInternal                  = apperr.ErrCodeInternal
	ErrCodeRateLimited               = apperr.ErrCodeRateLimited
	ErrCodeNotImplemented            = apperr.ErrCodeNotImplemented
	ErrCodeBadRequest                = apperr.ErrCodeBadRequest
	ErrCodePanic                     = apperr.ErrCodePanic
	ErrCodeMethodNotAllowed          = apperr.ErrCodeMethodNotAllowed
	ErrCodeUnsupportedMediaType      = apperr.ErrCodeUnsupportedMediaType
)

const UniqueIndexColumnsQuery = apperr.UniqueIndexColumnsQuery

var (
	Domain                    = apperr.Domain
	NormalizeDBError          = apperr.NormalizeDBError
	NotFound                  = apperr.NotFound
	NotFoundMsg               = apperr.NotFoundMsg
	Conflict                  = apperr.Conflict
	PreconditionFailed        = apperr.PreconditionFailed
	Validation                = apperr.Validation
	BadRequest                = apperr.BadRequest
	MethodNotAllowed          = apperr.MethodNotAllowed
	UnsupportedMediaType      = apperr.UnsupportedMediaType
	PayloadTooLarge           = apperr.PayloadTooLarge
	Unauthorized              = apperr.Unauthorized
	UnauthorizedWithCode      = apperr.UnauthorizedWithCode
	Forbidden                 = apperr.Forbidden
	ForbiddenWithCode         = apperr.ForbiddenWithCode
	PlatformAdminWrongSurface = apperr.PlatformAdminWrongSurface
	Internal                  = apperr.Internal
	RateLimited               = apperr.RateLimited
	NotImplemented            = apperr.NotImplemented
	ServiceUnavailable        = apperr.ServiceUnavailable
	Wrap                      = apperr.Wrap
	CompanyScopeMismatch      = apperr.CompanyScopeMismatch
	IdempotencyInProgress     = apperr.IdempotencyInProgress
	IdempotencyKeyReused      = apperr.IdempotencyKeyReused
	InsufficientStock         = apperr.InsufficientStock
	InsufficientBalance       = apperr.InsufficientBalance
	HTTPStatus                = apperr.HTTPStatus
	ToCode                    = apperr.ToCode
	ToErrorCode               = apperr.ToErrorCode
	CanonicalReason           = apperr.CanonicalReason
	ClientMessage             = apperr.ClientMessage
	ToHTTPError               = apperr.ToHTTPError
	IsNotFound                = apperr.IsNotFound
	IsConflict                = apperr.IsConflict
	IsForbidden               = apperr.IsForbidden
	IsBadRequest              = apperr.IsBadRequest
	IsClientStatus            = apperr.IsClientStatus
	SetUniqueIndexColumns     = apperr.SetUniqueIndexColumns
)
